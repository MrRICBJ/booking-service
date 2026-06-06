package domain

import "time"

// Status is the lifecycle state of a booking.
type Status string

const (
	StatusHeld      Status = "HELD"
	StatusConfirmed Status = "CONFIRMED"
	StatusCancelled Status = "CANCELLED"
	StatusExpired   Status = "EXPIRED"
)

// Room is a bookable resource.
type Room struct {
	ID   string
	Name string
}

// NewRoom creates a room, rejecting an empty name.
func NewRoom(id, name string) (*Room, error) {
	if name == "" {
		return nil, ErrEmptyRoomName
	}
	return &Room{ID: id, Name: name}, nil
}

// Booking is the aggregate that guards a single reservation's lifecycle. Status
// changes only through the transition methods below, each of which is guarded
// so illegal moves (confirming a cancelled booking, expiring a live hold, …)
// are rejected rather than silently applied.
//
//	free → held → confirmed
//	        ├──→ cancelled
//	        └──→ expired
type Booking struct {
	ID            string
	RoomID        string
	Interval      Interval
	Status        Status
	HoldExpiresAt time.Time
	// Version is bumped on every transition and used for optimistic concurrency
	// control in the storage layer.
	Version   int64
	CreatedAt time.Time
}

// NewHold creates a booking in the HELD state with a time-to-live.
func NewHold(id, roomID string, interval Interval, now time.Time, ttl time.Duration) (*Booking, error) {
	if ttl <= 0 {
		return nil, ErrInvalidTTL
	}
	return &Booking{
		ID:            id,
		RoomID:        roomID,
		Interval:      interval,
		Status:        StatusHeld,
		HoldExpiresAt: now.Add(ttl),
		Version:       0,
		CreatedAt:     now,
	}, nil
}

// Confirm turns a live hold into a confirmed booking.
func (b *Booking) Confirm(now time.Time) error {
	if b.Status != StatusHeld {
		return ErrInvalidTransition
	}
	if !now.Before(b.HoldExpiresAt) {
		return ErrHoldExpired
	}
	b.Status = StatusConfirmed
	b.Version++
	return nil
}

// Cancel releases a held or confirmed booking.
func (b *Booking) Cancel() error {
	if b.Status != StatusHeld && b.Status != StatusConfirmed {
		return ErrInvalidTransition
	}
	b.Status = StatusCancelled
	b.Version++
	return nil
}

// Expire releases a hold whose TTL has elapsed.
func (b *Booking) Expire(now time.Time) error {
	if b.Status != StatusHeld {
		return ErrInvalidTransition
	}
	if now.Before(b.HoldExpiresAt) {
		return ErrInvalidTransition
	}
	b.Status = StatusExpired
	b.Version++
	return nil
}

// Occupies reports whether the booking still holds its slot at time now: a
// confirmed booking always does; a hold does only until its TTL elapses;
// cancelled and expired bookings never do.
func (b *Booking) Occupies(now time.Time) bool {
	switch b.Status {
	case StatusConfirmed:
		return true
	case StatusHeld:
		return now.Before(b.HoldExpiresAt)
	default:
		return false
	}
}

// Clone returns a deep copy, used by stores that must not leak internal state.
func (b *Booking) Clone() *Booking {
	cp := *b
	return &cp
}
