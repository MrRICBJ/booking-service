package usecase

import "errors"

// Input-validation errors raised before any state is touched.
var (
	ErrMissingIdempotencyKey = errors.New("idempotency key is required")
	ErrEmptyRoomID           = errors.New("room id is required")
	ErrEmptyBookingID        = errors.New("booking id is required")
)
