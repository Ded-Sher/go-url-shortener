package storage_test

import (
	"fmt"
	"sync"
	"testing"

	"shortener/internal/storage"
)

func TestConcurrentSaves(t *testing.T) {
	const requests = 64
	store := storage.NewMemory()
	var workers sync.WaitGroup
	for i := range requests {
		workers.Add(1)
		go func() {
			defer workers.Done()
			original := fmt.Sprintf("https://example.com/%d", i)
			id := store.Save("user", original)
			if got, ok := store.Find(id); !ok || got != original {
				t.Errorf("Find(%q) = %q, %v, want %q, true", id, got, ok, original)
			}
			store.List("user")
		}()
	}
	workers.Wait()

	links := store.List("user")
	if len(links) != requests {
		t.Fatalf("stored %d links, want %d", len(links), requests)
	}
	seen := make(map[string]bool, requests)
	for _, link := range links {
		if seen[link.ID] {
			t.Fatalf("duplicate short ID %q", link.ID)
		}
		seen[link.ID] = true
	}
}
