// Package sys provides production implementations of the usecase ports backed
// by the standard library and the host system.
package sys

import (
	"time"

	"github.com/google/uuid"
)

// Clock returns the real wall-clock time.
type Clock struct{}

func (Clock) Now() time.Time { return time.Now() }

// UUIDGenerator produces random UUIDv4 identifiers.
type UUIDGenerator struct{}

func (UUIDGenerator) NewID() string { return uuid.NewString() }
