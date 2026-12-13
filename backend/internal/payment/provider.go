package payment

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"github.com/google/uuid"
)

// InvoiceRequest is the provider-agnostic input for creating a payment invoice.
type InvoiceRequest struct {
	BookingID       uuid.UUID
	BookingCode     string
	Amount          int64
	Description     string
	CustomerName    string
	CustomerEmail   string
	ExpiresAt       time.Time
	SuccessRedirect string
	FailureRedirect string
}

type Invoice struct {
	ID        string
	URL       string
	Status    string
	ExpiresAt time.Time
	Raw       []byte
}

type RefundRequest struct {
	InvoiceID      string
	Amount         int64
	Reason         string
	IdempotencyKey string
}

// Provider abstracts the payment gateway so the whole app can run offline with
// the mock implementation while production uses Xendit.
type Provider interface {
	Name() string
	CreateInvoice(ctx context.Context, req InvoiceRequest) (Invoice, error)
	Refund(ctx context.Context, req RefundRequest) error
}

// mockProvider issues local invoices that the demo UI can settle instantly.
type mockProvider struct {
	webURL string
}

func NewMockProvider(webURL string) Provider {
	return &mockProvider{webURL: strings.TrimRight(webURL, "/")}
}

func (m *mockProvider) Name() string { return "mock" }

func (m *mockProvider) CreateInvoice(ctx context.Context, req InvoiceRequest) (Invoice, error) {
	id := "mockinv-" + randomHex(8)
	url := m.webURL + "/payment/" + req.BookingID.String() + "?mock=1"
	return Invoice{
		ID:        id,
		URL:       url,
		Status:    "PENDING",
		ExpiresAt: req.ExpiresAt,
		Raw:       []byte(`{"provider":"mock","status":"PENDING"}`),
	}, nil
}

func (m *mockProvider) Refund(ctx context.Context, req RefundRequest) error { return nil }

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return strings.ReplaceAll(uuid.NewString(), "-", "")[:n]
	}
	return hex.EncodeToString(buf)
}
