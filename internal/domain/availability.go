package domain

import "time"

// SlotAvailable reports whether interval can be booked on a room given the
// room's existing bookings: the slot is free unless a booking that still
// occupies its range at time now overlaps the requested interval.
func SlotAvailable(interval Interval, existing []*Booking, now time.Time) bool {
	for _, b := range existing {
		if b.Occupies(now) && b.Interval.Overlaps(interval) {
			return false
		}
	}
	return true
}
