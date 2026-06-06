package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/MrRICBJ/booking-service/internal/domain"
	"github.com/MrRICBJ/booking-service/internal/usecase"
)

// pgTx implements usecase.Tx over a pgx transaction.
type pgTx struct {
	tx pgx.Tx
}

func (t *pgTx) LockRoom(ctx context.Context, roomID string) (*domain.Room, error) {
	var name string
	err := t.tx.QueryRow(ctx, `SELECT name FROM rooms WHERE id = $1 FOR UPDATE`, roomID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrRoomNotFound
	}
	if err != nil {
		return nil, err
	}
	return &domain.Room{ID: roomID, Name: name}, nil
}

func (t *pgTx) ActiveOverlapping(ctx context.Context, roomID string, interval domain.Interval, now time.Time) ([]*domain.Booking, error) {
	rows, err := t.tx.Query(ctx,
		selectBooking+`
		  WHERE room_id = $1
		    AND during && tstzrange($2, $3, '[)')
		    AND (status = 'CONFIRMED' OR (status = 'HELD' AND hold_expires_at > $4))`,
		roomID, interval.Start, interval.End, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*domain.Booking
	for rows.Next() {
		b, err := scanBooking(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (t *pgTx) LockBooking(ctx context.Context, id string) (*domain.Booking, error) {
	return scanBooking(t.tx.QueryRow(ctx, selectBooking+` WHERE id = $1 FOR UPDATE`, id))
}

func (t *pgTx) InsertBooking(ctx context.Context, b *domain.Booking) error {
	_, err := t.tx.Exec(ctx,
		`INSERT INTO bookings (id, room_id, during, status, hold_expires_at, version, created_at)
		 VALUES ($1, $2, tstzrange($3, $4, '[)'), $5, $6, $7, $8)`,
		b.ID, b.RoomID, b.Interval.Start, b.Interval.End, string(b.Status), b.HoldExpiresAt, b.Version, b.CreatedAt)
	if isExclusionViolation(err) {
		return domain.ErrSlotUnavailable
	}
	return err
}

func (t *pgTx) UpdateBooking(ctx context.Context, b *domain.Booking) error {
	// The row is already locked via LockBooking; the version guard adds
	// optimistic protection and advances the stored version in one step.
	tag, err := t.tx.Exec(ctx,
		`UPDATE bookings SET status = $1, hold_expires_at = $2, version = $3
		  WHERE id = $4 AND version = $5`,
		string(b.Status), b.HoldExpiresAt, b.Version, b.ID, b.Version-1)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errConcurrentUpdate
	}
	return nil
}

func (t *pgTx) LookupIdempotent(ctx context.Context, key string) (usecase.Result, bool, error) {
	var payload []byte
	err := t.tx.QueryRow(ctx, `SELECT result FROM idempotency_keys WHERE key = $1`, key).Scan(&payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return usecase.Result{}, false, nil
	}
	if err != nil {
		return usecase.Result{}, false, err
	}
	res, err := decodeResult(payload)
	if err != nil {
		return usecase.Result{}, false, err
	}
	return res, true, nil
}

func (t *pgTx) SaveIdempotent(ctx context.Context, key string, res usecase.Result) error {
	payload, err := encodeResult(res)
	if err != nil {
		return err
	}
	_, err = t.tx.Exec(ctx,
		`INSERT INTO idempotency_keys (key, result) VALUES ($1, $2)
		 ON CONFLICT (key) DO NOTHING`, key, payload)
	return err
}
