package service

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"trip_schedule/internal/apperr"
	"trip_schedule/internal/domain"
	"trip_schedule/internal/repository"
)

const (
	dateLayout  = "2006-01-02"
	localLayout = "2006-01-02T15:04:05"
)

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// ScheduleStore reads the trips behind the daily schedule.
type ScheduleStore interface {
	GarageExists(ctx context.Context, code string) (bool, error)
	Window(ctx context.Context, garageCode string, from, to time.Time) ([]repository.ScheduleRow, error)
}

// ScheduleTrip is one trip of the daily schedule. Times are wall-clock in the
// origin (departure) and destination (arrival) terminal zones.
type ScheduleTrip struct {
	ID                  string      `json:"id"`
	ExternalID          string      `json:"external_id"`
	LineCode            string      `json:"line_code"`
	Origin              string      `json:"origin"`
	Destination         string      `json:"destination"`
	Departure           string      `json:"departure"`
	Arrival             string      `json:"arrival"`
	OriginTimezone      string      `json:"origin_timezone"`
	DestinationTimezone string      `json:"destination_timezone"`
	Status              string      `json:"status"`
	Allocation          *Allocation `json:"allocation"`
}

// Allocation is the driver and vehicle assigned to a trip.
type Allocation struct {
	Driver  AllocatedDriver  `json:"driver"`
	Vehicle AllocatedVehicle `json:"vehicle"`
}

// AllocatedDriver identifies the allocated driver.
type AllocatedDriver struct {
	Registration string `json:"registration"`
	Name         string `json:"name"`
}

// AllocatedVehicle identifies the allocated vehicle.
type AllocatedVehicle struct {
	Prefix string `json:"prefix"`
}

// ScheduleResult is a garage's trips for one origin-local date.
type ScheduleResult struct {
	Garage string         `json:"garage"`
	Date   string         `json:"date"`
	Trips  []ScheduleTrip `json:"trips"`
}

// Schedule lists a garage's trips for a day.
type Schedule struct{ store ScheduleStore }

// NewSchedule returns a schedule service backed by store.
func NewSchedule(store ScheduleStore) *Schedule { return &Schedule{store: store} }

// dayTrip is a schedule row with its terminal zones loaded.
type dayTrip struct {
	row       repository.ScheduleRow
	originLoc *time.Location
	destLoc   *time.Location
}

// loadDay returns the garage's trips whose departure, in the trip's origin
// terminal zone, falls on date (YYYY-MM-DD), ordered by departure then
// external_id. The daily schedule and the export share it.
func loadDay(ctx context.Context, store ScheduleStore, garageCode, date string) ([]dayTrip, error) {
	day, err := parseDate(date)
	if err != nil {
		return nil, err
	}
	exists, err := store.GarageExists(ctx, garageCode)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperr.New(apperr.ErrNotFound, "garage_not_found", "garage not found")
	}

	// Coarse UTC window: every real zone is within a day of UTC. The exact
	// origin-local day filter below decides membership (AD-003).
	rows, err := store.Window(ctx, garageCode, day.AddDate(0, 0, -1), day.AddDate(0, 0, 2))
	if err != nil {
		return nil, err
	}

	trips := []dayTrip{}
	for _, row := range rows {
		originLoc, err := time.LoadLocation(row.OriginTZ)
		if err != nil {
			return nil, fmt.Errorf("load zone %q: %w", row.OriginTZ, err)
		}
		destLoc, err := time.LoadLocation(row.DestinationTZ)
		if err != nil {
			return nil, fmt.Errorf("load zone %q: %w", row.DestinationTZ, err)
		}
		if domain.LocalDate(row.Departure, originLoc) != date {
			continue
		}
		trips = append(trips, dayTrip{row: row, originLoc: originLoc, destLoc: destLoc})
	}
	return trips, nil
}

// Daily returns the garage's trips for date (YYYY-MM-DD), see loadDay.
func (s *Schedule) Daily(ctx context.Context, garageCode, date string) (ScheduleResult, error) {
	day, err := loadDay(ctx, s.store, garageCode, date)
	if err != nil {
		return ScheduleResult{}, err
	}
	trips := make([]ScheduleTrip, 0, len(day))
	for _, t := range day {
		trips = append(trips, scheduleTrip(t.row, t.originLoc, t.destLoc))
	}
	return ScheduleResult{Garage: garageCode, Date: date, Trips: trips}, nil
}

func scheduleTrip(row repository.ScheduleRow, originLoc, destLoc *time.Location) ScheduleTrip {
	trip := ScheduleTrip{
		ID:                  row.ID,
		ExternalID:          row.ExternalID,
		LineCode:            row.LineCode,
		Origin:              row.Origin,
		Destination:         row.Destination,
		Departure:           row.Departure.In(originLoc).Format(localLayout),
		Arrival:             row.Arrival.In(destLoc).Format(localLayout),
		OriginTimezone:      row.OriginTZ,
		DestinationTimezone: row.DestinationTZ,
		Status:              row.Status,
	}
	if row.DriverRegistration != nil && row.DriverName != nil && row.VehiclePrefix != nil {
		trip.Allocation = &Allocation{
			Driver:  AllocatedDriver{Registration: *row.DriverRegistration, Name: *row.DriverName},
			Vehicle: AllocatedVehicle{Prefix: *row.VehiclePrefix},
		}
	}
	return trip
}

// parseDate accepts only a real calendar date written YYYY-MM-DD and returns it as UTC midnight.
func parseDate(date string) (time.Time, error) {
	if datePattern.MatchString(date) {
		if day, err := time.Parse(dateLayout, date); err == nil {
			return day, nil
		}
	}
	return time.Time{}, apperr.New(apperr.ErrBadRequest, "invalid_date", "date must be a real calendar date in YYYY-MM-DD")
}
