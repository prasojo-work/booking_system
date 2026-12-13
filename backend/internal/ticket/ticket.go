package ticket

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	qrcode "github.com/skip2/go-qrcode"

	"github.com/prasojo/jalur/backend/internal/shared/apperr"
	"github.com/prasojo/jalur/backend/internal/shared/httpx"
	"github.com/prasojo/jalur/backend/internal/shared/randcode"
)

type Passenger struct {
	Name     string `json:"name"`
	IDNumber string `json:"id_number"`
}

type Seat struct {
	Number string `json:"number"`
	Coach  string `json:"coach"`
	Class  string `json:"class"`
}

type Train struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Class string `json:"class"`
}

type Station struct {
	Code string `json:"code"`
	Name string `json:"name"`
	City string `json:"city"`
}

// Detail is the e-ticket payload rendered on /tickets/[code].
type Detail struct {
	Code          string     `json:"code"`
	IssuedAt      time.Time  `json:"issued_at"`
	QRURL         string     `json:"qr_url"`
	Valid         bool       `json:"valid"`
	InvalidatedAt *time.Time `json:"invalidated_at,omitempty"`

	BookingCode   string    `json:"booking_code"`
	BookingStatus string    `json:"booking_status"`
	TotalPrice    int64     `json:"total_price"`
	DepartureAt   time.Time `json:"departure_at"`
	ArrivalAt     time.Time `json:"arrival_at"`

	Passenger   Passenger `json:"passenger"`
	Seat        Seat      `json:"seat"`
	Train       Train     `json:"train"`
	Origin      Station   `json:"origin"`
	Destination Station   `json:"destination"`

	// QRPayload is exposed for clients that want to render the QR themselves.
	QRPayload string `json:"qr_payload"`
}

// Issued is what the payment service needs after a booking is marked paid.
type Issued struct {
	Code      string
	QRPayload string
	IssuedAt  time.Time
}

type Service struct {
	pool         *pgxpool.Pool
	publicAPIURL string
	publicWebURL string
	logger       *slog.Logger
}

func NewService(pool *pgxpool.Pool, publicAPIURL, publicWebURL string, logger *slog.Logger) *Service {
	return &Service{
		pool:         pool,
		publicAPIURL: strings.TrimRight(publicAPIURL, "/"),
		publicWebURL: strings.TrimRight(publicWebURL, "/"),
		logger:       logger,
	}
}

// IssueTx creates the ticket inside the payment transaction. ON CONFLICT keeps
// the operation idempotent: replaying a webhook never issues a second ticket.
func (s *Service) IssueTx(ctx context.Context, tx pgx.Tx, bookingID uuid.UUID) (Issued, error) {
	code := randcode.New("TKT", 12)
	payload := s.publicWebURL + "/tickets/" + code

	var issued Issued
	err := tx.QueryRow(ctx, `
		INSERT INTO tickets (booking_id, code, qr_payload)
		VALUES ($1, $2, $3)
		ON CONFLICT (booking_id) DO UPDATE
		   SET booking_id = EXCLUDED.booking_id
		RETURNING code, qr_payload, issued_at`,
		bookingID, code, payload,
	).Scan(&issued.Code, &issued.QRPayload, &issued.IssuedAt)
	if err != nil {
		return Issued{}, err
	}
	s.logger.Info("ticket issued", "booking_id", bookingID, "ticket_code", issued.Code)
	return issued, nil
}

func (s *Service) ByCode(ctx context.Context, code string) (Detail, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return Detail{}, apperr.BadRequest("INVALID_TICKET_CODE", "Kode tiket tidak valid.")
	}

	var d Detail
	var invalidatedAt time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT tk.code, tk.issued_at, COALESCE(tk.invalidated_at, to_timestamp(0)) AS invalidated_at, tk.qr_payload,
		       b.code, b.status, b.total_price,
		       p.name, p.id_number,
		       st.number, c.code, c.class,
		       t.code, t.name, t.class,
		       o.code, o.name, o.city,
		       d.code, d.name, d.city,
		       s.departure_at, s.arrival_at
		FROM tickets tk
		JOIN bookings b   ON b.id = tk.booking_id
		JOIN passengers p ON p.booking_id = b.id
		JOIN seats st     ON st.id = p.seat_id
		JOIN coaches c    ON c.id = st.coach_id
		JOIN schedules s  ON s.id = b.schedule_id
		JOIN trains t     ON t.id = s.train_id
		JOIN stations o   ON o.id = s.origin_id
		JOIN stations d   ON d.id = s.destination_id
		WHERE tk.code = $1`, code,
	).Scan(
		&d.Code, &d.IssuedAt, &invalidatedAt, &d.QRPayload,
		&d.BookingCode, &d.BookingStatus, &d.TotalPrice,
		&d.Passenger.Name, &d.Passenger.IDNumber,
		&d.Seat.Number, &d.Seat.Coach, &d.Seat.Class,
		&d.Train.Code, &d.Train.Name, &d.Train.Class,
		&d.Origin.Code, &d.Origin.Name, &d.Origin.City,
		&d.Destination.Code, &d.Destination.Name, &d.Destination.City,
		&d.DepartureAt, &d.ArrivalAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Detail{}, apperr.NotFound("TICKET_NOT_FOUND", "Tiket tidak ditemukan.")
	}
	if err != nil {
		return Detail{}, apperr.Internal(err)
	}

	if invalidatedAt.Unix() > 0 {
		t := invalidatedAt
		d.InvalidatedAt = &t
	}
	// The ticket endpoint is public by design (the code is the bearer token,
	// like a real e-ticket link). Never expose a full KTP/passport number here;
	// the owner can still read their own full data from the booking endpoint.
	d.Passenger.IDNumber = maskIDNumber(d.Passenger.IDNumber)
	d.QRURL = s.publicAPIURL + "/api/v1/tickets/" + d.Code + "/qr.png"
	d.Valid = d.InvalidatedAt == nil && d.BookingStatus == "paid" && time.Now().Before(d.DepartureAt)
	return d, nil
}

// maskIDNumber keeps the shape familiar (first/last few characters) without
// exposing the full identity number. It is deliberately stable if the frontend
// applies its own mask on top.
func maskIDNumber(value string) string {
	runes := []rune(strings.TrimSpace(value))
	switch {
	case len(runes) == 0:
		return ""
	case len(runes) <= 4:
		return strings.Repeat("•", len(runes))
	case len(runes) <= 8:
		return string(runes[:2]) + strings.Repeat("•", len(runes)-4) + string(runes[len(runes)-2:])
	default:
		return string(runes[:4]) + "••••" + string(runes[len(runes)-4:])
	}
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Get handles GET /tickets/:code. The code is an unguessable bearer token, which
// mirrors how real e-ticket links work.
func (h *Handler) Get(c *gin.Context) {
	detail, err := h.svc.ByCode(c.Request.Context(), c.Param("code"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, detail)
}

// QR handles GET /tickets/:code/qr.png.
func (h *Handler) QR(c *gin.Context) {
	detail, err := h.svc.ByCode(c.Request.Context(), c.Param("code"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	png, err := qrcode.Encode(detail.QRPayload, qrcode.Medium, 640)
	if err != nil {
		httpx.Fail(c, apperr.Internal(err))
		return
	}
	c.Header("Content-Type", "image/png")
	c.Header("Cache-Control", "public, max-age=3600")
	c.Data(200, "image/png", png)
}
