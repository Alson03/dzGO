package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shortener/internal/auth"
	"shortener/internal/storage"
)

const (
	testBaseURL = "http://localhost:8080"
	testLongURL = "https://example.com/some/long/path?a=1&b=2"
)

func newTestApp() *App {
	return New(storage.NewMemory(), testBaseURL)
}

// send отправляет запрос в сервис. cookie может быть nil.
func send(handler http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func findUserCookie(response *httptest.ResponseRecorder) *http.Cookie {
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == auth.CookieName {
			return cookie
		}
	}
	return nil
}

func assertStatus(t *testing.T, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Fatalf("статус: %d, ожидался: %d, тело: %s", response.Code, want, response.Body)
	}
}

// shortenURL создаёт короткую ссылку и возвращает её вместе с выданной cookie.
func shortenURL(t *testing.T, handler http.Handler, longURL string, cookie *http.Cookie) (string, *http.Cookie) {
	t.Helper()
	body, err := json.Marshal(shortenRequest{URL: longURL})
	if err != nil {
		t.Fatalf("подготовка запроса: %v", err)
	}

	response := send(handler, http.MethodPost, "/api/shorten", string(body), cookie)
	assertStatus(t, response, http.StatusCreated)

	var result shortenResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("разбор ответа: %v", err)
	}
	return result.Result, findUserCookie(response)
}

func userURLs(t *testing.T, handler http.Handler, cookie *http.Cookie) []storage.UserURL {
	t.Helper()
	response := send(handler, http.MethodGet, "/api/user/urls", "", cookie)
	assertStatus(t, response, http.StatusOK)

	var links []storage.UserURL
	if err := json.Unmarshal(response.Body.Bytes(), &links); err != nil {
		t.Fatalf("разбор ответа: %v", err)
	}
	return links
}

func TestShortenAndRedirect(t *testing.T) {
	handler := newTestApp().Routes()

	shortURL, cookie := shortenURL(t, handler, testLongURL, nil)
	if cookie == nil {
		t.Error("новый пользователь не получил cookie")
	}
	id, ok := strings.CutPrefix(shortURL, testBaseURL+"/")
	if !ok || id == "" {
		t.Fatalf("неожиданная короткая ссылка: %q", shortURL)
	}

	response := send(handler, http.MethodGet, "/"+id, "", nil)
	assertStatus(t, response, http.StatusTemporaryRedirect)
	if got := response.Header().Get("Location"); got != testLongURL {
		t.Errorf("Location: %q, ожидался: %q", got, testLongURL)
	}
}

func TestRedirectUnknownID(t *testing.T) {
	response := send(newTestApp().Routes(), http.MethodGet, "/unknown", "", nil)
	assertStatus(t, response, http.StatusNotFound)
}

func TestShortenRejectsBadRequests(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"пустое тело", ""},
		{"не JSON", "https://example.com"},
		{"неверный тип поля", `{"url": 42}`},
		{"нет поля url", `{}`},
		{"пустой url", `{"url": ""}`},
		{"относительный url", `{"url": "/some/path"}`},
		{"нет хоста", `{"url": "https://"}`},
		{"неподдерживаемая схема", `{"url": "javascript:alert(1)"}`},
		{"слишком большое тело", `{"url": "https://example.com/` + strings.Repeat("a", maxBodyBytes) + `"}`},
	}

	handler := newTestApp().Routes()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := send(handler, http.MethodPost, "/api/shorten", tt.body, nil)
			assertStatus(t, response, http.StatusBadRequest)
		})
	}
}

func TestShortenKeepsValidCookie(t *testing.T) {
	handler := newTestApp().Routes()
	_, cookie := shortenURL(t, handler, testLongURL, nil)

	if _, newCookie := shortenURL(t, handler, testLongURL, cookie); newCookie != nil {
		t.Error("пользователю с верной cookie выдана новая")
	}
}

func TestShortenReplacesBadCookie(t *testing.T) {
	for _, value := range []string{"", "no-separator", "someone:deadbeef"} {
		t.Run("cookie="+value, func(t *testing.T) {
			badCookie := &http.Cookie{Name: auth.CookieName, Value: value}
			_, newCookie := shortenURL(t, newTestApp().Routes(), testLongURL, badCookie)
			if newCookie == nil {
				t.Error("вместо непригодной cookie не выдана новая")
			}
		})
	}
}

