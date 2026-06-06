package domain

import "time"

// Interval is a half-open time range [Start, End): Start is inclusive, End is
// exclusive. Because the range is half-open, two intervals that merely touch —
// one ending exactly when the next begins — do not overlap, which is the
// correct behaviour for back-to-back bookings.
type Interval struct {
	Start time.Time
	End   time.Time
}

// NewInterval builds an interval, rejecting empty or inverted ranges.
func NewInterval(start, end time.Time) (Interval, error) {
	if !end.After(start) {
		return Interval{}, ErrInvalidInterval
	}
	return Interval{Start: start, End: end}, nil
}

// Overlaps reports whether two half-open intervals intersect.
func (i Interval) Overlaps(other Interval) bool {
	return i.Start.Before(other.End) && other.Start.Before(i.End)
}
