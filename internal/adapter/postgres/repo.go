// Package postgres is a PostgreSQL-backed implementation of usecase.Repository
// built on pgx. Double-booking is prevented at two levels: the write path locks
// the room row (SELECT ... FOR UPDATE) and re-checks availability, and the
// schema carries an exclusion constraint that physically forbids two active
// bookings from overlapping on the same room.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MrRICBJ/booking-service/internal/domain"
	"github.com/MrRICBJ/booking-service/internal/usecase"
)

type Repo struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

var errConcurrentUpdate = errors.New("booking modified concurrently")

const selectBooking = `SELECT id, room_id, lower(during), upper(during), status, hold_expires_at, version, created_at FROM bookings`

func (r *Repo) CreateRoom(ctx context.Context, room *domain.Room) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO rooms (id, name) VALUES ($1, $2)`, room.ID, room.Name)
	return err
}

func (r *Repo) GetRoom(ctx context.Context, id string) (*domain.Room, error) {
	var name string
	err := r.pool.QueryRow(ctx, `SELECT name FROM rooms WHERE id = $1`, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrRoomNotFound
	}
	if err != nil {
		return nil, err
	}
	return &domain.Room{ID: id, Name: name}, nil
}

func (r *Repo) GetBooking(ctx context.Context, id string) (*domain.Booking, error) {
	return scanBooking(r.pool.QueryRow(ctx, selectBooking+` WHERE id = $1`, id))
}

func (r *Repo) Atomically(ctx context.Context, fn func(usecase.Tx) error) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(&pgTx{tx: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repo) ExpireHolds(ctx context.Context, now time.Time) (int, error) {
	tag, err := r.pool.Exec(ctx,
		`UPDATE bookings SET status = 'EXPIRED', version = version + 1
		  WHERE status = 'HELD' AND hold_expires_at <= $1`, now)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanBooking(row rowScanner) (*domain.Booking, error) {
	var (
		id, roomID, st                 string
		start, end, holdExp, createdAt time.Time
		version                        int64
	)
	if err := row.Scan(&id, &roomID, &start, &end, &st, &holdExp, &version, &createdAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrBookingNotFound
		}
		return nil, err
	}
	return &domain.Booking{
		ID:            id,
		RoomID:        roomID,
		Interval:      domain.Interval{Start: start, End: end},
		Status:        domain.Status(st),
		HoldExpiresAt: holdExp,
		Version:       version,
		CreatedAt:     createdAt,
	}, nil
}

// isExclusionViolation reports whether err is the Postgres exclusion-constraint
// error (SQLSTATE 23P01) raised when an overlapping booking is inserted.
func isExclusionViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23P01"
}
