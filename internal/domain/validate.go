package domain

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Trip statuses accepted from the legacy system.
const (
	StatusScheduled = "scheduled"
	StatusCancelled = "cancelled"
)

// Field limits from the fixed-width export columns.
const (
	maxExternalIDLen = 12
	maxLineCodeLen   = 6
	maxGarageCodeLen = 6
	terminalCodeLen  = 3
)

// SyncTrip is one raw item of a sync batch. Every field is a string so that a
// missing field and a blank field are the same error.
type SyncTrip struct {
	ExternalID  string `json:"external_id"`
	GarageCode  string `json:"garage_code"`
	LineCode    string `json:"line_code"`
	Origin      string `json:"origin"`
	Destination string `json:"destination"`
	Departure   string `json:"departure"`
	Arrival     string `json:"arrival"`
	Status      string `json:"status"`
	UpdatedAt   string `json:"updated_at"`
}

// RefData is the reference data a trip is validated against.
type RefData struct {
	Garages   map[string]bool           // garage code -> exists
	Terminals map[string]*time.Location // terminal code -> IANA zone
}

// FieldError names the field that failed and why.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidTrip is a validated sync item with times converted to UTC instants.
type ValidTrip struct {
	ExternalID  string
	GarageCode  string
	LineCode    string
	Origin      string
	Destination string
	Departure   time.Time
	Arrival     time.Time
	Status      string
	UpdatedAt   time.Time
}

// ValidateTrip checks every rule on item and returns all field errors, not only
// the first. The ValidTrip is meaningful only when the error list is empty.
func ValidateTrip(item SyncTrip, ref RefData) (ValidTrip, []FieldError) {
	var errs []FieldError
	fail := func(field, msg string) { errs = append(errs, FieldError{field, msg}) }

	v := ValidTrip{
		ExternalID:  strings.TrimSpace(item.ExternalID),
		GarageCode:  strings.TrimSpace(item.GarageCode),
		LineCode:    strings.TrimSpace(item.LineCode),
		Origin:      strings.TrimSpace(item.Origin),
		Destination: strings.TrimSpace(item.Destination),
		Status:      strings.TrimSpace(item.Status),
	}

	checkLen := func(field, value string, max int) bool {
		switch {
		case value == "":
			fail(field, "is required")
			return false
		case utf8.RuneCountInString(value) > max:
			fail(field, "must have at most "+strconv.Itoa(max)+" characters")
			return false
		}
		return true
	}

	checkLen("external_id", v.ExternalID, maxExternalIDLen)

	if checkLen("garage_code", v.GarageCode, maxGarageCodeLen) && !ref.Garages[v.GarageCode] {
		fail("garage_code", "unknown garage")
	}

	checkLen("line_code", v.LineCode, maxLineCodeLen)

	originLoc := checkTerminal("origin", v.Origin, ref, fail)
	destLoc := checkTerminal("destination", v.Destination, ref, fail)
	if v.Origin != "" && v.Origin == v.Destination {
		fail("destination", "must differ from origin")
	}

	dep, depOK := parseLocalField("departure", item.Departure, originLoc, fail)
	arr, arrOK := parseLocalField("arrival", item.Arrival, destLoc, fail)
	v.Departure, v.Arrival = dep, arr
	if depOK && arrOK && originLoc != nil && destLoc != nil && !arr.After(dep) {
		fail("arrival", "must be after departure")
	}

	switch v.Status {
	case "":
		fail("status", "is required")
	case StatusScheduled, StatusCancelled:
	default:
		fail("status", "must be scheduled or cancelled")
	}

	if strings.TrimSpace(item.UpdatedAt) == "" {
		fail("updated_at", "is required")
	} else if t, err := time.Parse(time.RFC3339, strings.TrimSpace(item.UpdatedAt)); err != nil {
		fail("updated_at", "must be an RFC 3339 timestamp")
	} else {
		v.UpdatedAt = t.UTC()
	}

	return v, errs
}

// checkTerminal validates a terminal code and returns its zone, or nil when the
// code is blank, malformed or unknown.
func checkTerminal(field, code string, ref RefData, fail func(field, msg string)) *time.Location {
	switch {
	case code == "":
		fail(field, "is required")
		return nil
	case !isThreeLetters(code):
		fail(field, "must be exactly 3 letters")
		return nil
	}
	loc, ok := ref.Terminals[code]
	if !ok {
		fail(field, "unknown terminal")
		return nil
	}
	return loc
}

// parseLocalField parses a naive local time. When the terminal zone is unknown
// it still checks the format, in UTC, and reports ok=true on a well-formed value.
func parseLocalField(field, value string, loc *time.Location, fail func(field, msg string)) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		fail(field, "is required")
		return time.Time{}, false
	}
	if loc == nil {
		loc = time.UTC
	}
	t, err := ParseLocal(value, loc)
	if err != nil {
		fail(field, "must be local time YYYY-MM-DDTHH:MM:SS without offset")
		return time.Time{}, false
	}
	return t, true
}

func isThreeLetters(s string) bool {
	if len(s) != terminalCodeLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z') && !(c >= 'a' && c <= 'z') {
			return false
		}
	}
	return true
}
