package accounts

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCIDNValidation(t *testing.T) {
	for _, value := range []string{"0000123456", "1234567890", "0123456789"} {
		if !ValidCIDN(value) {
			t.Errorf("rejected valid CIDN %q", value)
		}
	}
	for _, value := range []string{"", "123456789", "12345678901", "123456789x", "１２３４５６７８９０", " 123456789"} {
		if ValidCIDN(value) {
			t.Errorf("accepted malformed CIDN %q", value)
		}
	}
	for digit := '0'; digit <= '9'; digit++ {
		if ValidCIDN(strings.Repeat(string(digit), 10)) {
			t.Fatal("accepted repeated digits")
		}
	}
	for i := 0; i < 100; i++ {
		value, err := NewCIDN()
		if err != nil || !ValidCIDN(value) {
			t.Fatal("invalid generated CIDN")
		}
	}
}
func TestPasswordPolicyAndHashing(t *testing.T) {
	profile := Profile{Username: "long_username_123", CIDN: "0123456789"}
	for _, raw := range []string{"", "short password", "passwordpassword", "long_username_123", strings.Repeat("a", 15), strings.Repeat("1", 15), strings.Repeat(" ", 15), strings.Repeat("a", 129), string([]byte{0xff})} {
		if _, err := passwordForCreation(raw, profile); err == nil {
			t.Fatal("accepted invalid password")
		}
	}
	for _, raw := range []string{"a phrase with spaces", strings.Repeat("界", 128), "  preserved spaces  "} {
		normalized, err := passwordForCreation(raw, profile)
		if err != nil || normalized != raw {
			t.Fatal("valid password changed or rejected")
		}
	}
	normalized, err := passwordForCreation("cafe\u0301 under purple skies", profile)
	if err != nil || normalized != "café under purple skies" {
		t.Fatal("NFC normalization failed")
	}
	a, b := hashPassword(normalized), hashPassword(normalized)
	if bytes.Equal(a.Salt, b.Salt) || bytes.Equal(a.Hash, b.Hash) {
		t.Fatal("salts not unique")
	}
	if !verifyPassword("cafe\u0301 under purple skies", a) || verifyPassword("wrong password", a) || verifyPassword(strings.TrimSpace("wrong password"), a) {
		t.Fatal("password verification failed")
	}
	if verifyPassword(normalized, PasswordHash{}) {
		t.Fatal("accepted malformed credential")
	}
	if _, err := passwordForCreation("a distinctive phrase with spaces", profile); err != nil {
		t.Fatal("valid passphrase rejected")
	}
}
func TestRecoveryCodeFormat(t *testing.T) {
	codes, digests := newRecoveryCodes()
	seen := map[string]bool{}
	if len(codes) != 10 || len(digests) != 10 {
		t.Fatal("wrong code count")
	}
	for i, code := range codes {
		if len(code) != 35 || seen[code] {
			t.Fatal("bad recovery code")
		}
		seen[code] = true
		for _, raw := range []string{code, strings.ToUpper(code), strings.ReplaceAll(code, "-", "")} {
			digest, err := RecoveryDigest(raw)
			if err != nil || !bytes.Equal(digest, digests[i]) {
				t.Fatal("code normalization differs")
			}
		}
	}
	for _, bad := range []string{"", codes[0] + "-", " " + codes[0], strings.Repeat("-", 35), strings.Repeat("g", 32), codes[0][:8] + "_" + codes[0][9:]} {
		if _, err := RecoveryDigest(bad); err == nil {
			t.Fatal("accepted malformed recovery code")
		}
	}
}

type collisionRepo struct {
	Repository
	calls  int
	always bool
}

func (r *collisionRepo) Register(_ context.Context, e Enrollment) (Session, error) {
	r.calls++
	if r.always || r.calls < 3 {
		return Session{}, ErrIdentifierCollision
	}
	return Session{Token: e.Token, Profile: e.Profile}, nil
}
func TestRegistrationCollisionRetriesBounded(t *testing.T) {
	for _, always := range []bool{false, true} {
		repo := &collisionRepo{always: always}
		s := New(repo)
		result, err := s.Register(context.Background(), "alice", "a reliable uncommon passphrase")
		if repo.calls != 3 {
			t.Fatal("wrong retry bound")
		}
		if always {
			if !errors.Is(err, ErrUnavailable) {
				t.Fatal("collision exhaustion did not fail closed")
			}
		} else if err != nil || len(result.RecoveryCodes) != 10 {
			t.Fatal("collision retry failed")
		}
	}
}
