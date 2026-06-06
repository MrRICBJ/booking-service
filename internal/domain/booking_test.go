package domain

import (
	"errors"
	"testing"
	"time"
)

func heldBooking(t *testing.T, now time.Time, ttl time.Duration) *Booking {
	t.Helper()
	iv := mustInterval(t, "2026-01-02T10:00:00Z", "2026-01-02T12:00:00Z")
	b, err := NewHold("b1", "room1", iv, now, ttl)
	if err != nil {
		t.Fatalf("NewHold: %v", err)
	}
	return b
}

func TestNewHold(t *testing.T) {
	now := ts(t, "2026-01-01T00:00:00Z")
	b := heldBooking(t, now, time.Minute)
	if b.Status != StatusHeld {
		t.Fatalf("want HELD, got %s", b.Status)
	}
	if !b.HoldExpiresAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("bad expiry %v", b.HoldExpiresAt)
	}
	if _, err := NewHold("b", "r", b.Interval, now, 0); !errors.Is(err, ErrInvalidTTL) {
		t.Fatalf("want ErrInvalidTTL, got %v", err)
	}
}

func TestConfirmLiveHold(t *testing.T) {
	now := ts(t, "2026-01-01T00:00:00Z")
	b := heldBooking(t, now, time.Minute)
	if err := b.Confirm(now.Add(30 * time.Second)); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	if b.Status != StatusConfirmed || b.Version != 1 {
		t.Fatalf("state %s v%d", b.Status, b.Version)
	}
}

func TestConfirmExpiredHoldRejected(t *testing.T) {
	now := ts(t, "2026-01-01T00:00:00Z")
	b := heldBooking(t, now, time.Minute)
	if err := b.Confirm(now.Add(2 * time.Minute)); !errors.Is(err, ErrHoldExpired) {
		t.Fatalf("want ErrHoldExpired, got %v", err)
	}
	if b.Status != StatusHeld {
		t.Fatalf("rejected confirm changed status to %s", b.Status)
	}
}

func TestIllegalTransitions(t *testing.T) {
	now := ts(t, "2026-01-01T00:00:00Z")
	b := heldBooking(t, now, time.Minute)
	if err := b.Cancel(); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if err := b.Confirm(now); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("confirm after cancel: want ErrInvalidTransition, got %v", err)
	}
	if err := b.Cancel(); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("double cancel: want ErrInvalidTransition, got %v", err)
	}
}

func TestExpireTransition(t *testing.T) {
	now := ts(t, "2026-01-01T00:00:00Z")
	b := heldBooking(t, now, time.Minute)
	if err := b.Expire(now); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expire before ttl: want ErrInvalidTransition, got %v", err)
	}
	if err := b.Expire(now.Add(time.Minute)); err != nil {
		t.Fatalf("Expire: %v", err)
	}
	if b.Status != StatusExpired {
		t.Fatalf("want EXPIRED, got %s", b.Status)
	}
}

func TestOccupies(t *testing.T) {
	now := ts(t, "2026-01-01T00:00:00Z")
	b := heldBooking(t, now, time.Minute)
	if !b.Occupies(now) {
		t.Fatal("a live hold should occupy its slot")
	}
	if b.Occupies(now.Add(2 * time.Minute)) {
		t.Fatal("a hold past its TTL should not occupy")
	}
	if err := b.Confirm(now); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	if !b.Occupies(now.Add(time.Hour)) {
		t.Fatal("a confirmed booking should always occupy")
	}
}
