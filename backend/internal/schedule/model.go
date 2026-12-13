package schedule

import (
	"time"

	"github.com/google/uuid"
)

type StationRef struct {
	Code string `json:"code"`
	Name string `json:"name"`
	City string `json:"city"`
}

type TrainRef struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Class string `json:"class"`
}

// Schedule is the search result shape consumed by the web app. Availability is
// calculated at query time so a stale cache or a slow client can never show a
// sold-out train as bookable.
type Schedule struct {
	ID              uuid.UUID  `json:"id"`
	DepartureAt     time.Time  `json:"departure_at"`
	ArrivalAt       time.Time  `json:"arrival_at"`
	DurationMinutes int        `json:"duration_minutes"`
	Price           int64      `json:"price"`
	Train           TrainRef   `json:"train"`
	Origin          StationRef `json:"origin"`
	Destination     StationRef `json:"destination"`
	AvailableSeats  int        `json:"available_seats"`
	TotalSeats      int        `json:"total_seats"`
}

type SeatStatus string

const (
	SeatAvailable SeatStatus = "available"
	SeatHeld      SeatStatus = "held"
	SeatBooked    SeatStatus = "booked"
)

type Seat struct {
	ID            uuid.UUID  `json:"id"`
	Number        string     `json:"number"`
	Row           int        `json:"row"`
	Col           int        `json:"col"`
	Position      string     `json:"position"`
	Status        SeatStatus `json:"status"`
	HoldExpiresAt *time.Time `json:"hold_expires_at,omitempty"`
}

type Coach struct {
	ID         uuid.UUID `json:"id"`
	Code       string    `json:"code"`
	Class      string    `json:"class"`
	Rows       int       `json:"rows"`
	Cols       int       `json:"cols"`
	AisleAfter int       `json:"aisle_after"`
	Seats      []Seat    `json:"seats"`
}

type SeatSummary struct {
	Available int `json:"available"`
	Held      int `json:"held"`
	Booked    int `json:"booked"`
	Total     int `json:"total"`
}

type SeatMap struct {
	Schedule Schedule    `json:"schedule"`
	Coaches  []Coach     `json:"coaches"`
	Summary  SeatSummary `json:"summary"`
}

type SearchParams struct {
	Origin      string
	Destination string
	Date        string
	Class       string
	Sort        string
}
