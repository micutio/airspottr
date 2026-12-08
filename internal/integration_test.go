//nolint:exhaustruct_v5 // integration test fixtures
package integration_test

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	srv "github.com/micutio/airspottr/internal/application/services"
	obs "github.com/micutio/airspottr/internal/domain/observation"
	"github.com/micutio/airspottr/internal/infrastructure/adsb"
	"github.com/micutio/airspottr/internal/infrastructure/data"
	"github.com/micutio/airspottr/internal/infrastructure/notify"
	pers "github.com/micutio/airspottr/internal/infrastructure/persistence"
	"github.com/micutio/airspottr/tickerapp"
	"github.com/micutio/airspottr/tuiapp"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func jsonHTTPResponse(body string) *http.Response {
	header := make(http.Header)
	header.Set("Content-Type", "application/json")
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

const sampleFlightrouteJSON = `{
	"response": {
		"flightroute": {
			"callsign": "BAW123",
			"callsign_icao": "BAW",
			"callsign_iata": "BA123",
			"airline": {
				"name": "British Airways",
				"icao": "BAW",
				"iata": "BA",
				"country": "United Kingdom",
				"country_iso": "GB",
				"callsign": "BAW"
			},
			"origin": {
				"country_iso_name": "GB",
				"country_name": "United Kingdom",
				"elevation": 0,
				"iata_code": "LHR",
				"icao_code": "EGLL",
				"latitude": 51.47,
				"longitude": -0.45,
				"municipality": "London",
				"name": "London Heathrow Airport"
			},
			"destination": {
				"country_iso_name": "US",
				"country_name": "United States",
				"elevation": 0,
				"iata_code": "JFK",
				"icao_code": "KJFK",
				"latitude": 40.64,
				"longitude": -73.78,
				"municipality": "New York",
				"name": "John F Kennedy International Airport"
			}
		}
	}
}`

func TestFullSpottingPipelineIntegration(t *testing.T) {
	t.Parallel()

	// Poll 1: aircraft without callsign; Poll 2: same hex with callsign BAW123.
	pollPayloads := []string{
		`{"aircraft":[{"hex":"400123","Flight":"","alt_baro":36000,"gs":450,"lat":53.6,"lon":10.0,"r":"G-ABCD","t":"B738"}]}`,
		`{"aircraft":[{"hex":"400123","Flight":"BAW123","alt_baro":37000,"gs":470,"lat":53.65,"lon":10.05,"r":"G-ABCD","t":"B738"}]}`,
	}
	var pollMu sync.Mutex
	pollIdx := 0

	aircraftClient := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			pollMu.Lock()
			defer pollMu.Unlock()
			payload := pollPayloads[min(pollIdx, len(pollPayloads)-1)]
			pollIdx++
			return jsonHTTPResponse(payload), nil
		}),
	}
	routeClient := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return jsonHTTPResponse(sampleFlightrouteJSON), nil
		}),
	}

	opts := adsb.RequestOptions{Lat: 53.55, Lon: 9.99, Radius: 250}
	aircraftReq, err := adsb.NewAircraftRequestWithClient(opts, aircraftClient, io.Discard)
	if err != nil {
		t.Fatalf("NewAircraftRequestWithClient() error = %v", err)
	}
	routeReq, err := adsb.NewFlightrouteRequestWithClient(routeClient, io.Discard)
	if err != nil {
		t.Fatalf("NewFlightrouteRequestWithClient() error = %v", err)
	}
	classifier, err := data.NewClassifier(io.Discard)
	if err != nil {
		t.Fatalf("NewClassifier() error = %v", err)
	}

	var notifyMu sync.Mutex
	var notifications []string
	notifier := notify.NewBeeepNotifierWithFunc(io.Discard, func(title, _ string, _ any) error {
		notifyMu.Lock()
		defer notifyMu.Unlock()
		notifications = append(notifications, title)
		return nil
	})

	dashboard := srv.NewDashboard(opts.Lat, opts.Lon, opts.Radius, classifier, io.Discard)
	dashboard.ConfigureRefresh(notifier, routeReq.GetFlightroutes)

	// Seed totals so first-time observations trigger rarity notifications.
	seed := int(math.Ceil(math.Pow(10, obs.SurprisalConstant)))
	dashboard.SightedTypes = seed
	dashboard.SightedOrigins = seed
	dashboard.SightedDestinations = seed

	// Poll 1: unknown flight classifies type and records rare type notification.
	sightings1 := dashboard.RefreshBatch(aircraftReq.RequestAircraft(), notifier.DefaultRarityNotifyToggles())
	if len(sightings1) != 1 || sightings1[0].LastFlightNo != obs.FlightUnknown {
		t.Fatalf("poll 1 unexpected sightings: %+v", sightings1)
	}

	// Poll 2: callsign BAW123 identified -> route enriched -> origin/destination rarity recorded without double-counting type.
	sightings2 := dashboard.RefreshBatch(aircraftReq.RequestAircraft(), notifier.DefaultRarityNotifyToggles())
	if len(sightings2) != 1 || sightings2[0].LastFlightNo != "BAW123" {
		t.Fatalf("poll 2 unexpected sightings: %+v", sightings2)
	}
	if sightings2[0].Flightroute.Origin.IataCode != "LHR" || sightings2[0].Flightroute.Destination.IataCode != "JFK" {
		t.Fatalf("expected enriched LHR->JFK route, got %+v", sightings2[0].Flightroute)
	}
	if dashboard.SightedTypes != seed+1 {
		t.Fatalf("SightedTypes = %d, want %d (must not double-count on callsign identification)",
			dashboard.SightedTypes, seed+1)
	}

	notifyMu.Lock()
	gotNotifications := append([]string(nil), notifications...)
	notifyMu.Unlock()
	if len(gotNotifications) < 2 {
		t.Fatalf("expected rarity notifications for type and OD route, got %v", gotNotifications)
	}

	// Persist state and restore into a brand new Dashboard, then replay same aircraft without double-counting.
	statePath := filepath.Join(t.TempDir(), "state.json")
	if saveErr := pers.SaveState(statePath, dashboard.SaveState(routeReq.GetPendingCallsigns())); saveErr != nil {
		t.Fatalf("SaveState() error = %v", saveErr)
	}

	loaded, loadErr := pers.LoadState(statePath)
	if loadErr != nil {
		t.Fatalf("LoadState() error = %v", loadErr)
	}
	savedLoc, ok := pers.StateForLocation(loaded, opts.Lat, opts.Lon)
	if !ok {
		t.Fatal("expected saved state for observer location")
	}

	dashboard2 := srv.NewDashboard(opts.Lat, opts.Lon, opts.Radius, classifier, io.Discard)
	dashboard2.ConfigureRefresh(notifier, routeReq.GetFlightroutes)
	if restoreErr := dashboard2.RestoreState(&savedLoc); restoreErr != nil {
		t.Fatalf("RestoreState() error = %v", restoreErr)
	}

	dashboard2.RefreshBatch(aircraftReq.RequestAircraft(), notifier.DefaultRarityNotifyToggles())
	if dashboard2.SightedTypes != seed+1 {
		t.Fatalf("SightedTypes after restore+replay = %d, want %d", dashboard2.SightedTypes, seed+1)
	}
	if dashboard2.SeenOrigin["London Heathrow Airport"] != 1 {
		t.Fatalf("SeenOrigin after restore+replay = %d, want 1", dashboard2.SeenOrigin["London Heathrow Airport"])
	}
}

