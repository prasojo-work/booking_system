// Command loadtest proves the seat hold is race-free over plain HTTP.
//
// It logs in, discovers a bookable seat, then fires N concurrent booking
// requests for that exact seat and asserts that exactly one request wins while
// the rest receive 409. This is the evidence referenced in README.md.
//
//	go run ./cmd/loadtest -concurrency 100
//
// Note: the API rate-limits writes per IP. When running the proof locally,
// start the API with a raised limit (see `make loadtest`).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"
)

var httpClient = &http.Client{
	Timeout: 0,
	Transport: &http.Transport{
		MaxIdleConns:        300,
		MaxIdleConnsPerHost: 300,
		MaxConnsPerHost:     300,
		IdleConnTimeout:     30 * time.Second,
	},
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type envelope struct {
	Data  json.RawMessage `json:"data"`
	Error *apiError       `json:"error"`
}

type stationDTO struct {
	Code string `json:"code"`
	Name string `json:"name"`
	City string `json:"city"`
}

type scheduleDTO struct {
	ID             string    `json:"id"`
	DepartureAt    time.Time `json:"departure_at"`
	Price          int64     `json:"price"`
	AvailableSeats int       `json:"available_seats"`
	Train          struct {
		Code  string `json:"code"`
		Name  string `json:"name"`
		Class string `json:"class"`
	} `json:"train"`
	Origin struct {
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"origin"`
	Destination struct {
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"destination"`
}

type seatMapDTO struct {
	Coaches []struct {
		Code  string `json:"code"`
		Class string `json:"class"`
		Seats []struct {
			ID     string `json:"id"`
			Number string `json:"number"`
			Status string `json:"status"`
		} `json:"seats"`
	} `json:"coaches"`
	Summary struct {
		Available int `json:"available"`
	} `json:"summary"`
}

type bookingDTO struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Seat struct {
		Number string `json:"number"`
		Coach  string `json:"coach"`
	} `json:"seat"`
}

type result struct {
	status  int
	code    string
	latency time.Duration
	booking *bookingDTO
}

func main() {
	baseURL := flag.String("base-url", "http://localhost:8080", "API base URL")
	concurrency := flag.Int("concurrency", 100, "number of simultaneous booking attempts")
	email := flag.String("email", "loadtest@jalur.id", "account used to authenticate")
	password := flag.String("password", "loadtest1234", "password for the account")
	scheduleID := flag.String("schedule", "", "schedule UUID (auto-discovered when empty)")
	seatID := flag.String("seat", "", "seat UUID (auto-discovered when empty)")
	travelDate := flag.String("date", "", "search date YYYY-MM-DD (defaults to the next 7 days)")
	cleanup := flag.Bool("cleanup", true, "cancel the winning booking so the seat returns to inventory")
	flag.Parse()

	if err := run(*baseURL, *concurrency, *email, *password, *scheduleID, *seatID, *travelDate, *cleanup); err != nil {
		fmt.Fprintf(os.Stderr, "\nFAIL: %v\n", err)
		os.Exit(1)
	}
}

func run(baseURL string, concurrency int, email, password, scheduleID, seatID, travelDate string, cleanup bool) error {
	ctx := context.Background()
	fmt.Println("=== Jalur seat-hold concurrency proof ===")

	token, err := login(ctx, baseURL, email, password)
	if err != nil {
		return err
	}
	fmt.Printf("authenticated as %s\n", email)

	target, err := resolveTarget(ctx, baseURL, token, scheduleID, seatID, travelDate)
	if err != nil {
		return err
	}
	fmt.Printf("target      : %s %s → %s\n", target.trainName, target.origin, target.destination)
	fmt.Printf("departure   : %s\n", target.departureAt.In(jakarta()).Format("Mon, 02 Jan 2006 15:04"))
	fmt.Printf("schedule id : %s\n", target.scheduleID)
	fmt.Printf("seat        : %s (%s)\n", target.seatNumber, target.coach)
	fmt.Printf("concurrency : %d\n\n", concurrency)

	start := make(chan struct{})
	results := make(chan result, concurrency)
	var ready sync.WaitGroup
	ready.Add(concurrency)

	for i := 0; i < concurrency; i++ {
		go func(n int) {
			ready.Done()
			<-start

			body := map[string]any{
				"schedule_id": target.scheduleID,
				"seat_id":     target.seatID,
				"passenger": map[string]string{
					"name":      fmt.Sprintf("Load Test %03d", n+1),
					"id_number": fmt.Sprintf("31710%010d", n+1),
				},
			}
			reqCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
			defer cancel()

			began := time.Now()
			status, data, apiErr, err := doJSON(reqCtx, http.MethodPost, baseURL+"/api/v1/bookings", token, body)
			latency := time.Since(began)
			if err != nil {
				results <- result{status: -1, code: "TRANSPORT_ERROR", latency: latency}
				return
			}

			out := result{status: status, latency: latency}
			if apiErr != nil {
				out.code = apiErr.Code
			}
			if status == http.StatusCreated {
				var booking bookingDTO
				if json.Unmarshal(data, &booking) == nil {
					out.booking = &booking
				}
			}
			results <- out
		}(i)
	}

	ready.Wait()
	close(start)

	statusCount := map[int]int{}
	codeCount := map[string]int{}
	latencies := make([]time.Duration, 0, concurrency)
	var winner *bookingDTO
	otherErrors := 0

	for i := 0; i < concurrency; i++ {
		res := <-results
		statusCount[res.status]++
		latencies = append(latencies, res.latency)
		if res.status != http.StatusCreated && res.status != http.StatusConflict {
			otherErrors++
		}
		if res.code != "" {
			codeCount[res.code]++
		}
		if res.status == http.StatusCreated && res.booking != nil {
			winner = res.booking
		}
	}

	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p := func(q float64) time.Duration { return latencies[int(float64(len(latencies)-1)*q)] }

	fmt.Println("results")
	fmt.Printf("  201 Created (winner) : %d\n", statusCount[http.StatusCreated])
	fmt.Printf("  409 Conflict         : %d\n", statusCount[http.StatusConflict])
	fmt.Printf("  other responses      : %d\n", otherErrors)
	for status, count := range statusCount {
		if status == -1 {
			fmt.Printf("    transport errors   : %d\n", count)
		} else if status != http.StatusCreated && status != http.StatusConflict {
			fmt.Printf("    HTTP %d            : %d\n", status, count)
		}
	}
	if len(codeCount) > 0 {
		fmt.Println("  error codes:")
		codes := make([]string, 0, len(codeCount))
		for code := range codeCount {
			codes = append(codes, code)
		}
		sort.Strings(codes)
		for _, code := range codes {
			fmt.Printf("    %-22s %d\n", code, codeCount[code])
		}
	}
	fmt.Printf("\nlatency: p50=%s p95=%s max=%s\n", p(0.50), p(0.95), p(0.99))

	if winner != nil {
		fmt.Printf("winner booking: %s (seat %s, id %s)\n", winner.Code, winner.Seat.Number, winner.ID)
	}

	pass := statusCount[http.StatusCreated] == 1 && otherErrors == 0
	if pass {
		fmt.Printf("\nRESULT: PASS — exactly 1 of %d concurrent requests got the seat.\n", concurrency)
	} else {
		fmt.Printf("\nRESULT: FAIL — expected exactly 1 winner and no other errors.\n")
	}

	if cleanup && winner != nil {
		reqCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		status, _, apiErr, err := doJSON(reqCtx, http.MethodPost, baseURL+"/api/v1/bookings/"+winner.ID+"/cancel", token, nil)
		switch {
		case err != nil:
			fmt.Printf("cleanup: could not cancel winning booking: %v\n", err)
		case status == http.StatusOK:
			fmt.Println("cleanup: winning booking cancelled; seat released")
		default:
			msg := ""
			if apiErr != nil {
				msg = apiErr.Message
			}
			fmt.Printf("cleanup: cancel returned HTTP %d %s\n", status, msg)
		}
	}

	if !pass {
		return fmt.Errorf("concurrency invariant violated")
	}
	return nil
}

type target struct {
	scheduleID  string
	seatID      string
	seatNumber  string
	coach       string
	trainName   string
	origin      string
	destination string
	departureAt time.Time
}

func resolveTarget(ctx context.Context, baseURL, token, scheduleID, seatID, travelDate string) (target, error) {
	if scheduleID == "" || seatID == "" {
		var err error
		if scheduleID == "" {
			scheduleID, err = discoverSchedule(ctx, baseURL, travelDate)
			if err != nil {
				return target{}, err
			}
		}
	}

	status, data, apiErr, err := doJSON(ctx, http.MethodGet, baseURL+"/api/v1/schedules/"+scheduleID+"/seats", token, nil)
	if err != nil {
		return target{}, err
	}
	if status != http.StatusOK {
		return target{}, fmt.Errorf("seat map request failed: HTTP %d %s", status, errorMessage(apiErr))
	}
	var seatMap seatMapDTO
	if err := json.Unmarshal(data, &seatMap); err != nil {
		return target{}, fmt.Errorf("decode seat map: %w", err)
	}

	// The schedule detail is a second call so the banner can show route info.
	_, scheduleData, _, err := doJSON(ctx, http.MethodGet, baseURL+"/api/v1/schedules/"+scheduleID, token, nil)
	if err != nil {
		return target{}, err
	}
	var sched scheduleDTO
	_ = json.Unmarshal(scheduleData, &sched)

	t := target{
		scheduleID:  scheduleID,
		trainName:   sched.Train.Name,
		origin:      sched.Origin.Code,
		destination: sched.Destination.Code,
		departureAt: sched.DepartureAt,
	}
	if seatID == "" {
		found := false
		for _, coach := range seatMap.Coaches {
			for _, seat := range coach.Seats {
				if seat.Status == "available" {
					seatID = seat.ID
					t.seatNumber = seat.Number
					t.coach = coach.Code
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			return target{}, fmt.Errorf("no available seat on schedule %s", scheduleID)
		}
	} else {
		t.seatID = seatID
		for _, coach := range seatMap.Coaches {
			for _, seat := range coach.Seats {
				if seat.ID == seatID {
					t.seatNumber = seat.Number
					t.coach = coach.Code
				}
			}
		}
	}
	t.seatID = seatID
	return t, nil
}

func discoverSchedule(ctx context.Context, baseURL, travelDate string) (string, error) {
	_, data, _, err := doJSON(ctx, http.MethodGet, baseURL+"/api/v1/stations", "", nil)
	if err != nil {
		return "", err
	}
	var stations []stationDTO
	if err := json.Unmarshal(data, &stations); err != nil {
		return "", err
	}
	if len(stations) < 2 {
		return "", fmt.Errorf("not enough stations; run `make seed`")
	}

	origin, destination := "GMR", "BDG"
	have := map[string]bool{}
	for _, s := range stations {
		have[s.Code] = true
	}
	if !have[origin] || !have[destination] {
		origin, destination = stations[0].Code, stations[1].Code
	}

	dates := make([]string, 0, 7)
	if travelDate != "" {
		dates = append(dates, travelDate)
	} else {
		now := time.Now().In(jakarta())
		for i := 0; i < 7; i++ {
			dates = append(dates, now.AddDate(0, 0, i).Format("2006-01-02"))
		}
	}

	for _, date := range dates {
		url := fmt.Sprintf("%s/api/v1/schedules?origin=%s&destination=%s&date=%s", baseURL, origin, destination, date)
		_, data, apiErr, err := doJSON(ctx, http.MethodGet, url, "", nil)
		if err != nil {
			return "", err
		}
		if apiErr != nil {
			continue
		}
		var schedules []scheduleDTO
		if err := json.Unmarshal(data, &schedules); err != nil {
			return "", err
		}
		for _, s := range schedules {
			if s.AvailableSeats > 0 {
				return s.ID, nil
			}
		}
	}
	return "", fmt.Errorf("no bookable schedule found for %s→%s in the next 7 days", origin, destination)
}

func login(ctx context.Context, baseURL, email, password string) (string, error) {
	status, data, apiErr, err := doJSON(ctx, http.MethodPost, baseURL+"/api/v1/auth/login", "", map[string]string{
		"email": email, "password": password,
	})
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("login failed: HTTP %d %s", status, errorMessage(apiErr))
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", err
	}
	if payload.Token == "" {
		return "", fmt.Errorf("login returned an empty token")
	}
	return payload.Token, nil
}

func doJSON(ctx context.Context, method, url, token string, body any) (int, json.RawMessage, *apiError, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, nil, err
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = http.NoBody
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, nil, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	res, err := httpClient.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return res.StatusCode, nil, nil, err
	}

	var env envelope
	_ = json.Unmarshal(raw, &env)
	return res.StatusCode, env.Data, env.Error, nil
}

func errorMessage(e *apiError) string {
	if e == nil {
		return ""
	}
	return "[" + e.Code + "] " + e.Message
}

func jakarta() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}
