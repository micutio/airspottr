//nolint:exhaustruct_v5 // Don't enforce for bubbletea and test fixtures.
package tuiapp

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	srv "github.com/micutio/airspottr/internal/application/services"
	obs "github.com/micutio/airspottr/internal/domain/observation"
	ref "github.com/micutio/airspottr/internal/domain/reference"
	"github.com/micutio/airspottr/internal/infrastructure/adsb"
)

type stubAircraftSource struct {
	records []obs.AircraftRecord
}

func (s stubAircraftSource) RequestAircraft() []obs.AircraftRecord {
	return s.records
}

type stubRouteSource struct {
	routes map[string]ref.FlightrouteRecord
}

func (f stubRouteSource) GetFlightroutes(callsigns []string) map[string]ref.FlightrouteRecord {
	out := make(map[string]ref.FlightrouteRecord, len(callsigns))
	for _, cs := range callsigns {
		if r, ok := f.routes[cs]; ok {
			out[cs] = r
		}
	}
	return out
}

func (stubRouteSource) GetPendingCallsigns() []string    { return nil }
func (stubRouteSource) RestorePendingCallsigns([]string) {}

type stubNotifier struct {
	lastToggles obs.RarityNotifyToggles
	calls       int
}

func (s *stubNotifier) EmitRarityNotifications(_ []obs.AircraftSighting, toggles obs.RarityNotifyToggles) {
	s.lastToggles = toggles
	s.calls++
}

func (*stubNotifier) DefaultRarityNotifyToggles() obs.RarityNotifyToggles {
	return obs.RarityNotifyToggles{Type: true, Operator: true, Country: true, Origin: true, Destination: true}
}

//nolint:ireturn // tea.Model interface
func newTestModel(
	t *testing.T,
	aircraft []obs.AircraftRecord,
	routes map[string]ref.FlightrouteRecord,
) (tea.Model, *srv.Dashboard, *stubNotifier) {
	t.Helper()
	dashboard := srv.NewDashboard(53.55, 9.99, 250, nil, io.Discard)
	notifier := &stubNotifier{}
	appModel, err := NewModel(Dependencies{
		AppName:             "testapp",
		AircraftSource:      stubAircraftSource{records: aircraft},
		FlightRouteSource:   stubRouteSource{routes: routes},
		Dashboard:           dashboard,
		NotificationService: notifier,
		RequestOptions:      adsb.RequestOptions{Lat: 53.55, Lon: 9.99, Radius: 250},
		ErrorLog:            io.Discard,
	})
	if err != nil {
		t.Fatalf("NewModel() unexpected error: %v", err)
	}
	return appModel, dashboard, notifier
}

func TestNewModelValidatesDependencies(t *testing.T) {
	t.Parallel()

	t.Run("missing dashboard", func(t *testing.T) {
		t.Parallel()
		_, err := NewModel(Dependencies{
			AircraftSource:    stubAircraftSource{},
			FlightRouteSource: stubRouteSource{},
		})
		if !errors.Is(err, ErrMissingDashboard) {
			t.Fatalf("NewModel() error = %v, want %v", err, ErrMissingDashboard)
		}
	})

	t.Run("missing sources", func(t *testing.T) {
		t.Parallel()
		_, err := NewModel(Dependencies{
			Dashboard: srv.NewDashboard(53.55, 9.99, 250, nil, io.Discard),
		})
		if !errors.Is(err, ErrMissingSources) {
			t.Fatalf("NewModel() error = %v, want %v", err, ErrMissingSources)
		}
	})
}

func TestModelQuitKeysReturnQuitCmd(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		msg  tea.KeyMsg
	}{
		{name: "q key", msg: tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}},
		{name: "ctrl+c", msg: tea.KeyMsg{Type: tea.KeyCtrlC}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			appModel, _, _ := newTestModel(t, nil, nil)
			_, cmd := appModel.Update(testCase.msg)
			if cmd == nil {
				t.Fatalf("expected non-nil quit command for %s", testCase.name)
			}
			if _, isQuit := cmd().(tea.QuitMsg); !isQuit {
				t.Fatalf("expected tea.QuitMsg for %s, got %T", testCase.name, cmd())
			}
		})
	}
}

