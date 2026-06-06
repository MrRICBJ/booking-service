package domain

import "testing"

func TestSlotAvailable(t *testing.T) {
	now := ts(t, "2026-01-01T00:00:00Z")
	want := mustInterval(t, "2026-01-02T10:00:00Z", "2026-01-02T12:00:00Z")

	occupying := &Booking{
		ID: "x", RoomID: "r", Status: StatusConfirmed,
		Interval: mustInterval(t, "2026-01-02T11:00:00Z", "2026-01-02T13:00:00Z"),
	}
	if SlotAvailable(want, []*Booking{occupying}, now) {
		t.Fatal("an overlapping confirmed booking must block the slot")
	}

	cancelled := &Booking{ID: "y", RoomID: "r", Status: StatusCancelled, Interval: want}
	expired := &Booking{ID: "z", RoomID: "r", Status: StatusExpired, Interval: want}
	disjoint := &Booking{
		ID: "d", RoomID: "r", Status: StatusConfirmed,
		Interval: mustInterval(t, "2026-01-02T12:00:00Z", "2026-01-02T13:00:00Z"),
	}
	if !SlotAvailable(want, []*Booking{cancelled, expired, disjoint}, now) {
		t.Fatal("cancelled, expired and non-overlapping bookings must not block")
	}
}
