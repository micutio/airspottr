//nolint:exhaustruct_v5 // test fixtures
package tickerapp

import (
	"bytes"
	"io"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	srv "github.com/micutio/airspottr/internal/application/services"
	obs "github.com/micutio/airspottr/internal/domain/observation"
	ref "github.com/micutio/airspottr/internal/domain/reference"
	"github.com/micutio/airspottr/internal/infrastructure/adsb"
	pers "github.com/micutio/airspottr/internal/infrastructure/persistence"
)

type stubAircraftSource struct {
	records []obs.AircraftRecord
	calls   atomic.Int32
}

func (s *stubAircraftSource) RequestAircraft() []obs.AircraftRecord {
	s.calls.Add(1)
	return s.records
}

type stubRouteSource struct {
	routes  map[string]ref.FlightrouteRecord
	pending []string
}

func (s *stubRouteSource) GetFlightroutes(callsigns []string) map[string]ref.FlightrouteRecord {
	out := make(map[string]ref.FlightrouteRecord, len(callsigns))
	for _, cs := range callsigns {
		if r, ok := s.routes[cs]; ok {
			out[cs] = r
		}
	}
	return out
}

func (s *stubRouteSource) GetPendingCallsigns() []string    { return s.pending }
func (s *stubRouteSource) RestorePendingCallsigns([]string) {}

type stubNotifier struct {
	calls atomic.Int32
}

func (s *stubNotifier) EmitRarityNotifications(_ []obs.AircraftSighting, _ obs.RarityNotifyToggles) {
	s.calls.Add(1)
}

func (*stubNotifier) DefaultRarityNotifyToggles() obs.RarityNotifyToggles {
	return obs.RarityNotifyToggles{Type: true, Operator: true, Country: true, Origin: true, Destination: true}
}

type stubSummaryPrinter struct {
	calls atomic.Int32
}

func (s *stubSummaryPrinter) PrintSummary(_ *srv.Dashboard) {
	s.calls.Add(1)
}

func TestNewWithDependenciesAppliesDefaults(t *testing.T) {
	t.Parallel()

	app := NewWithDependencies(Dependencies{AppName: "testapp"})
	if app.logger == nil {
		t.Fatal("expected non-nil default logger")
	}
	if app.done == nil {
		t.Fatal("expected non-nil default done channel")
	}
	if app.updateInterval != adsb.AircraftUpdateInterval {
		t.Fatalf("updateInterval = %v, want %v", app.updateInterval, adsb.AircraftUpdateInterval)
	}
	if app.summaryInterval != adsb.SummaryInterval {
		t.Fatalf("summaryInterval = %v, want %v", app.summaryInterval, adsb.SummaryInterval)
	}
}

func TestTickerAppPollSummaryAndGracefulStopPersistsState(t *testing.T) {
	t.Parallel()

	statePath := filepath.Join(t.TempDir(), "state.json")
	dashboard := srv.NewDashboard(53.55, 9.99, 250, nil, io.Discard)

	route := *ref.GetDefaultFlightrouteRecord()
	route.Callsign = "BAW123"
	route.Origin.IataCode = "LHR"
	route.Origin.Airport = "London Heathrow Airport"
	route.Destination.IataCode = "JFK"
	route.Destination.Airport = "John F Kennedy International Airport"

	aircraftSrc := &stubAircraftSource{
		records: []obs.AircraftRecord{
			{Hex: "abc123", Flight: "BAW123", Lat: 53.6, Lon: 10.0, GroundSpeed: 420, AltBaro: 35000.0},
		},
	}
	routeSrc := &stubRouteSource{
		routes:  map[string]ref.FlightrouteRecord{"BAW123": route},
		pending: []string{"DLH456"},
	}
	notifier := &stubNotifier{}
	summary := &stubSummaryPrinter{}
	var stderr bytes.Buffer

	app := NewWithDependencies(Dependencies{
		AppName:            "testapp",
		Options:            adsb.RequestOptions{Lat: 53.55, Lon: 9.99, Radius: 250},
		AircraftRequest:    aircraftSrc,
		FlightrouteRequest: routeSrc,
		Dashboard:          dashboard,
		Notify:             notifier,
		SummaryNotify:      summary,
		Stderr:             &stderr,
		StatePath:          statePath,
		UpdateInterval:     10 * time.Millisecond,
		SummaryInterval:    15 * time.Millisecond,
	})

	app.Start()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if aircraftSrc.calls.Load() > 0 && summary.calls.Load() > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Stop must be idempotent and persist state to statePath.
	app.Stop()
	app.Stop()

	if aircraftSrc.calls.Load() == 0 {
		t.Fatal("expected at least one aircraft poll before Stop")
	}
	if summary.calls.Load() == 0 {
		t.Fatal("expected at least one summary print before Stop")
	}
	if notifier.calls.Load() == 0 {
		t.Fatal("expected notifier to be invoked during poll")
	}

	loaded, err := pers.LoadState(statePath)
	if err != nil {
		t.Fatalf("LoadState() error = %v", err)
	}
	saved, ok := pers.StateForLocation(loaded, 53.55, 9.99)
	if !ok {
		t.Fatal("expected dashboard state saved for (53.55, 9.99)")
	}
	if _, exists := saved.AircraftSightings["abc123"]; !exists {
		t.Fatalf("expected sighting abc123 persisted, got %+v", saved.AircraftSightings)
	}
	if len(loaded.InternalState.FlightrouteRepoState.PendingCallsigns) != 1 ||
		loaded.InternalState.FlightrouteRepoState.PendingCallsigns[0] != "DLH456" {
		t.Fatalf("expected pending callsigns [DLH456], got %v",
			loaded.InternalState.FlightrouteRepoState.PendingCallsigns)
	}
}
