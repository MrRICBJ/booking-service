// Package memory is an in-memory implementation of usecase.Repository. It backs
// the unit tests and the default runnable binary, so the service works end to
// end with no external infrastructure. A single mutex serializes write
// transactions, standing in for the row-level locks a SQL backend uses.
package memory

import (
	"context"
	"sync"
	"time"

	"github.com/MrRICBJ/booking-service/internal/domain"
	"github.com/MrRICBJ/booking-service/internal/usecase"
)

type Store struct {
	mu       sync.Mutex
	rooms    map[string]domain.Room
	bookings map[string]domain.Booking
	idem     map[string]usecase.Result
}

func NewStore() *Store {
	return &Store{
		rooms:    make(map[string]domain.Room),
		bookings: make(map[string]domain.Booking),
		idem:     make(map[string]usecase.Result),
	}
}

func (s *Store) CreateRoom(_ context.Context, room *domain.Room) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rooms[room.ID] = *room
	return nil
}

func (s *Store) GetRoom(_ context.Context, id string) (*domain.Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rooms[id]
	if !ok {
		return nil, domain.ErrRoomNotFound
	}
	cp := r
	return &cp, nil
}

func (s *Store) GetBooking(_ context.Context, id string) (*domain.Booking, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bookings[id]
	if !ok {
		return nil, domain.ErrBookingNotFound
	}
	return b.Clone(), nil
}

// Atomically runs fn under the store lock. Writes are buffered in the txn and
// flushed only if fn returns nil, giving all-or-nothing semantics.
func (s *Store) Atomically(_ context.Context, fn func(usecase.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx := &txn{store: s}
	if err := fn(tx); err != nil {
		return err
	}
	tx.commit()
	return nil
}

func (s *Store) ExpireHolds(_ context.Context, now time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for id, b := range s.bookings {
		if b.Status == domain.StatusHeld && !now.Before(b.HoldExpiresAt) {
			expired := b
			if err := expired.Expire(now); err != nil {
				continue
			}
			s.bookings[id] = expired
			count++
		}
	}
	return count, nil
}

// txn buffers all writes made inside a single Atomically call.
type txn struct {
	store   *Store
	loaded  map[string]*domain.Booking
	inserts map[string]*domain.Booking
	updates map[string]*domain.Booking
	idem    map[string]usecase.Result
}

func (t *txn) LockRoom(_ context.Context, roomID string) (*domain.Room, error) {
	r, ok := t.store.rooms[roomID]
	if !ok {
		return nil, domain.ErrRoomNotFound
	}
	cp := r
	return &cp, nil
}

func (t *txn) ActiveOverlapping(_ context.Context, roomID string, interval domain.Interval, now time.Time) ([]*domain.Booking, error) {
	var out []*domain.Booking
	for _, b := range t.store.bookings {
		if b.RoomID == roomID && b.Occupies(now) && b.Interval.Overlaps(interval) {
			out = append(out, b.Clone())
		}
	}
	return out, nil
}

func (t *txn) LockBooking(_ context.Context, id string) (*domain.Booking, error) {
	if t.loaded == nil {
		t.loaded = make(map[string]*domain.Booking)
	}
	if b, ok := t.loaded[id]; ok {
		return b, nil
	}
	stored, ok := t.store.bookings[id]
	if !ok {
		return nil, domain.ErrBookingNotFound
	}
	b := stored.Clone()
	t.loaded[id] = b
	return b, nil
}

func (t *txn) InsertBooking(_ context.Context, b *domain.Booking) error {
	if t.inserts == nil {
		t.inserts = make(map[string]*domain.Booking)
	}
	t.inserts[b.ID] = b
	return nil
}

func (t *txn) UpdateBooking(_ context.Context, b *domain.Booking) error {
	if t.updates == nil {
		t.updates = make(map[string]*domain.Booking)
	}
	t.updates[b.ID] = b
	return nil
}

func (t *txn) LookupIdempotent(_ context.Context, key string) (usecase.Result, bool, error) {
	res, ok := t.store.idem[key]
	if !ok {
		return usecase.Result{}, false, nil
	}
	return cloneResult(res), true, nil
}

func (t *txn) SaveIdempotent(_ context.Context, key string, res usecase.Result) error {
	if t.idem == nil {
		t.idem = make(map[string]usecase.Result)
	}
	t.idem[key] = cloneResult(res)
	return nil
}

func (t *txn) commit() {
	for id, b := range t.inserts {
		t.store.bookings[id] = *b
	}
	for id, b := range t.updates {
		t.store.bookings[id] = *b
	}
	for k, v := range t.idem {
		t.store.idem[k] = v
	}
}

func cloneResult(res usecase.Result) usecase.Result {
	if res.Booking == nil {
		return usecase.Result{}
	}
	return usecase.Result{Booking: res.Booking.Clone()}
}
