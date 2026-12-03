package domain

import "time"

const (
	localLayout = "2006-01-02T15:04:05"
	dateLayout  = "2006-01-02"
)

// ParseLocal parses a naive wall-clock time (YYYY-MM-DDTHH:MM:SS) in loc and
// returns the matching UTC instant. Values carrying Z or an offset are rejected.
func ParseLocal(s string, loc *time.Location) (time.Time, error) {
	t, err := time.ParseInLocation(localLayout, s, loc)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

// LocalDate returns the calendar date (YYYY-MM-DD) of instant in loc.
func LocalDate(instant time.Time, loc *time.Location) string {
	return instant.In(loc).Format(dateLayout)
}
