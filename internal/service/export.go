package service

import (
	"context"
	"strings"
	"time"

	"trip_schedule/internal/domain"
)

// Export builds the fixed-width file of a garage's daily schedule.
type Export struct {
	store ScheduleStore
	now   func() time.Time
}

// NewExport returns an export service. now supplies the generation time written in the header.
func NewExport(store ScheduleStore, now func() time.Time) *Export {
	return &Export{store: store, now: now}
}

// File returns header, one detail per trip of the day and footer, each line
// 80 chars and ended by "\n". The trips and their order are the daily schedule's.
func (e *Export) File(ctx context.Context, garageCode, date string) (string, error) {
	day, err := loadDay(ctx, e.store, garageCode, date)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString(domain.ExportHeaderLine(garageCode, date, e.now()))
	b.WriteByte('\n')
	cancelled, pending := 0, 0
	for i, t := range day {
		d := domain.ExportDetail{
			Sequence:      i + 1,
			ExternalID:    t.row.ExternalID,
			LineCode:      t.row.LineCode,
			Origin:        t.row.Origin,
			Destination:   t.row.Destination,
			Departure:     t.row.Departure,
			Arrival:       t.row.Arrival,
			OriginTZ:      t.originLoc,
			DestinationTZ: t.destLoc,
			Status:        t.row.Status,
		}
		if t.row.DriverRegistration != nil && t.row.VehiclePrefix != nil {
			d.DriverRegistration = *t.row.DriverRegistration
			d.VehiclePrefix = *t.row.VehiclePrefix
		}
		line := domain.ExportDetailLine(d)
		switch line[69] {
		case 'C':
			cancelled++
		case 'P':
			pending++
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteString(domain.ExportFooterLine(len(day), cancelled, pending))
	b.WriteByte('\n')
	return b.String(), nil
}
