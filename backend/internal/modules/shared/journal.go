package shared

import (
	"errors"
	"time"
)

// JournalRange returns an inclusive start and an exclusive next-day boundary.
func JournalRange(from, to string) (time.Time, time.Time, error) {
	if from == "" && to == "" {
		return time.Time{}, time.Time{}, nil
	}
	start, startErr := time.ParseInLocation("2006-01-02", from, time.Local)
	end, endErr := time.ParseInLocation("2006-01-02", to, time.Local)
	if startErr != nil || endErr != nil || end.Before(start) || end.After(start.AddDate(0, 0, 30)) {
		return time.Time{}, time.Time{}, errors.New("provide a valid from/to date range of at most 31 days")
	}
	return start, end.AddDate(0, 0, 1), nil
}