func TestShortenRetriesTakenID(t *testing.T) {
	service := newTestApp()
	ids := []string{"same", "same", "other"}
	service.newID = func() (string, error) {
		id := ids[0]
		ids = ids[1:]
		return id, nil
	}
	handler := service.Routes()

	first, _ := shortenURL(t, handler, "https://first.example", nil)
	second, _ := shortenURL(t, handler, "https://second.example", nil)
	if first != testBaseURL+"/same" || second != testBaseURL+"/other" {
		t.Errorf("короткие ссылки: %q и %q", first, second)
	}
}

func TestShortenFailsWhenNoFreeID(t *testing.T) {
	service := newTestApp()
	service.newID = func() (string, error) { return "same", nil }
	handler := service.Routes()

	shortenURL(t, handler, testLongURL, nil)
	response := send(handler, http.MethodPost, "/api/shorten", `{"url": "https://example.com"}`, nil)
	assertStatus(t, response, http.StatusInternalServerError)
}

func TestUserURLsReturnsOnlyOwnLinks(t *testing.T) {
	handler := newTestApp().Routes()

	aliceFirst, alice := shortenURL(t, handler, "https://example.com/alice/1", nil)
	bobOnly, bob := shortenURL(t, handler, "https://example.com/bob", nil)
	aliceSecond, _ := shortenURL(t, handler, "https://example.com/alice/2", alice)

	tests := []struct {
		name   string
		cookie *http.Cookie
		want   []storage.UserURL
	}{
		{"alice", alice, []storage.UserURL{
			{ShortURL: aliceFirst, OriginalURL: "https://example.com/alice/1"},
			{ShortURL: aliceSecond, OriginalURL: "https://example.com/alice/2"},
		}},
		{"bob", bob, []storage.UserURL{
			{ShortURL: bobOnly, OriginalURL: "https://example.com/bob"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := userURLs(t, handler, tt.cookie)
			if len(got) != len(tt.want) {
				t.Fatalf("ссылки: %v, ожидались: %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("ссылка %d: %v, ожидалась: %v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestUserURLsWithoutCookie(t *testing.T) {
	handler := newTestApp().Routes()

	response := send(handler, http.MethodGet, "/api/user/urls", "", nil)
	assertStatus(t, response, http.StatusNoContent)
	cookie := findUserCookie(response)
	if cookie == nil {
		t.Fatal("новый пользователь не получил cookie")
	}

	// С верной cookie, но без ссылок ответ тоже 204, а cookie остаётся прежней.
	response = send(handler, http.MethodGet, "/api/user/urls", "", cookie)
	assertStatus(t, response, http.StatusNoContent)
	if findUserCookie(response) != nil {
		t.Error("пользователю с верной cookie выдана новая")
	}
}

func TestUserURLsWithTamperedCookie(t *testing.T) {
	handler := newTestApp().Routes()
	_, cookie := shortenURL(t, handler, testLongURL, nil)

	// ID остаётся от пользователя со ссылками, а подпись портим.
	userID, _, _ := strings.Cut(cookie.Value, ":")
	tampered := &http.Cookie{Name: auth.CookieName, Value: userID + ":" + strings.Repeat("0", 64)}

	response := send(handler, http.MethodGet, "/api/user/urls", "", tampered)
	assertStatus(t, response, http.StatusNoContent)
	if findUserCookie(response) == nil {
		t.Error("вместо подделанной cookie не выдана новая")
	}
}

func TestUserURLsWithoutUserIDInCookie(t *testing.T) {
	for _, value := range []string{"", "no-separator", ":deadbeef"} {
		t.Run("cookie="+value, func(t *testing.T) {
			cookie := &http.Cookie{Name: auth.CookieName, Value: value}
			response := send(newTestApp().Routes(), http.MethodGet, "/api/user/urls", "", cookie)
			assertStatus(t, response, http.StatusUnauthorized)
		})
	}
}
