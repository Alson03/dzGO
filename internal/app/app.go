// Package app содержит HTTP-хендлеры и логику сервиса сокращения ссылок.
package app

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"

	"shortener/internal/auth"
	"shortener/internal/storage"
)

const (
	shortIDBytes  = 6       // 6 случайных байт дают 8 символов base64url
	maxIDAttempts = 10      // сколько раз пробуем подобрать свободный идентификатор
	maxBodyBytes  = 1 << 20 // 1 МиБ
)

// App объединяет зависимости HTTP-хендлеров.
type App struct {
	store   *storage.Memory
	baseURL string
	newID   func() (string, error) // подменяется в тестах
}

type shortenRequest struct {
	URL string `json:"url"`
}

type shortenResponse struct {
	Result string `json:"result"`
}

// New создаёт приложение. baseURL — адрес сервиса без завершающего слеша,
// с него начинаются все короткие ссылки.
func New(store *storage.Memory, baseURL string) *App {
	return &App{store: store, baseURL: baseURL, newID: newShortID}
}

// Routes возвращает обработчик со всеми маршрутами сервиса.
func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/shorten", a.handleShorten)
	mux.HandleFunc("GET /api/user/urls", a.handleUserURLs)
	mux.HandleFunc("GET /{id}", a.handleRedirect)
	return mux
}

// handleShorten создаёт короткую ссылку и привязывает её к пользователю.
func (a *App) handleShorten(w http.ResponseWriter, r *http.Request) {
	// Здесь любая непригодная cookie, даже пустая, заменяется новой.
	userID, err := auth.UserID(r)
	if err != nil {
		userID, err = auth.IssueCookie(w)
		if err != nil {
			internalError(w, err)
			return
		}
	}

	var request shortenRequest
	body := http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(body).Decode(&request); err != nil {
		http.Error(w, "некорректный JSON", http.StatusBadRequest)
		return
	}
	if !isValidURL(request.URL) {
		http.Error(w, "поле url должно содержать абсолютный http(s)-адрес", http.StatusBadRequest)
		return
	}

	shortURL, err := a.shorten(userID, request.URL)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, shortenResponse{Result: shortURL})
}

// handleRedirect перенаправляет с короткой ссылки на оригинальную.
func (a *App) handleRedirect(w http.ResponseWriter, r *http.Request) {
	originalURL, ok := a.store.OriginalURL(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, originalURL, http.StatusTemporaryRedirect)
}

// handleUserURLs возвращает все ссылки текущего пользователя.
func (a *App) handleUserURLs(w http.ResponseWriter, r *http.Request) {
	userID, err := auth.UserID(r)
	if errors.Is(err, auth.ErrNoUserID) {
		http.Error(w, "cookie не содержит ID пользователя", http.StatusUnauthorized)
		return
	}
	if err != nil {
		// Cookie нет или подпись неверна: выдаём новую.
		// У нового пользователя ссылок ещё нет, поэтому ниже сработает 204.
		userID, err = auth.IssueCookie(w)
		if err != nil {
			internalError(w, err)
			return
		}
	}

	links := a.store.UserURLs(userID)
	if len(links) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, links)
}

// shorten сохраняет ссылку под новым идентификатором и возвращает короткий URL.
// Если случайный идентификатор оказался занят, пробует другой.
func (a *App) shorten(userID, originalURL string) (string, error) {
	for attempt := 0; attempt < maxIDAttempts; attempt++ {
		id, err := a.newID()
		if err != nil {
			return "", err
		}

		link := storage.UserURL{ShortURL: a.baseURL + "/" + id, OriginalURL: originalURL}
		err = a.store.Save(id, userID, link)
		if errors.Is(err, storage.ErrIDExists) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("сохранение ссылки: %w", err)
		}
		return link.ShortURL, nil
	}
	return "", fmt.Errorf("не найден свободный идентификатор за %d попыток", maxIDAttempts)
}

func newShortID() (string, error) {
	b := make([]byte, shortIDBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("генерация короткого идентификатора: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func isValidURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Hostname() != ""
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	// Сначала кодируем в буфер, чтобы при ошибке ещё можно было вернуть 500.
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	encoder.SetEscapeHTML(false) // иначе & в ссылках превратится в \u0026
	if err := encoder.Encode(value); err != nil {
		internalError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(body.Bytes()); err != nil {
		log.Printf("отправка ответа: %v", err)
	}
}

func internalError(w http.ResponseWriter, err error) {
	log.Printf("внутренняя ошибка: %v", err)
	http.Error(w, "внутренняя ошибка сервера", http.StatusInternalServerError)
}
