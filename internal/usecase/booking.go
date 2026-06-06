package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/MrRICBJ/booking-service/internal/domain"
)

// Service implements the booking use cases. It orchestrates the domain model
// and the persistence port and holds no transport or storage details itself.
type Service struct {
	repo  Repository
	clock Clock
	ids   IDGenerator
	log   *slog.Logger
}

// NewService wires a Service. A nil logger falls back to slog.Default.
func NewService(repo Repository, clock Clock, ids IDGenerator, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, clock: clock, ids: ids, log: log}
}

// CreateRoom registers a new bookable room.
func (s *Service) CreateRoom(ctx context.Context, name string) (*domain.Room, error) {
	room, err := domain.NewRoom(s.ids.NewID(), name)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateRoom(ctx, room); err != nil {
		return nil, err
	}
	return room, nil
}

// GetBooking returns the current state of a booking.
func (s *Service) GetBooking(ctx context.Context, id string) (*domain.Booking, error) {
	if id == "" {
		return nil, ErrEmptyBookingID
	}
	return s.repo.GetBooking(ctx, id)
}

// HoldCommand requests a temporary hold on a room for an interval.
type HoldCommand struct {
	IdempotencyKey string
	RoomID         string
	Interval       domain.Interval
	TTL            time.Duration
}

// Hold reserves a slot if it is free, holding it for the command's TTL. The
// room row is locked for the whole transaction so a concurrent hold on the same
// room cannot slip between the availability check and the insert — this is what
// makes double-booking impossible under load.
func (s *Service) Hold(ctx context.Context, cmd HoldCommand) (Result, error) {
	if cmd.IdempotencyKey == "" {
		return Result{}, ErrMissingIdempotencyKey
	}
	if cmd.RoomID == "" {
		return Result{}, ErrEmptyRoomID
	}
	if cmd.TTL <= 0 {
		return Result{}, domain.ErrInvalidTTL
	}

	var result Result
	err := s.repo.Atomically(ctx, func(tx Tx) error {
		if prev, ok, err := tx.LookupIdempotent(ctx, cmd.IdempotencyKey); err != nil {
			return err
		} else if ok {
			result = prev
			return nil
		}
		if _, err := tx.LockRoom(ctx, cmd.RoomID); err != nil {
			return err
		}
		now := s.clock.Now()
		overlapping, err := tx.ActiveOverlapping(ctx, cmd.RoomID, cmd.Interval, now)
		if err != nil {
			return err
		}
		if len(overlapping) > 0 {
			return domain.ErrSlotUnavailable
		}
		booking, err := domain.NewHold(s.ids.NewID(), cmd.RoomID, cmd.Interval, now, cmd.TTL)
		if err != nil {
			return err
		}
		if err := tx.InsertBooking(ctx, booking); err != nil {
			return err
		}
		result = Result{Booking: booking}
		if err := tx.SaveIdempotent(ctx, cmd.IdempotencyKey, result); err != nil {
			return err
		}
		s.log.DebugContext(ctx, "slot held",
			slog.String("booking_id", booking.ID), slog.String("room_id", booking.RoomID))
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

// ConfirmCommand turns a live hold into a confirmed booking.
type ConfirmCommand struct {
	IdempotencyKey string
	BookingID      string
}

func (s *Service) Confirm(ctx context.Context, cmd ConfirmCommand) (Result, error) {
	return s.transition(ctx, cmd.IdempotencyKey, cmd.BookingID, func(b *domain.Booking) error {
		return b.Confirm(s.clock.Now())
	})
}

// CancelCommand releases a held or confirmed booking.
type CancelCommand struct {
	IdempotencyKey string
	BookingID      string
}

func (s *Service) Cancel(ctx context.Context, cmd CancelCommand) (Result, error) {
	return s.transition(ctx, cmd.IdempotencyKey, cmd.BookingID, func(b *domain.Booking) error {
		return b.Cancel()
	})
}

// transition applies an idempotent state change to an existing booking.
func (s *Service) transition(ctx context.Context, key, bookingID string, apply func(*domain.Booking) error) (Result, error) {
	if key == "" {
		return Result{}, ErrMissingIdempotencyKey
	}
	if bookingID == "" {
		return Result{}, ErrEmptyBookingID
	}

	var result Result
	err := s.repo.Atomically(ctx, func(tx Tx) error {
		if prev, ok, err := tx.LookupIdempotent(ctx, key); err != nil {
			return err
		} else if ok {
			result = prev
			return nil
		}
		b, err := tx.LockBooking(ctx, bookingID)
		if err != nil {
			return err
		}
		if err := apply(b); err != nil {
			return err
		}
		if err := tx.UpdateBooking(ctx, b); err != nil {
			return err
		}
		result = Result{Booking: b}
		return tx.SaveIdempotent(ctx, key, result)
	})
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

// ExpireSweep releases all holds whose TTL has elapsed, freeing their slots for
// new bookings. It is the maintenance counterpart that keeps the availability
// view honest.
func (s *Service) ExpireSweep(ctx context.Context) (int, error) {
	return s.repo.ExpireHolds(ctx, s.clock.Now())
}
