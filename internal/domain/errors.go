package domain

import "errors"

// Domain errors. Adapters translate these into transport-specific codes
// (e.g. gRPC status codes) at the boundary.
var (
	ErrInvalidInterval   = errors.New("interval end must be after start")
	ErrEmptyRoomName     = errors.New("room name must not be empty")
	ErrInvalidTTL        = errors.New("ttl must be positive")
	ErrSlotUnavailable   = errors.New("slot overlaps an existing booking")
	ErrInvalidTransition = errors.New("invalid booking state transition")
	ErrHoldExpired       = errors.New("hold has expired")
	ErrRoomNotFound      = errors.New("room not found")
	ErrBookingNotFound   = errors.New("booking not found")
)
