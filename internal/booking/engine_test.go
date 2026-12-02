package booking

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Monday 2026-12-07 08:00 IST.
var testNow = time.Date(2026, 12, 7, 8, 0, 0, 0, mustLoc("Asia/Kolkata"))

func mustLoc(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return l
}

func testEngine(t *testing.T) *Engine {
	t.Helper()
	biz := &Business{
		ID: "clinic1", Name: "Test Clinic", Timezone: "Asia/Kolkata", SlotStepMin: 30,
		Hours: map[string][]Window{
			"mon": {{Start: "09:00", End: "11:00"}},
			"tue": {{Start: "09:00", End: "11:00"}},
		},
		Holidays: []string{"2026-12-08"},
		Staff:    []Staff{{ID: "drA", Name: "Dr A"}, {ID: "drB", Name: "Dr B"}},
		Services: []Service{
			{ID: "consult", Name: "Consultation", DurationMin: 30},
			{ID: "clean", Name: "Cleaning", DurationMin: 60, StaffIDs: []string{"drB"}},
		},
	}
	if err := biz.Validate(); err != nil {
		t.Fatal(err)
	}
	return NewEngine(biz, NewMemStore(), WithClock(func() time.Time { return testNow }))
}

func at(h, m int) time.Time {
	return time.Date(2026, 12, 7, h, m, 0, 0, testNow.Location())
}

func TestAvailability(t *testing.T) {
	e := testEngine(t)
	ctx := context.Background()

	slots, err := e.Availability(ctx, "consult", "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 4 { // 9:00, 9:30, 10:00, 10:30
		t.Fatalf("got %d slots, want 4", len(slots))
	}

	// Book both doctors at 9:00 -> 9:00 disappears.
	for _, name := range []string{"a", "b"} {
		if _, err := e.Book(ctx, BookRequest{ServiceID: "consult", CustomerPhone: name, Start: at(9, 0)}); err != nil {
			t.Fatal(err)
		}
	}
	slots, _ = e.Availability(ctx, "consult", "", testNow)
	if len(slots) != 3 || !slots[0].Start.Equal(at(9, 30)) {
		t.Fatalf("after booking: %+v", slots)
	}

	// Holiday has no slots.
	slots, _ = e.Availability(ctx, "consult", "", testNow.AddDate(0, 0, 1))
	if len(slots) != 0 {
		t.Fatalf("holiday slots: %d", len(slots))
	}

	// Service restricted to drB: 60 min in a 2h window at 30 min steps = 3 starts.
	slots, _ = e.Availability(ctx, "clean", "", testNow)
	for _, s := range slots {
		if s.StaffID != "drB" {
			t.Fatalf("clean booked with %s", s.StaffID)
		}
	}
}

func TestBookRules(t *testing.T) {
	e := testEngine(t)
	ctx := context.Background()

	cases := []struct {
		name string
		req  BookRequest
		want error
	}{
		{"past", BookRequest{ServiceID: "consult", Start: at(7, 0)}, ErrInPast},
		{"after hours", BookRequest{ServiceID: "consult", Start: at(10, 45)}, ErrOutsideHours},
		{"unknown service", BookRequest{ServiceID: "x", Start: at(9, 0)}, ErrUnknownService},
		{"wrong staff", BookRequest{ServiceID: "clean", StaffID: "drA", Start: at(9, 0)}, ErrUnknownStaff},
	}
	for _, c := range cases {
		if _, err := e.Book(ctx, c.req); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}

	a1, err := e.Book(ctx, BookRequest{ServiceID: "clean", CustomerPhone: "p1", Start: at(9, 0)})
	if err != nil {
		t.Fatal(err)
	}
	// Idempotent retry returns the same appointment.
	again, err := e.Book(ctx, BookRequest{ServiceID: "clean", CustomerPhone: "p1", Start: at(9, 0)})
	if err != nil || again.ID != a1.ID {
		t.Fatalf("idempotent book: %v %s != %s", err, again.ID, a1.ID)
	}
	// Overlapping booking for the only eligible staff fails.
	if _, err := e.Book(ctx, BookRequest{ServiceID: "clean", CustomerPhone: "p2", Start: at(9, 30)}); !errors.Is(err, ErrSlotUnavailable) {
		t.Fatalf("overlap: %v", err)
	}
}

func TestRescheduleAndCancel(t *testing.T) {
	e := testEngine(t)
	ctx := context.Background()

	a, err := e.Book(ctx, BookRequest{ServiceID: "clean", CustomerPhone: "p1", Start: at(9, 0)})
	if err != nil {
		t.Fatal(err)
	}
	// Moving within its own slot range must not conflict with itself.
	moved, err := e.Reschedule(ctx, a.ID, at(9, 30), "")
	if err != nil {
		t.Fatal(err)
	}
	if !moved.End.Equal(at(10, 30)) {
		t.Fatalf("end = %v", moved.End)
	}
	if _, err := e.Cancel(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Cancel(ctx, a.ID); !errors.Is(err, ErrNotActive) {
		t.Fatalf("double cancel: %v", err)
	}
	up, _ := e.Upcoming(ctx, "p1")
	if len(up) != 0 {
		t.Fatalf("upcoming after cancel: %d", len(up))
	}
	// Slot is free again.
	if _, err := e.Book(ctx, BookRequest{ServiceID: "clean", CustomerPhone: "p2", Start: at(9, 30)}); err != nil {
		t.Fatalf("rebook freed slot: %v", err)
	}
}

// Review #3: reschedule uses exactly the staff that was read back, and
// availability ignores the appointment being moved.
func TestRescheduleExactStaffAndExcluding(t *testing.T) {
	e := testEngine(t)
	ctx := context.Background()
	a, err := e.Book(ctx, BookRequest{ServiceID: "consult", StaffID: "drB", CustomerPhone: "p", Start: at(9, 0)})
	if err != nil {
		t.Fatal(err)
	}
	moved, err := e.Reschedule(ctx, a.ID, at(10, 0), "drA")
	if err != nil || moved.StaffID != "drA" {
		t.Fatalf("got %+v, %v; want drA", moved, err)
	}
	// Overlapping times with the appointment's own staff are offered when it's excluded.
	b, _ := e.Book(ctx, BookRequest{ServiceID: "clean", CustomerPhone: "q", Start: at(9, 0)})
	without, _ := e.Availability(ctx, "clean", "", testNow)
	with, _ := e.AvailabilityExcluding(ctx, "clean", "", testNow, b.ID)
	if len(with) <= len(without) {
		t.Fatalf("excluding didn't free overlapping slots: %d vs %d", len(with), len(without))
	}
}
