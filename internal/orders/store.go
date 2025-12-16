package orders

import (
	"errors"
	"sort"
	"sync"
)

var ErrNotFound = errors.New("order not found")

type Store struct {
	mu     sync.RWMutex
	byID   map[string]Order
	byUser map[string][]string // user -> order IDs
}

func NewStore() *Store {
	return &Store{
		byID:   map[string]Order{},
		byUser: map[string][]string{},
	}
}

func (s *Store) Put(o Order) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.byID[o.ID] = o
	s.byUser[o.UserID] = append(s.byUser[o.UserID], o.ID)
}

func (s *Store) Get(id string) (Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	o, ok := s.byID[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	return o, nil
}

func (s *Store) ListByUser(userID string, limit int) ([]Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ids := s.byUser[userID]
	if len(ids) == 0 {
		return []Order{}, nil
	}

	if limit <= 0 || limit > len(ids) {
		limit = len(ids)
	}

	// newest first based on CreatedUnix (store doesn't keep sorted index; we sort each time for simplicity)
	orders := make([]Order, 0, limit)
	for _, id := range ids {
		orders = append(orders, s.byID[id])
	}
	sort.Slice(orders, func(i, j int) bool { return orders[i].CreatedUnix > orders[j].CreatedUnix })

	if limit < len(orders) {
		orders = orders[:limit]
	}
	return orders, nil
}
