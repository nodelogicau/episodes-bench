package play

import (
	"strings"
	"testing"
	"time"

	"github.com/nodelogicau/episodes-bench/internal/scenario"
)

func TestCheckNow(t *testing.T) {
	loc, _ := time.LoadLocation("Australia/Melbourne")
	s := &scenario.Scenario{Earliest: "11:00"}
	at := func(h, m int) time.Time { return time.Date(2026, 12, 4, h, m, 0, 0, loc) }

	// Run too early: skipped, and reported as skipped.
	if msg := checkNow(s, loc, at(8, 30), at(8, 29)); !strings.HasPrefix(msg, "skipped") {
		t.Errorf("08:30 with earliest 11:00: %q", msg)
	}
	if msg := checkNow(s, loc, at(11, 0), at(10, 59)); msg != "" {
		t.Errorf("11:00 with earliest 11:00: %q", msg)
	}
	// A seed built before midnight and a first turn after it resolve
	// against different days.
	if msg := checkNow(&scenario.Scenario{}, loc, at(0, 0), at(0, 0).Add(-time.Minute)); msg == "" || strings.HasPrefix(msg, "skipped") {
		t.Errorf("midnight crossing: %q", msg)
	}
}
