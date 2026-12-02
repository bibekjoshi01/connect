// Package accounts owns password authentication, recovery and revocable sessions.
// It has no dependency on the mobile app or media engine.
package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalid      = errors.New("invalid_request")
	ErrUnauthorized = errors.New("unauthorized")
	ErrConflict     = errors.New("conflict")
	ErrLimited      = errors.New("rate_limited")
	ErrUnavailable  = errors.New("unavailable")
)

const (
	SessionTTL        = 7 * 24 * time.Hour
	OperationTimeout  = 2 * time.Second
	RequestTimeout    = 10 * time.Second
	RecoveryCodeCount = 10
)

// Repository is module-owned. Mutations recheck session and credential authority
// under an account lock. KDF work must never run inside database transactions.
type Repository interface {
	Register(context.Context, Enrollment) (Session, error)
	Credentials(context.Context, string) (Credential, error)
	Login(context.Context, Credential, string, string) (Session, error)
	Profile(context.Context, []byte) (Profile, error)
	Rename(context.Context, []byte, string) (Profile, error)
	Logout(context.Context, []byte) error
	ChangePassword(context.Context, []byte, Credential, PasswordHash) error
	ReplaceCodes(context.Context, []byte, Credential, [][]byte) error
	RecoveryProfile(context.Context, []byte) (Profile, error)
	Recover(context.Context, []byte, Profile, PasswordHash, [][]byte) error
	Admit(context.Context, []byte, int) error
	Cleanup(context.Context) error
}

type Profile struct {
	AccountID string `json:"account_id"`
	Username  string `json:"username"`
	CIDN      string `json:"cidn"`
}
type Session struct {
	Token         string    `json:"token"`
	ExpiresAt     time.Time `json:"expires_at"`
	Profile       Profile   `json:"profile"`
	RecoveryCodes []string  `json:"recovery_codes,omitempty"`
}
type Recovery struct {
	CIDN          string   `json:"cidn"`
	RecoveryCodes []string `json:"recovery_codes"`
}
type PasswordHash struct{ Salt, Hash []byte }
type Credential struct {
	Profile  Profile
	Password PasswordHash
	Version  int64
}
type Enrollment struct {
	Profile         Profile
	Password        PasswordHash
	Token, DeviceID string
	Codes           [][]byte
}
type Service struct {
	repo     Repository
	kdf      chan struct{}
	observer Observer
}

type Option func(*Service)

func New(repo Repository, options ...Option) *Service {
	s := &Service{repo: repo, kdf: make(chan struct{}, 8)}
	for _, option := range options {
		option(s)
	}
	return s
}
func (s *Service) acquire(ctx context.Context) error {
	if ctx.Err() != nil {
		return ErrUnavailable
	}
	select {
	case s.kdf <- struct{}{}:
		return nil
	default:
		return ErrLimited
	}
}
func (s *Service) release() { <-s.kdf }

var usernamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{2,31}$`)

func Username(raw string) (string, error) {
	if len(raw) < 3 || len(raw) > 32 {
		return "", ErrInvalid
	}
	for _, c := range []byte(raw) {
		if c > 127 {
			return "", ErrInvalid
		}
	}
	normalized := strings.ToLower(raw)
	if !usernamePattern.MatchString(normalized) {
		return "", ErrInvalid
	}
	return normalized, nil
}
func ValidCIDN(raw string) bool {
	if len(raw) != 10 {
		return false
	}
	same := true
	for i := range raw {
		if raw[i] < '0' || raw[i] > '9' {
			return false
		}
		if raw[i] != raw[0] {
			same = false
		}
	}
	return !same
}
func NewCIDN() (string, error) {
	for attempt := 0; attempt < 32; attempt++ {
		n, err := rand.Int(rand.Reader, big.NewInt(10000000000))
		if err != nil {
			return "", ErrUnavailable
		}
		value := fmt.Sprintf("%010d", n.Int64())
		if ValidCIDN(value) {
			return value, nil
		}
	}
	return "", ErrUnavailable
}
func randomBytes(n int) []byte { b := make([]byte, n); _, _ = rand.Read(b); return b }
func RandomValue() string      { return base64.RawURLEncoding.EncodeToString(randomBytes(32)) }
func DecodeValue(raw string) ([]byte, error) {
	b, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || len(b) != 32 || len(raw) != 43 {
		return nil, ErrInvalid
	}
	return b, nil
}
func Digest(raw string) ([]byte, error) {
	b, err := DecodeValue(raw)
	if err != nil {
		return nil, err
	}
	d := sha256.Sum256(b)
	return d[:], nil
}
func bucket(kind, value string) []byte { d := sha256.Sum256([]byte(kind + ":" + value)); return d[:] }

func (s *Service) Register(ctx context.Context, rawUsername, password string) (Session, error) {
	username, err := Username(rawUsername)
	if err != nil {
		return Session{}, err
	}
	normalized, err := passwordForCreation(password, Profile{Username: username})
	if err != nil {
		return Session{}, err
	}
	if err = s.acquire(ctx); err != nil {
		return Session{}, err
	}
	defer s.release()
	secret := hashPassword(normalized)
	codes, digests := newRecoveryCodes()
	// Only identifier collisions are retried by the repository's private signal.
	// A username conflict is never changed into a generated alternative username.
	for attempt := 0; attempt < 3; attempt++ {
		cidn, err := NewCIDN()
		if err != nil {
			return Session{}, err
		}
		e := Enrollment{Profile: Profile{AccountID: uuid.NewString(), Username: username, CIDN: cidn}, Password: secret, Token: RandomValue(), DeviceID: uuid.NewString(), Codes: digests}
		result, err := s.repo.Register(ctx, e)
		if errors.Is(err, ErrIdentifierCollision) {
			continue
		}
		if err != nil {
			return Session{}, err
		}
		result.RecoveryCodes = codes
		return result, nil
	}
	return Session{}, ErrUnavailable
}

// ErrIdentifierCollision is an internal storage signal, never a public error.
var ErrIdentifierCollision = errors.New("identifier_collision")

func (s *Service) Login(ctx context.Context, cidn, password, peer string) (Session, error) {
	if !ValidCIDN(cidn) {
		return Session{}, ErrUnauthorized
	}
	ip := net.ParseIP(peer)
	if ip == nil {
		return Session{}, ErrInvalid
	}
	// A remote attacker must not exhaust a CIDN-wide quota for other sources.
	// Canonical peer IP + CIDN is shared across replicas, never a forwarded header.
	if err := s.repo.Admit(ctx, bucket("login-peer", ip.String()+":"+cidn), 10); err != nil {
		return Session{}, err
	}
	if err := s.acquire(ctx); err != nil {
		return Session{}, err
	}
	defer s.release()
	credential, err := s.repo.Credentials(ctx, cidn)
	if err != nil && !errors.Is(err, ErrUnauthorized) {
		return Session{}, err
	}
	known := err == nil
	secret := credential.Password
	if !known {
		secret = dummyPassword
	}
	valid := verifyPassword(password, secret)
	if ctx.Err() != nil {
		return Session{}, ErrUnavailable
	}
	if !valid || !known {
		return Session{}, ErrUnauthorized
	}
	return s.repo.Login(ctx, credential, RandomValue(), uuid.NewString())
}
func (s *Service) Profile(ctx context.Context, token string) (Profile, error) {
	digest, err := Digest(token)
	if err != nil {
		return Profile{}, ErrUnauthorized
	}
	return s.repo.Profile(ctx, digest)
}
func (s *Service) Rename(ctx context.Context, token, rawUsername string) (Profile, error) {
	digest, err := Digest(token)
	if err != nil {
		return Profile{}, ErrUnauthorized
	}
	username, err := Username(rawUsername)
	if err != nil {
		return Profile{}, err
	}
	return s.repo.Rename(ctx, digest, username)
}
func (s *Service) Logout(ctx context.Context, token string) error {
	digest, err := Digest(token)
	if err != nil {
		return ErrUnauthorized
	}
	return s.repo.Logout(ctx, digest)
}
func (s *Service) currentCredential(ctx context.Context, token, password string) ([]byte, Credential, error) {
	digest, err := Digest(token)
	if err != nil {
		return nil, Credential{}, ErrUnauthorized
	}
	profile, err := s.repo.Profile(ctx, digest)
	if err != nil {
		return nil, Credential{}, err
	}
	if err = s.repo.Admit(ctx, bucket("sensitive", profile.AccountID), 10); err != nil {
		return nil, Credential{}, err
	}
	credential, err := s.repo.Credentials(ctx, profile.CIDN)
	if err != nil {
		return nil, Credential{}, err
	}
	if !verifyPassword(password, credential.Password) {
		return nil, Credential{}, ErrUnauthorized
	}
	if ctx.Err() != nil {
		return nil, Credential{}, ErrUnavailable
	}
	return digest, credential, nil
}
func (s *Service) ChangePassword(ctx context.Context, token, current, replacement string) error {
	if err := s.acquire(ctx); err != nil {
		return err
	}
	defer s.release()
	digest, credential, err := s.currentCredential(ctx, token, current)
	if err != nil {
		return err
	}
	normalized, err := passwordForCreation(replacement, credential.Profile)
	if err != nil {
		return err
	}
	return s.repo.ChangePassword(ctx, digest, credential, hashPassword(normalized))
}
func (s *Service) ReplaceCodes(ctx context.Context, token, current string) ([]string, error) {
	if err := s.acquire(ctx); err != nil {
		return nil, err
	}
	defer s.release()
	digest, credential, err := s.currentCredential(ctx, token, current)
	if err != nil {
		return nil, err
	}
	codes, digests := newRecoveryCodes()
	if err = s.repo.ReplaceCodes(ctx, digest, credential, digests); err != nil {
		return nil, err
	}
	return codes, nil
}
func (s *Service) Recover(ctx context.Context, code, replacement string) (Recovery, error) {
	digest, err := RecoveryDigest(code)
	if err != nil {
		return Recovery{}, ErrUnauthorized
	}
	if err = s.repo.Admit(ctx, digest, 5); err != nil {
		return Recovery{}, err
	}
	if err = s.acquire(ctx); err != nil {
		return Recovery{}, err
	}
	defer s.release()
	profile, err := s.repo.RecoveryProfile(ctx, digest)
	if err != nil {
		return Recovery{}, err
	}
	normalized, err := passwordForCreation(replacement, profile)
	if err != nil {
		return Recovery{}, err
	}
	secret := hashPassword(normalized)
	codes, digests := newRecoveryCodes()
	if err = s.repo.Recover(ctx, digest, profile, secret, digests); err != nil {
		return Recovery{}, err
	}
	return Recovery{CIDN: profile.CIDN, RecoveryCodes: codes}, nil
}
func (s *Service) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		sweep, cancel := context.WithTimeout(ctx, OperationTimeout)
		err := s.repo.Cleanup(sweep)
		cancel()
		if err != nil && ctx.Err() == nil {
			s.observe(EventCleanup, OutcomeUnavailable)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
