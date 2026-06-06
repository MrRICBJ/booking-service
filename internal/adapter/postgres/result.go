package postgres

import (
	"encoding/json"
	"time"

	"github.com/MrRICBJ/booking-service/internal/domain"
	"github.com/MrRICBJ/booking-service/internal/usecase"
)

// storedResult is the JSON shape persisted under an idempotency key so a retry
// can replay the exact original outcome.
type storedResult struct {
	Booking *storedBooking `json:"booking"`
}

type storedBooking struct {
	ID            string    `json:"id"`
	RoomID        string    `json:"room_id"`
	Start         time.Time `json:"start"`
	End           time.Time `json:"end"`
	Status        string    `json:"status"`
	HoldExpiresAt time.Time `json:"hold_expires_at"`
	Version       int64     `json:"version"`
	CreatedAt     time.Time `json:"created_at"`
}

func encodeResult(res usecase.Result) ([]byte, error) {
	var sr storedResult
	if b := res.Booking; b != nil {
		sr.Booking = &storedBooking{
			ID:            b.ID,
			RoomID:        b.RoomID,
			Start:         b.Interval.Start,
			End:           b.Interval.End,
			Status:        string(b.Status),
			HoldExpiresAt: b.HoldExpiresAt,
			Version:       b.Version,
			CreatedAt:     b.CreatedAt,
		}
	}
	return json.Marshal(sr)
}

func decodeResult(payload []byte) (usecase.Result, error) {
	var sr storedResult
	if err := json.Unmarshal(payload, &sr); err != nil {
		return usecase.Result{}, err
	}
	if sr.Booking == nil {
		return usecase.Result{}, nil
	}
	return usecase.Result{Booking: &domain.Booking{
		ID:            sr.Booking.ID,
		RoomID:        sr.Booking.RoomID,
		Interval:      domain.Interval{Start: sr.Booking.Start, End: sr.Booking.End},
		Status:        domain.Status(sr.Booking.Status),
		HoldExpiresAt: sr.Booking.HoldExpiresAt,
		Version:       sr.Booking.Version,
		CreatedAt:     sr.Booking.CreatedAt,
	}}, nil
}
