package credit

import (
	"errors"
	"time"
	_ "time/tzdata"
)

// CivilDate interprets a timestamp in the application's business timezone.
func CivilDate(t time.Time) time.Time {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		loc = time.FixedZone("America/Sao_Paulo", -3*60*60)
	}
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func monthDay(year int, month time.Month, day int) time.Time {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	if day > last {
		day = last
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
}

// OccurrenceAt uses the original start day as an anchor for monthly schedules.
func OccurrenceAt(start time.Time, frequency string, index int) time.Time {
	if frequency == "WEEKLY" {
		return start.AddDate(0, 0, 7*index)
	}
	months := index
	switch frequency {
	case "QUARTERLY":
		months *= 3
	case "SEMIANNUAL":
		months *= 6
	case "YEARLY":
		months *= 12
	}
	target := time.Date(start.Year(), start.Month()+time.Month(months), 1, start.Hour(), start.Minute(), start.Second(), start.Nanosecond(), start.Location())
	last := target.AddDate(0, 1, -1).Day()
	day := start.Day()
	if day > last {
		day = last
	}
	return time.Date(target.Year(), target.Month(), day, start.Hour(), start.Minute(), start.Second(), start.Nanosecond(), start.Location())
}

// Cycle allocates a civil purchase date to a billing cycle. Purchases on the
// closing date belong to that cycle. A due day at or before the closing day
// belongs to the following month, even if clamping makes the dates coincide.
func Cycle(purchase time.Time, closingDay, dueDay, offset int) (time.Time, time.Time, error) {
	if closingDay < 1 || closingDay > 31 || dueDay < 1 || dueDay > 31 || offset < 0 {
		return time.Time{}, time.Time{}, errors.New("invalid billing cycle")
	}
	date := time.Date(purchase.Year(), purchase.Month(), purchase.Day(), 0, 0, 0, 0, time.UTC)
	month := time.Date(date.Year(), date.Month(), 1, 0, 0, 0, 0, time.UTC)
	if date.After(monthDay(month.Year(), month.Month(), closingDay)) {
		month = month.AddDate(0, 1, 0)
	}
	month = month.AddDate(0, offset, 0)
	closing := monthDay(month.Year(), month.Month(), closingDay)
	dueMonth := month
	if dueDay <= closingDay {
		dueMonth = dueMonth.AddDate(0, 1, 0)
	}
	due := monthDay(dueMonth.Year(), dueMonth.Month(), dueDay)
	return closing, due, nil
}

// Split divides cents exactly, placing all remainder in the last installment.
func Split(amount int64, count int) ([]int64, error) {
	if amount < 1 || count < 1 || count > 10000 || int64(count) > amount {
		return nil, errors.New("invalid amount or installment count")
	}
	base := amount / int64(count)
	parts := make([]int64, count)
	for i := range parts {
		parts[i] = base
	}
	parts[count-1] += amount % int64(count)
	return parts, nil
}
