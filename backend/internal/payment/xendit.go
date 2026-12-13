package payment

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// xenditProvider implements Xendit's Invoice API (sandbox and production use the
// same contract; only the secret key differs).
type xenditProvider struct {
	secretKey string
	baseURL   string
	client    *http.Client
	logger    *slog.Logger
}

func NewXenditProvider(secretKey, baseURL string, logger *slog.Logger) Provider {
	return &xenditProvider{
		secretKey: secretKey,
		baseURL:   strings.TrimRight(baseURL, "/"),
		client:    &http.Client{Timeout: 15 * time.Second},
		logger:    logger,
	}
}

func (x *xenditProvider) Name() string { return "xendit" }

type xenditInvoiceRequest struct {
	ExternalID      string         `json:"external_id"`
	Amount          int64          `json:"amount"`
	Description     string         `json:"description"`
	InvoiceDuration int            `json:"invoice_duration"`
	Currency        string         `json:"currency"`
	Customer        xenditCustomer `json:"customer"`
	SuccessRedirect string         `json:"success_redirect_url,omitempty"`
	FailureRedirect string         `json:"failure_redirect_url,omitempty"`
	Items           []xenditItem   `json:"items"`
}

type xenditCustomer struct {
	GivenNames string `json:"given_names"`
	Email      string `json:"email"`
}

type xenditItem struct {
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
	Price    int64  `json:"price"`
}

type xenditInvoiceResponse struct {
	ID         string `json:"id"`
	InvoiceURL string `json:"invoice_url"`
	Status     string `json:"status"`
	ExpiryDate string `json:"expiry_date"`
	ExternalID string `json:"external_id"`
}

func (x *xenditProvider) CreateInvoice(ctx context.Context, req InvoiceRequest) (Invoice, error) {
	duration := int(time.Until(req.ExpiresAt).Seconds())
	if duration < 60 {
		duration = 60
	}
	if duration > 24*60*60 {
		duration = 24 * 60 * 60
	}

	payload := xenditInvoiceRequest{
		ExternalID:      req.BookingCode,
		Amount:          req.Amount,
		Description:     req.Description,
		InvoiceDuration: duration,
		Currency:        "IDR",
		Customer:        xenditCustomer{GivenNames: req.CustomerName, Email: req.CustomerEmail},
		SuccessRedirect: req.SuccessRedirect,
		FailureRedirect: req.FailureRedirect,
		Items: []xenditItem{{
			Name:     req.Description,
			Quantity: 1,
			Price:    req.Amount,
		}},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return Invoice{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, x.baseURL+"/v2/invoices", bytes.NewReader(body))
	if err != nil {
		return Invoice{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Basic "+basicAuth(x.secretKey))
	httpReq.Header.Set("x-idempotency-key", "invoice-"+req.BookingID.String())

	res, err := x.client.Do(httpReq)
	if err != nil {
		return Invoice{}, fmt.Errorf("xendit create invoice: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return Invoice{}, fmt.Errorf("xendit create invoice: status %d: %s", res.StatusCode, strings.TrimSpace(string(raw)))
	}

	var parsed xenditInvoiceResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Invoice{}, fmt.Errorf("xendit create invoice: invalid response: %w", err)
	}

	invoice := Invoice{
		ID:        parsed.ID,
		URL:       parsed.InvoiceURL,
		Status:    parsed.Status,
		ExpiresAt: req.ExpiresAt,
		Raw:       raw,
	}
	if parsed.ExpiryDate != "" {
		if t, err := time.Parse(time.RFC3339, parsed.ExpiryDate); err == nil {
			invoice.ExpiresAt = t
		}
	}
	x.logger.Info("xendit invoice created", "invoice_id", invoice.ID, "booking_id", req.BookingID)
	return invoice, nil
}

type xenditRefundRequest struct {
	InvoiceID string `json:"invoice_id"`
	Amount    int64  `json:"amount"`
	Reason    string `json:"reason"`
}

func (x *xenditProvider) Refund(ctx context.Context, req RefundRequest) error {
	body, err := json.Marshal(xenditRefundRequest{
		InvoiceID: req.InvoiceID,
		Amount:    req.Amount,
		Reason:    req.Reason,
	})
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, x.baseURL+"/refunds", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Basic "+basicAuth(x.secretKey))
	if req.IdempotencyKey != "" {
		httpReq.Header.Set("x-idempotency-key", req.IdempotencyKey)
	}

	res, err := x.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("xendit refund: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("xendit refund: status %d: %s", res.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

func basicAuth(secretKey string) string {
	return base64.StdEncoding.EncodeToString([]byte(secretKey + ":"))
}
