package auth

import (
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIssuedCookieIsValid(t *testing.T) {
	recorder := httptest.NewRecorder()
	issuedID, err := IssueCookie(recorder)
	if err != nil {
		t.Fatalf("выдача cookie: %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, cookie := range recorder.Result().Cookies() {
		request.AddCookie(cookie)
	}

	gotID, err := UserID(request)
	if err != nil {
		t.Fatalf("проверка cookie: %v", err)
	}
	if gotID != issuedID {
		t.Errorf("ID из cookie: %q, ожидался: %q", gotID, issuedID)
	}
}

func TestIssueCookieGeneratesUniqueIDs(t *testing.T) {
	first, err := IssueCookie(httptest.NewRecorder())
	if err != nil {
		t.Fatalf("выдача первой cookie: %v", err)
	}
	second, err := IssueCookie(httptest.NewRecorder())
	if err != nil {
		t.Fatalf("выдача второй cookie: %v", err)
	}
	if first == second {
		t.Errorf("два пользователя получили одинаковый ID: %q", first)
	}
}

func TestUserIDWithoutCookie(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	if _, err := UserID(request); !errors.Is(err, http.ErrNoCookie) {
		t.Errorf("ожидалась http.ErrNoCookie, получено: %v", err)
	}
}

func TestParseCookieValue(t *testing.T) {
	aliceSignature := hex.EncodeToString(sign("alice"))

	tests := []struct {
		name    string
		value   string
		wantID  string
		wantErr error
	}{
		{"верная подпись", "alice:" + aliceSignature, "alice", nil},
		{"пустое значение", "", "", ErrNoUserID},
		{"нет разделителя", "alice", "", ErrNoUserID},
		{"пустой ID", ":" + aliceSignature, "", ErrNoUserID},
		{"подменён ID", "bob:" + aliceSignature, "", ErrInvalidSignature},
		{"подпись не hex", "alice:not-hex", "", ErrInvalidSignature},
		{"пустая подпись", "alice:", "", ErrInvalidSignature},
		{"обрезанная подпись", "alice:" + aliceSignature[:10], "", ErrInvalidSignature},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotID, err := parseCookieValue(tt.value)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ошибка: %v, ожидалась: %v", err, tt.wantErr)
			}
			if gotID != tt.wantID {
				t.Errorf("ID: %q, ожидался: %q", gotID, tt.wantID)
			}
		})
	}
}
