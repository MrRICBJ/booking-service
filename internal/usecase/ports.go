package usecase

import (
	"context"
	"time"

	"github.com/MrRICBJ/booking-service/internal/domain"
)

// Clock abstracts the current time so business logic stays deterministic in
// tests.
type Clock interface {
	Now() time.Time
}

// IDGenerator produces unique identifiers for rooms and bookings.
type IDGenerator interface {
	NewID() string
}

// Result is the outcome of a mutating operation: the affected booking.
type Result struct {
	Booking *domain.Booking
}

// Repository is the persistence port. Mutations run inside Atomically so the
// availability check, the booking write and the idempotency record commit
// together or not at all.
type Repository interface {
	CreateRoom(ctx context.Context, room *domain.Room) error
	GetRoom(ctx context.Context, id string) (*domain.Room, error)
	GetBooking(ctx context.Context, id string) (*domain.Booking, error)
	Atomically(ctx context.Context, fn func(Tx) error) error
	// ExpireHolds releases every hold whose TTL elapsed at or before now and
	// returns how many were expired. Run periodically to free abandoned slots.
	ExpireHolds(ctx context.Context, now time.Time) (int, error)
}

// Tx is the transactional unit of work passed to Repository.Atomically.
type Tx interface {
	// LockRoom row-locks the room so concurrent holds on the same room
	// serialize across the availability check and the insert that follows.
	LockRoom(ctx context.Context, roomID string) (*domain.Room, error)
	// ActiveOverlapping returns the room's bookings that still occupy their
	// slot at now and overlap interval.
	ActiveOverlapping(ctx context.Context, roomID string, interval domain.Interval, now time.Time) ([]*domain.Booking, error)
	LockBooking(ctx context.Context, id string) (*domain.Booking, error)
	InsertBooking(ctx context.Context, b *domain.Booking) error
	UpdateBooking(ctx context.Context, b *domain.Booking) error

	LookupIdempotent(ctx context.Context, key string) (Result, bool, error)
	SaveIdempotent(ctx context.Context, key string, res Result) error
}
