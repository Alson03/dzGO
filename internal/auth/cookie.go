// Package auth определяет пользователя по подписанной cookie.
//
// Значение cookie имеет формат userID:signature, где signature —
// HMAC-SHA256 от userID в шестнадцатеричном виде.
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

// CookieName — имя cookie с идентификатором пользователя.
const CookieName = "user_id"

// В реальном сервисе ключ нельзя хранить в коде: его передают через
// переменные окружения или хранилище секретов.
const secretKey = "super-secret-key"

const (
	userIDBytes  = 16
	cookieMaxAge = 365 * 24 * 60 * 60 // год в секундах
)

var (
	// ErrNoUserID — cookie есть, но она пустая, имеет неверный формат
	// или не содержит ID пользователя.
	ErrNoUserID = errors.New("cookie не содержит ID пользователя")
	// ErrInvalidSignature — ID в cookie есть, но подпись к нему не подходит.
	ErrInvalidSignature = errors.New("неверная подпись cookie")
)

// UserID возвращает ID пользователя из cookie запроса.
//
// Возможные ошибки: http.ErrNoCookie, ErrNoUserID, ErrInvalidSignature.
func UserID(r *http.Request) (string, error) {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return "", err
	}
	return parseCookieValue(cookie.Value)
}

// IssueCookie создаёт нового пользователя, устанавливает ему подписанную
// cookie и возвращает его ID.
func IssueCookie(w http.ResponseWriter) (string, error) {
	userID, err := newUserID()
	if err != nil {
		return "", err
	}

	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    userID + ":" + hex.EncodeToString(sign(userID)),
		Path:     "/",
		MaxAge:   cookieMaxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return userID, nil
}

func parseCookieValue(value string) (string, error) {
	userID, signature, found := strings.Cut(value, ":")
	if !found || userID == "" {
		return "", ErrNoUserID
	}

	actualSignature, err := hex.DecodeString(signature)
	if err != nil {
		return "", ErrInvalidSignature
	}
	if !hmac.Equal(sign(userID), actualSignature) {
		return "", ErrInvalidSignature
	}
	return userID, nil
}

func sign(userID string) []byte {
	h := hmac.New(sha256.New, []byte(secretKey))
	h.Write([]byte(userID))
	return h.Sum(nil)
}

func newUserID() (string, error) {
	b := make([]byte, userIDBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("генерация ID пользователя: %w", err)
	}
	return hex.EncodeToString(b), nil
}
