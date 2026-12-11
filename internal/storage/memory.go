package storage

import (
	"strconv"
	"sync"
)

type Link struct {
	ID          string
	OriginalURL string
}

type Memory struct {
	mu     sync.RWMutex
	nextID uint64
	byID   map[string]string
	byUser map[string][]string
}

func NewMemory() *Memory {
	return &Memory{
		byID:   make(map[string]string),
		byUser: make(map[string][]string),
	}
}

func (m *Memory) Save(userID, originalURL string) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.nextID++
	id := strconv.FormatUint(m.nextID, 36)
	m.byID[id] = originalURL
	m.byUser[userID] = append(m.byUser[userID], id)
	return id
}

func (m *Memory) Find(id string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	originalURL, ok := m.byID[id]
	return originalURL, ok
}

func (m *Memory) List(userID string) []Link {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ids := m.byUser[userID]
	links := make([]Link, 0, len(ids))
	for _, id := range ids {
		links = append(links, Link{ID: id, OriginalURL: m.byID[id]})
	}
	return links
}
