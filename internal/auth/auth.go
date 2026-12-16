// Package auth hashes secrets, signs cookies and limits guesses.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/scrypt"
)

// Each hash takes about 32 MB of memory, so only a few run at once.
const (
	hashPrefix = "scrypt$32768$8$1$"
	hashN      = 32768
	hashR      = 8
	hashP      = 1
	hashLen    = 32
)

var hashing = make(chan struct{}, 4)

// Hash turns a secret into text that is safe to store.
func Hash(secret string) (string, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := derive(secret, salt)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return hashPrefix + enc.EncodeToString(salt) + "$" + enc.EncodeToString(key), nil
}

// Verify reports whether secret matches a stored hash.
func Verify(secret, stored string) (bool, error) {
	rest, ok := strings.CutPrefix(stored, hashPrefix)
	saltText, keyText, ok2 := strings.Cut(rest, "$")
	salt, err := base64.RawStdEncoding.DecodeString(saltText)
	key, err2 := base64.RawStdEncoding.DecodeString(keyText)
	if !ok || !ok2 || err != nil || err2 != nil || len(key) != hashLen {
		return false, errors.New("auth: the stored hash cannot be read")
	}
	got, err := derive(secret, salt)
	return err == nil && subtle.ConstantTimeCompare(got, key) == 1, err
}

func derive(secret string, salt []byte) ([]byte, error) {
	hashing <- struct{}{}
	defer func() { <-hashing }()
	return scrypt.Key([]byte(secret), salt, hashN, hashR, hashP, hashLen)
}

// Sign makes a cookie value that is valid until the given time. purpose keeps a value made for
// one thing from working for another.
func Sign(key []byte, purpose string, until time.Time) string {
	expiry := strconv.FormatInt(until.Unix(), 10)
	return expiry + "." + base64.RawURLEncoding.EncodeToString(mac(key, purpose, expiry))
}

// Signed reports whether value came from Sign with the same key and purpose, and is still valid.
func Signed(key []byte, purpose, value string, now time.Time) bool {
	expiry, sum, ok := strings.Cut(value, ".")
	got, err := base64.RawURLEncoding.DecodeString(sum)
	if !ok || err != nil || len(key) < 32 || !hmac.Equal(got, mac(key, purpose, expiry)) {
		return false
	}
	until, err := strconv.ParseInt(expiry, 10, 64)
	return err == nil && now.Unix() < until
}

func mac(key []byte, purpose, expiry string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(purpose + "\n" + expiry))
	return h.Sum(nil)
}
