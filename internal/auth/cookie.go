package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

const cookieName = "user_id"

var (
	ErrMalformedCookie  = errors.New("malformed user cookie")
	ErrInvalidSignature = errors.New("invalid user cookie signature")
)

type Cookies struct {
	key []byte
}

func NewCookies(key []byte) Cookies {
	return Cookies{key: append([]byte(nil), key...)}
}

func (c Cookies) Read(r *http.Request) (string, error) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return "", err
	}

	userID, signature, ok := strings.Cut(cookie.Value, ":")
	if !ok || userID == "" || signature == "" || strings.Contains(signature, ":") {
		return "", ErrMalformedCookie
	}

	actual, err := hex.DecodeString(signature)
	if err != nil || !hmac.Equal(c.sign(userID), actual) {
		return "", ErrInvalidSignature
	}
	return userID, nil
}

func (c Cookies) Issue(w http.ResponseWriter) (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("generate user ID: %w", err)
	}
	userID := hex.EncodeToString(id[:])

	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    userID + ":" + hex.EncodeToString(c.sign(userID)),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return userID, nil
}

func (c Cookies) sign(userID string) []byte {
	mac := hmac.New(sha256.New, c.key)
	mac.Write([]byte(userID))
	return mac.Sum(nil)
}
