package credit

import (
	"testing"
	"time"
)

func TestCycle(t *testing.T) {
	for _, tc := range []struct {
		date               string
		closing, due       int
		wantClose, wantDue string
	}{
		{"2026-01-09", 10, 17, "2026-01-10", "2026-01-17"},
		{"2026-01-10", 10, 17, "2026-01-10", "2026-01-17"},
		{"2026-01-11", 10, 17, "2026-02-10", "2026-02-17"},
		{"2024-02-29", 31, 5, "2024-02-29", "2024-03-05"},
		{"2025-02-28", 29, 5, "2025-02-28", "2025-03-05"},
		{"2025-02-28", 30, 31, "2025-02-28", "2025-02-28"},
		{"2026-04-30", 31, 5, "2026-04-30", "2026-05-05"},
		{"2026-05-01", 31, 5, "2026-05-31", "2026-06-05"},
		{"2026-12-07", 12, 5, "2026-12-12", "2027-01-05"},
		{"2026-12-31", 30, 5, "2027-01-30", "2027-02-05"},
	} {
		d, _ := time.Parse("2006-01-02", tc.date)
		close, due, err := Cycle(d, tc.closing, tc.due, 0)
		if err != nil || close.Format("2006-01-02") != tc.wantClose || due.Format("2006-01-02") != tc.wantDue {
			t.Fatalf("%s: %v %v %v", tc.date, close, due, err)
		}
	}
}

func TestMonthlyOccurrenceKeepsOriginalDayAcrossShortMonths(t *testing.T) {
	for _, tc := range []struct {
		start string
		index int
		want  string
	}{
		{"2025-01-29", 1, "2025-02-28"},
		{"2024-01-30", 1, "2024-02-29"},
		{"2025-01-31", 1, "2025-02-28"},
		{"2025-01-31", 2, "2025-03-31"},
		{"2026-12-31", 1, "2027-01-31"},
	} {
		start, err := time.Parse("2006-01-02", tc.start)
		if err != nil {
			t.Fatal(err)
		}
		if got := OccurrenceAt(start, "MONTHLY", tc.index).Format("2006-01-02"); got != tc.want {
			t.Errorf("%s + %d months = %s, want %s", tc.start, tc.index, got, tc.want)
		}
	}
}

func TestCivilDateUsesSaoPauloAtUtcMidnight(t *testing.T) {
	for _, tc := range []struct{ timestamp, want string }{
		{"2026-12-31T02:59:59Z", "2026-12-30"},
		{"2026-12-31T03:00:00Z", "2026-12-31"},
		{"2027-01-01T02:59:59Z", "2026-12-31"},
		{"2027-01-01T03:00:00Z", "2027-01-01"},
	} {
		instant, err := time.Parse(time.RFC3339, tc.timestamp)
		if err != nil {
			t.Fatal(err)
		}
		if got := CivilDate(instant).Format("2006-01-02"); got != tc.want {
			t.Errorf("%s = %s, want %s", tc.timestamp, got, tc.want)
		}
	}
}

func TestSplit(t *testing.T) {
	p, err := Split(100, 3)
	if err != nil || len(p) != 3 || p[0] != 33 || p[1] != 33 || p[2] != 34 {
		t.Fatalf("%v %v", p, err)
	}
	if _, err := Split(2, 3); err == nil {
		t.Fatal("zero-value installment accepted")
	}
}
