package storage

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

func TestSaveRejectsTakenID(t *testing.T) {
	store := NewMemory()

	if err := store.Save("abc", "user-1", UserURL{OriginalURL: "https://first.example"}); err != nil {
		t.Fatalf("первое сохранение: %v", err)
	}
	err := store.Save("abc", "user-2", UserURL{OriginalURL: "https://second.example"})
	if !errors.Is(err, ErrIDExists) {
		t.Fatalf("ожидалась ErrIDExists, получено: %v", err)
	}

	if got, _ := store.OriginalURL("abc"); got != "https://first.example" {
		t.Errorf("ссылка перезаписана: %q", got)
	}
	if got := store.UserURLs("user-2"); len(got) != 0 {
		t.Errorf("у user-2 не должно быть ссылок, получено: %v", got)
	}
}

func TestUserURLsReturnsCopy(t *testing.T) {
	store := NewMemory()
	if err := store.Save("abc", "user-1", UserURL{OriginalURL: "https://example.com"}); err != nil {
		t.Fatalf("сохранение: %v", err)
	}

	store.UserURLs("user-1")[0].OriginalURL = "https://changed.example"

	if got := store.UserURLs("user-1")[0].OriginalURL; got != "https://example.com" {
		t.Errorf("данные хранилища изменены снаружи: %q", got)
	}
}

func TestConcurrentSave(t *testing.T) {
	const count = 100
	store := NewMemory()

	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := store.Save(fmt.Sprintf("id-%d", i), "user-1", UserURL{}); err != nil {
				t.Errorf("сохранение %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()

	if got := len(store.UserURLs("user-1")); got != count {
		t.Errorf("сохранено ссылок: %d, ожидалось: %d", got, count)
	}
}
