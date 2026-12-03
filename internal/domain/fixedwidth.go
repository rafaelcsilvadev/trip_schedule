package domain

import (
	"fmt"
	"strings"
	"time"
)

const (
	recordWidth  = 80
	localStamp   = "200601021504"
	generatedFmt = "20060102150405"
)

// ExportDetail is one trip as written in a detail record. Departure and
// Arrival are instants; the builder renders them in OriginTZ and DestinationTZ.
// An empty DriverRegistration or VehiclePrefix means the trip is not allocated.
type ExportDetail struct {
	Sequence           int
	ExternalID         string
	LineCode           string
	Origin             string
	Destination        string
	Departure          time.Time
	Arrival            time.Time
	OriginTZ           *time.Location
	DestinationTZ      *time.Location
	DriverRegistration string
	VehiclePrefix      string
	Status             string
}

// ExportHeaderLine builds the 80-char header: type 1, garage, schedule date
// (YYYY-MM-DD in, YYYYMMDD out) and generation time in UTC.
func ExportHeaderLine(garage, date string, generatedAt time.Time) string {
	return pad("1" +
		alpha(garage, 6) +
		strings.ReplaceAll(date, "-", "") +
		generatedAt.UTC().Format(generatedFmt))
}

// ExportDetailLine builds the 80-char detail record of one trip.
func ExportDetailLine(d ExportDetail) string {
	return pad("2" +
		num(d.Sequence, 6) +
		alpha(d.ExternalID, 12) +
		alpha(d.LineCode, 6) +
		alpha(d.Origin, 3) +
		alpha(d.Destination, 3) +
		d.Departure.In(d.OriginTZ).Format(localStamp) +
		d.Arrival.In(d.DestinationTZ).Format(localStamp) +
		registration(d.DriverRegistration) +
		alpha(d.VehiclePrefix, 6) +
		exportStatus(d))
}

// ExportFooterLine builds the 80-char footer with the record counts.
func ExportFooterLine(details, cancelled, pending int) string {
	return pad("9" + num(details, 6) + num(cancelled, 6) + num(pending, 6))
}

func exportStatus(d ExportDetail) string {
	switch {
	case d.Status == StatusCancelled:
		return "C"
	case d.DriverRegistration != "" && d.VehiclePrefix != "":
		return "A"
	default:
		return "P"
	}
}

func registration(r string) string {
	if r == "" {
		return strings.Repeat("0", 8)
	}
	return strings.Repeat("0", max(0, 8-len(r))) + r
}

// num left-pads the decimal form of v with zeros to width w.
func num(v, w int) string { return fmt.Sprintf("%0*d", w, v) }

// alpha right-pads s with spaces to width w.
func alpha(s string, w int) string { return fmt.Sprintf("%-*s", w, s) }

// pad right-pads a record body with spaces to the 80-char record width.
func pad(s string) string { return alpha(s, recordWidth) }