func TestTUIModelEndToEndIntegration(t *testing.T) {
	t.Parallel()

	aircraftPayload := `{"aircraft":[{"hex":"400123","Flight":"BAW123","alt_baro":38000,"gs":490,"lat":53.6,"lon":10.0,"r":"G-ABCD","t":"B738"}]}`
	aircraftClient := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return jsonHTTPResponse(aircraftPayload), nil
		}),
	}
	routeClient := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return jsonHTTPResponse(sampleFlightrouteJSON), nil
		}),
	}

	opts := adsb.RequestOptions{Lat: 53.55, Lon: 9.99, Radius: 250}
	aircraftReq, err := adsb.NewAircraftRequestWithClient(opts, aircraftClient, io.Discard)
	if err != nil {
		t.Fatalf("NewAircraftRequestWithClient() error = %v", err)
	}
	routeReq, err := adsb.NewFlightrouteRequestWithClient(routeClient, io.Discard)
	if err != nil {
		t.Fatalf("NewFlightrouteRequestWithClient() error = %v", err)
	}
	classifier, err := data.NewClassifier(io.Discard)
	if err != nil {
		t.Fatalf("NewClassifier() error = %v", err)
	}

	dashboard := srv.NewDashboard(opts.Lat, opts.Lon, opts.Radius, classifier, io.Discard)
	notifier := notify.NewBeeepNotifierWithFunc(io.Discard, func(_, _ string, _ any) error { return nil })

	appModel, err := tuiapp.NewModel(tuiapp.Dependencies{
		AppName:             "airspottr-test",
		AircraftSource:      aircraftReq,
		FlightRouteSource:   routeReq,
		Dashboard:           dashboard,
		NotificationService: notifier,
		RequestOptions:      opts,
		ErrorLog:            io.Discard,
	})
	if err != nil {
		t.Fatalf("NewModel() error = %v", err)
	}

	_ = appModel.Init()
	appModel, _ = appModel.Update(tea.WindowSizeMsg{Width: 140, Height: 40})

	// Feed aircraft response fetched from HTTP-backed AircraftRequest.
	appModel, routeCmd := appModel.Update(tuiapp.AircraftResponseMsg(aircraftReq.RequestAircraft()))
	if routeCmd == nil {
		t.Fatal("expected async route lookup tea.Cmd")
	}

	// Execute async route command and feed result back into tea.Model.
	appModel, _ = appModel.Update(routeCmd())

	mainView := appModel.View()
	for _, want := range []string{"BAW123", "LHR", "JFK", "Highest", "Fastest"} {
		if !strings.Contains(mainView, want) {
			t.Errorf("main TUI view missing %q:\n%s", want, mainView)
		}
	}

	// Toggle global stats view and confirm origin/destination tables render.
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	statsView := appModel.View()
	if !strings.Contains(statsView, "London Heathrow") || !strings.Contains(statsView, "John F Kennedy") {
		t.Fatalf("global stats view missing airports:\n%s", statsView)
	}
}

