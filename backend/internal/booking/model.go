package booking

import (
	"time"

	"github.com/google/uuid"

	"github.com/prasojo/jalur/backend/internal/schedule"
)

// Booking is the aggregate returned by every booking endpoint. It is assembled
// from a single SQL round-trip so the API never returns a half-consistent view
// (e.g. a paid booking without its ticket).
type Booking struct {
	ID         uuid.UUID `json:"id"`
	Code       string    `json:"code"`
	Status     string    `json:"status"`
	TotalPrice int64     `json:"total_price"`
	ExpiresAt  time.Time `json:"expires_at"`
	CreatedAt  time.Time `json:"created_at"`
	Schedule   Schedule  `json:"schedule"`
	Seat       Seat      `json:"seat"`
	Passenger  Passenger `json:"passenger"`
	Payment    *Payment  `json:"payment,omitempty"`
	Ticket     *Ticket   `json:"ticket,omitempty"`
}

type Schedule struct {
	ID              uuid.UUID           `json:"id"`
	DepartureAt     time.Time           `json:"departure_at"`
	ArrivalAt       time.Time           `json:"arrival_at"`
	DurationMinutes int                 `json:"duration_minutes"`
	Price           int64               `json:"price"`
	Train           schedule.TrainRef   `json:"train"`
	Origin          schedule.StationRef `json:"origin"`
	Destination     schedule.StationRef `json:"destination"`
}

type Seat struct {
	ID     uuid.UUID `json:"id"`
	Number string    `json:"number"`
	Row    int       `json:"row"`
	Col    int       `json:"col"`
	Coach  string    `json:"coach"`
	Class  string    `json:"class"`
}

type Passenger struct {
	Name     string `json:"name"`
	IDNumber string `json:"id_number"`
}

type Payment struct {
	ID          uuid.UUID  `json:"id"`
	Provider    string     `json:"provider"`
	Status      string     `json:"status"`
	ProviderRef string     `json:"provider_ref"`
	InvoiceURL  string     `json:"invoice_url"`
	Amount      int64      `json:"amount"`
	PaidAt      *time.Time `json:"paid_at,omitempty"`
}

type Ticket struct {
	Code     string    `json:"code"`
	IssuedAt time.Time `json:"issued_at"`
	QRURL    string    `json:"qr_url"`
}

type CreateRequest struct {
	ScheduleID uuid.UUID        `json:"schedule_id" binding:"required"`
	SeatID     uuid.UUID        `json:"seat_id" binding:"required"`
	Passenger  PassengerRequest `json:"passenger" binding:"required"`
}

type PassengerRequest struct {
	Name     string `json:"name"`
	IDNumber string `json:"id_number"`
}
