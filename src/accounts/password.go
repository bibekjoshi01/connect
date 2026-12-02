package accounts

import (
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
)

// Fixed password format v1. Parameters are not read from untrusted DB values.
const passwordMemory uint32 = 19 * 1024

//go:embed common-passwords.txt
var commonPasswords string
var blockedPasswords = func() map[string]bool {
	result := map[string]bool{}
	for _, line := range strings.Split(commonPasswords, "\n") {
		if line != "" {
			result[strings.ToLower(norm.NFC.String(line))] = true
		}
	}
	// Expected, trivially guessable ASCII repeats supplement the upstream corpus.
	// These are explicit blocklist values, not required character combinations.
	for character := ' '; character <= '~'; character++ {
		for length := 15; length <= 128; length++ {
			result[strings.Repeat(strings.ToLower(string(character)), length)] = true
		}
	}
	return result
}()

// Unknown accounts perform exactly one KDF, using a fixed non-secret dummy salt.
// The result is never accepted, regardless of whether the password matches.
var dummyPassword = hashWithSalt("connect dummy password, never an account", []byte("ConnectDummySalt"))

func normalizePassword(raw string) (string, error) {
	if !utf8.ValidString(raw) || len(raw) > 512 {
		return "", ErrInvalid
	}
	normalized := norm.NFC.String(raw)
	if utf8.RuneCountInString(normalized) > 128 {
		return "", ErrInvalid
	}
	return normalized, nil
}
func passwordForCreation(raw string, profile Profile) (string, error) {
	normalized, err := normalizePassword(raw)
	if err != nil || utf8.RuneCountInString(normalized) < 15 {
		return "", ErrInvalid
	}
	folded := strings.ToLower(normalized)
	if blockedPasswords[folded] || folded == profile.Username || normalized == profile.CIDN {
		return "", ErrInvalid
	}
	return normalized, nil
}
func hashWithSalt(password string, salt []byte) PasswordHash {
	return PasswordHash{Salt: salt, Hash: argon2.IDKey([]byte(password), salt, 2, passwordMemory, 1, 32)}
}
func hashPassword(password string) PasswordHash { return hashWithSalt(password, randomBytes(16)) }
func verifyPassword(raw string, stored PasswordHash) bool {
	normalized, err := normalizePassword(raw)
	if err != nil {
		normalized = ""
	}
	// A malformed record fails closed without trusting variable KDF parameters.
	if len(stored.Salt) != 16 || len(stored.Hash) != 32 {
		return false
	}
	got := hashWithSalt(normalized, stored.Salt)
	return subtle.ConstantTimeCompare(got.Hash, stored.Hash) == 1 && err == nil
}
func newRecoveryCodes() ([]string, [][]byte) {
	codes := make([]string, RecoveryCodeCount)
	digests := make([][]byte, RecoveryCodeCount)
	for i := range codes {
		raw := hex.EncodeToString(randomBytes(16))
		codes[i] = raw[:8] + "-" + raw[8:16] + "-" + raw[16:24] + "-" + raw[24:]
		digests[i], _ = RecoveryDigest(codes[i])
	}
	return codes, digests
}
func RecoveryDigest(raw string) ([]byte, error) {
	if len(raw) == 35 {
		if raw[8] != '-' || raw[17] != '-' || raw[26] != '-' {
			return nil, ErrInvalid
		}
		raw = raw[:8] + raw[9:17] + raw[18:26] + raw[27:]
	}
	if len(raw) != 32 {
		return nil, ErrInvalid
	}
	decoded, err := hex.DecodeString(raw)
	if err != nil {
		return nil, ErrInvalid
	}
	digest := sha256.Sum256(decoded)
	return digest[:], nil
}