func TestTickerAppLifecycleIntegration(t *testing.T) {
	t.Parallel()

	aircraftPayload := `{"aircraft":[{"hex":"400123","Flight":"BAW123","alt_baro":38000,"gs":490,"lat":53.6,"lon":10.0,"r":"G-ABCD","t":"B738"}]}`
	aircraftClient := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return jsonHTTPResponse(aircraftPayload), nil
		}),
	}
	routeClient := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return jsonHTTPResponse(sampleFlightrouteJSON), nil
		}),
	}

	opts := adsb.RequestOptions{Lat: 53.55, Lon: 9.99, Radius: 250}
	aircraftReq, err := adsb.NewAircraftRequestWithClient(opts, aircraftClient, io.Discard)
	if err != nil {
		t.Fatalf("NewAircraftRequestWithClient() error = %v", err)
	}
	routeReq, err := adsb.NewFlightrouteRequestWithClient(routeClient, io.Discard)
	if err != nil {
		t.Fatalf("NewFlightrouteRequestWithClient() error = %v", err)
	}
	classifier, err := data.NewClassifier(io.Discard)
	if err != nil {
		t.Fatalf("NewClassifier() error = %v", err)
	}

	dashboard := srv.NewDashboard(opts.Lat, opts.Lon, opts.Radius, classifier, io.Discard)
	notifier := notify.NewBeeepNotifierWithFunc(io.Discard, func(_, _ string, _ any) error { return nil })

	var summaryMu sync.Mutex
	var summaryBuf bytes.Buffer
	syncWriter := &lockedBuffer{mu: &summaryMu, buf: &summaryBuf}
	statePath := filepath.Join(t.TempDir(), "ticker_state.json")

	app := tickerapp.NewWithDependencies(tickerapp.Dependencies{
		AppName:            "airspottr-test",
		Options:            opts,
		AircraftRequest:    aircraftReq,
		FlightrouteRequest: routeReq,
		Dashboard:          dashboard,
		Notify:             notifier,
		SummaryNotify:      srv.NewStdoutNotifier(syncWriter),
		StatePath:          statePath,
		UpdateInterval:     10 * time.Millisecond,
		SummaryInterval:    25 * time.Millisecond,
	})

	app.Start()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		summaryMu.Lock()
		hasSummary := strings.Contains(summaryBuf.String(), "=== End Summary ===") &&
			strings.Contains(summaryBuf.String(), "BAW123")
		summaryMu.Unlock()
		if hasSummary {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	app.Stop()

	summaryMu.Lock()
	summaryOut := summaryBuf.String()
	summaryMu.Unlock()
	if !strings.Contains(summaryOut, "BAW123") || !strings.Contains(summaryOut, "=== Summary ===") {
		t.Fatalf("expected summary output containing BAW123, got:\n%s", summaryOut)
	}

	loaded, loadErr := pers.LoadState(statePath)
	if loadErr != nil {
		t.Fatalf("LoadState() error = %v", loadErr)
	}
	saved, ok := pers.StateForLocation(loaded, opts.Lat, opts.Lon)
	if !ok {
		t.Fatal("expected tickerapp to persist location state on Stop")
	}
	sighting, exists := saved.AircraftSightings["400123"]
	if !exists || sighting.Flightroute.Origin.IataCode != "LHR" {
		t.Fatalf("expected persisted sighting with LHR origin, got exists=%v sighting=%+v", exists, sighting)
	}
}

type lockedBuffer struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, err := l.buf.Write(p)
	if err != nil {
		return n, fmt.Errorf("write locked buffer: %w", err)
	}
	return n, nil
}
