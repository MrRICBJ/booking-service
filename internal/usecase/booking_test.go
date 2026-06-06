package usecase_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MrRICBJ/booking-service/internal/adapter/memory"
	"github.com/MrRICBJ/booking-service/internal/domain"
	"github.com/MrRICBJ/booking-service/internal/usecase"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type seqIDs struct {
	prefix string
	n      atomic.Int64
}

func (s *seqIDs) NewID() string { return fmt.Sprintf("%s-%d", s.prefix, s.n.Add(1)) }

func newService() (*usecase.Service, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := usecase.NewService(memory.NewStore(), clock, &seqIDs{prefix: "id"}, log)
	return svc, clock
}

func interval(t *testing.T, a, b string) domain.Interval {
	t.Helper()
	start, err := time.Parse(time.RFC3339, a)
	if err != nil {
		t.Fatalf("parse %q: %v", a, err)
	}
	end, err := time.Parse(time.RFC3339, b)
	if err != nil {
		t.Fatalf("parse %q: %v", b, err)
	}
	iv, err := domain.NewInterval(start, end)
	if err != nil {
		t.Fatalf("NewInterval: %v", err)
	}
	return iv
}

func mustRoom(t *testing.T, svc *usecase.Service) string {
	t.Helper()
	room, err := svc.CreateRoom(context.Background(), "Room 101")
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	return room.ID
}

func TestHoldThenConfirm(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService()
	room := mustRoom(t, svc)

	held, err := svc.Hold(ctx, usecase.HoldCommand{
		IdempotencyKey: "h1", RoomID: room,
		Interval: interval(t, "2026-02-01T10:00:00Z", "2026-02-01T12:00:00Z"), TTL: time.Minute,
	})
	if err != nil {
		t.Fatalf("Hold: %v", err)
	}
	if held.Booking.Status != domain.StatusHeld {
		t.Fatalf("want HELD, got %s", held.Booking.Status)
	}

	conf, err := svc.Confirm(ctx, usecase.ConfirmCommand{IdempotencyKey: "c1", BookingID: held.Booking.ID})
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	if conf.Booking.Status != domain.StatusConfirmed {
		t.Fatalf("want CONFIRMED, got %s", conf.Booking.Status)
	}
}

func TestHoldRejectsOverlap(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService()
	room := mustRoom(t, svc)

	if _, err := svc.Hold(ctx, usecase.HoldCommand{
		IdempotencyKey: "h1", RoomID: room,
		Interval: interval(t, "2026-02-01T10:00:00Z", "2026-02-01T12:00:00Z"), TTL: time.Minute,
	}); err != nil {
		t.Fatalf("first hold: %v", err)
	}

	_, err := svc.Hold(ctx, usecase.HoldCommand{
		IdempotencyKey: "h2", RoomID: room,
		Interval: interval(t, "2026-02-01T11:00:00Z", "2026-02-01T13:00:00Z"), TTL: time.Minute,
	})
	if !errors.Is(err, domain.ErrSlotUnavailable) {
		t.Fatalf("want ErrSlotUnavailable, got %v", err)
	}
}

func TestNonOverlappingHoldsSucceed(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService()
	room := mustRoom(t, svc)

	if _, err := svc.Hold(ctx, usecase.HoldCommand{
		IdempotencyKey: "h1", RoomID: room,
		Interval: interval(t, "2026-02-01T10:00:00Z", "2026-02-01T12:00:00Z"), TTL: time.Minute,
	}); err != nil {
		t.Fatalf("hold A: %v", err)
	}
	// Back-to-back interval: ends/starts touch but do not overlap.
	if _, err := svc.Hold(ctx, usecase.HoldCommand{
		IdempotencyKey: "h2", RoomID: room,
		Interval: interval(t, "2026-02-01T12:00:00Z", "2026-02-01T14:00:00Z"), TTL: time.Minute,
	}); err != nil {
		t.Fatalf("hold B (back-to-back): %v", err)
	}
}

