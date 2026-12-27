// Package storage хранит сокращённые ссылки в памяти процесса.
package storage

import (
	"errors"
	"sync"
)

// ErrIDExists возвращается, если короткий идентификатор уже занят.
var ErrIDExists = errors.New("короткий идентификатор уже занят")

// UserURL — ссылка, сокращённая пользователем.
type UserURL struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

// Memory — потокобезопасное хранилище ссылок.
// Мьютекс нужен, потому что HTTP-сервер обрабатывает запросы параллельно.
type Memory struct {
	mu       sync.RWMutex
	urls     map[string]string    // короткий идентификатор -> оригинальный URL
	userURLs map[string][]UserURL // ID пользователя -> его ссылки
}

// NewMemory создаёт пустое хранилище.
func NewMemory() *Memory {
	return &Memory{
		urls:     make(map[string]string),
		userURLs: make(map[string][]UserURL),
	}
}

// Save сохраняет ссылку под идентификатором id и привязывает её к пользователю.
// Если идентификатор занят, возвращает ErrIDExists и ничего не меняет.
func (m *Memory) Save(id, userID string, link UserURL) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.urls[id]; exists {
		return ErrIDExists
	}

	m.urls[id] = link.OriginalURL
	m.userURLs[userID] = append(m.userURLs[userID], link)
	return nil
}

// OriginalURL возвращает оригинальный URL по короткому идентификатору.
func (m *Memory) OriginalURL(id string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	originalURL, ok := m.urls[id]
	return originalURL, ok
}

// UserURLs возвращает копию списка ссылок пользователя в порядке создания.
func (m *Memory) UserURLs(userID string) []UserURL {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return append([]UserURL(nil), m.userURLs[userID]...)
}