func TestModelNotifyStripNavigationAndTogglesThroughTeaBoundary(t *testing.T) {
	t.Parallel()

	appModel, _, notifier := newTestModel(t, nil, nil)
	appModel, _ = appModel.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	// Enter notify strip via Tab, wrap left to Destination (index 4), toggle off with Space.
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyTab})
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyLeft})
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})

	// Move left again to Origin (index 3), toggle off with Space.
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyLeft})
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})

	// Exit notify strip via Esc.
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// Verify rendered view reflects toggled checkboxes.
	view := appModel.View()
	if !strings.Contains(view, "[ ] Origin") || !strings.Contains(view, "[ ] Destination") {
		t.Fatalf("expected Origin and Destination unchecked in view:\n%s", view)
	}

	// Verify hotkeys 'O' and 'D' toggle them back on and propagate to notifier on next batch.
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'O'}})
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'D'}})
	_, _ = appModel.Update(AircraftResponseMsg{
		obs.AircraftRecord{Hex: "abc123", Flight: "BAW123", Lat: 53.6, Lon: 10.0},
	})

	if notifier.calls != 1 {
		t.Fatalf("notifier.calls = %d, want 1", notifier.calls)
	}
	if !notifier.lastToggles.Origin || !notifier.lastToggles.Destination {
		t.Fatalf("expected Origin and Destination re-enabled, got %+v", notifier.lastToggles)
	}
}

func TestModelFetchesFlightRoutesAsynchronously(t *testing.T) {
	t.Parallel()

	route := *ref.GetDefaultFlightrouteRecord()
	route.Callsign = "BAW123"
	route.Origin.IataCode = "LHR"
	route.Origin.Airport = "London Heathrow Airport"
	route.Destination.IataCode = "JFK"
	route.Destination.Airport = "John F Kennedy International Airport"

	appModel, dashboard, _ := newTestModel(t, nil, map[string]ref.FlightrouteRecord{"BAW123": route})
	appModel, _ = appModel.Update(tea.WindowSizeMsg{Width: 140, Height: 40})

	records := AircraftResponseMsg{
		obs.AircraftRecord{Hex: "abc123", Flight: "BAW123", Lat: 53.6, Lon: 10.0},
	}

	var cmd tea.Cmd
	appModel, cmd = appModel.Update(records)
	if cmd == nil {
		t.Fatal("expected async flight route command after AircraftResponseMsg")
	}

	msg := cmd()
	routesMsg, ok := msg.(FlightRoutesResponseMsg)
	if !ok {
		t.Fatalf("expected FlightRoutesResponseMsg, got %T", msg)
	}

	appModel, _ = appModel.Update(routesMsg)
	sightings := dashboard.GetCurrentSightings()
	if len(sightings) != 1 || sightings[0].Flightroute.Origin.IataCode != "LHR" {
		t.Fatalf("expected route LHR->JFK assigned after FlightRoutesResponseMsg, got %+v", sightings)
	}

	// Switch to global stats view via Space and confirm Origin/Destination airports render.
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	view := appModel.View()
	if !strings.Contains(view, "London Heathrow") || !strings.Contains(view, "John F Kennedy") {
		t.Fatalf("expected origin and destination airports in global stats view:\n%s", view)
	}
}

func TestModelLifecycleTicksAndInit(t *testing.T) {
	t.Parallel()

	appModel, _, _ := newTestModel(t, []obs.AircraftRecord{
		{Hex: "abc123", Flight: "BAW123", Lat: 53.6, Lon: 10.0},
	}, nil)

	if cmd := appModel.Init(); cmd == nil {
		t.Fatal("Init() returned nil command, expected batch of ticks and initial fetch")
	}
	if _, cmd := appModel.Update(UpdateTickMsg(time.Now())); cmd == nil {
		t.Fatal("Update(UpdateTickMsg) returned nil command")
	}
	if _, cmd := appModel.Update(AircraftQueryTickMsg(time.Now())); cmd == nil {
		t.Fatal("Update(AircraftQueryTickMsg) returned nil command")
	}
}