func TestConfirmIdempotent(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService()
	room := mustRoom(t, svc)
	held, _ := svc.Hold(ctx, usecase.HoldCommand{
		IdempotencyKey: "h1", RoomID: room,
		Interval: interval(t, "2026-02-01T10:00:00Z", "2026-02-01T12:00:00Z"), TTL: time.Minute,
	})

	first, err := svc.Confirm(ctx, usecase.ConfirmCommand{IdempotencyKey: "c1", BookingID: held.Booking.ID})
	if err != nil {
		t.Fatalf("confirm 1: %v", err)
	}
	second, err := svc.Confirm(ctx, usecase.ConfirmCommand{IdempotencyKey: "c1", BookingID: held.Booking.ID})
	if err != nil {
		t.Fatalf("confirm 2: %v", err)
	}

	if first.Booking.Version != second.Booking.Version {
		t.Fatalf("retry changed version: %d vs %d", first.Booking.Version, second.Booking.Version)
	}
	got, _ := svc.GetBooking(ctx, held.Booking.ID)
	if got.Status != domain.StatusConfirmed || got.Version != 1 {
		t.Fatalf("idempotent confirm applied twice: status=%s version=%d", got.Status, got.Version)
	}
}

func TestExpireSweepFreesSlot(t *testing.T) {
	ctx := context.Background()
	svc, clock := newService()
	room := mustRoom(t, svc)
	iv := interval(t, "2026-02-01T10:00:00Z", "2026-02-01T12:00:00Z")

	held, err := svc.Hold(ctx, usecase.HoldCommand{IdempotencyKey: "h1", RoomID: room, Interval: iv, TTL: time.Minute})
	if err != nil {
		t.Fatalf("hold: %v", err)
	}
	// Slot is taken while the hold is live.
	if _, err := svc.Hold(ctx, usecase.HoldCommand{IdempotencyKey: "h2", RoomID: room, Interval: iv, TTL: time.Minute}); !errors.Is(err, domain.ErrSlotUnavailable) {
		t.Fatalf("want ErrSlotUnavailable while held, got %v", err)
	}

	clock.advance(2 * time.Minute) // let the TTL elapse
	n, err := svc.ExpireSweep(ctx)
	if err != nil || n != 1 {
		t.Fatalf("ExpireSweep: n=%d err=%v", n, err)
	}
	got, _ := svc.GetBooking(ctx, held.Booking.ID)
	if got.Status != domain.StatusExpired {
		t.Fatalf("swept hold should be EXPIRED, got %s", got.Status)
	}
	// Slot is bookable again.
	if _, err := svc.Hold(ctx, usecase.HoldCommand{IdempotencyKey: "h3", RoomID: room, Interval: iv, TTL: time.Minute}); err != nil {
		t.Fatalf("hold after expiry should succeed, got %v", err)
	}
}

// Many concurrent holds on the same room for overlapping dates must collapse to
// exactly one winner; the rest must see a conflict, never a second booking.
func TestConcurrentHoldsNoDoubleBooking(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService()
	room := mustRoom(t, svc)
	iv := interval(t, "2026-02-01T10:00:00Z", "2026-02-01T12:00:00Z")

	const attempts = 100
	var success, conflict atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := svc.Hold(ctx, usecase.HoldCommand{
				IdempotencyKey: fmt.Sprintf("k-%d", i),
				RoomID:         room,
				Interval:       iv,
				TTL:            time.Minute,
			})
			switch {
			case err == nil:
				success.Add(1)
			case errors.Is(err, domain.ErrSlotUnavailable):
				conflict.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	wg.Wait()

	if success.Load() != 1 || conflict.Load() != attempts-1 {
		t.Fatalf("want exactly 1 winner / %d conflicts, got %d / %d", attempts-1, success.Load(), conflict.Load())
	}
}
