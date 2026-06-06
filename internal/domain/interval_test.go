package domain

import (
	"errors"
	"testing"
	"time"
)

func ts(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

func mustInterval(t *testing.T, a, b string) Interval {
	t.Helper()
	iv, err := NewInterval(ts(t, a), ts(t, b))
	if err != nil {
		t.Fatalf("NewInterval: %v", err)
	}
	return iv
}

func TestNewIntervalRejectsInverted(t *testing.T) {
	start := ts(t, "2026-01-02T10:00:00Z")
	end := ts(t, "2026-01-02T09:00:00Z")
	if _, err := NewInterval(start, end); !errors.Is(err, ErrInvalidInterval) {
		t.Fatalf("inverted: want ErrInvalidInterval, got %v", err)
	}
	if _, err := NewInterval(start, start); !errors.Is(err, ErrInvalidInterval) {
		t.Fatalf("empty: want ErrInvalidInterval, got %v", err)
	}
}

func TestIntervalOverlap(t *testing.T) {
	base := mustInterval(t, "2026-01-02T10:00:00Z", "2026-01-02T12:00:00Z")
	cases := map[string]struct {
		iv   Interval
		want bool
	}{
		"identical":       {mustInterval(t, "2026-01-02T10:00:00Z", "2026-01-02T12:00:00Z"), true},
		"partial overlap": {mustInterval(t, "2026-01-02T11:00:00Z", "2026-01-02T13:00:00Z"), true},
		"contained":       {mustInterval(t, "2026-01-02T10:30:00Z", "2026-01-02T11:00:00Z"), true},
		"touching after":  {mustInterval(t, "2026-01-02T12:00:00Z", "2026-01-02T13:00:00Z"), false},
		"touching before": {mustInterval(t, "2026-01-02T09:00:00Z", "2026-01-02T10:00:00Z"), false},
		"disjoint":        {mustInterval(t, "2026-01-02T13:00:00Z", "2026-01-02T14:00:00Z"), false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := base.Overlaps(tc.iv); got != tc.want {
				t.Fatalf("base.Overlaps=%v want %v", got, tc.want)
			}
			// Overlap is symmetric.
			if got := tc.iv.Overlaps(base); got != tc.want {
				t.Fatalf("reversed Overlaps=%v want %v", got, tc.want)
			}
		})
	}
}
