//nolint:exhaustruct_v5 // Don't enforce for bubbletea.
package tuiapp

import (
	"io"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	srv "github.com/micutio/airspottr/internal/application/services"
	obs "github.com/micutio/airspottr/internal/domain/observation"
	ref "github.com/micutio/airspottr/internal/domain/reference"
)

func TestHandleKeyQuit(t *testing.T) {
	t.Parallel()
	var m model
	cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatal("expected non-nil quit command")
	}
}

func TestHandleKeyCtrlC(t *testing.T) {
	t.Parallel()
	var m model
	cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("expected non-nil quit command")
	}
}

func TestNavigateNotifyStripWrapsAround(t *testing.T) {
	t.Parallel()
	testModel := model{
		inputFocus:     focusNotifyStrip,
		notifyStripIdx: 0,
	}
	// Moving left from index 0 should wrap to the last item (notifyDestination), not become -1.
	testModel.navigateNotifyStrip("left")
	if testModel.notifyStripIdx != notifyDestination {
		t.Fatalf("notifyStripIdx after left wrap = %d, want %d", testModel.notifyStripIdx, notifyDestination)
	}

	// Spacebar toggles the selected notify flag.
	testModel.navigateNotifyStrip(" ")
	if !testModel.notifyOnDestination {
		t.Fatal("expected notifyOnDestination to be toggled true")
	}

	// Moving left again selects notifyOrigin and toggles it.
	testModel.navigateNotifyStrip("left")
	if testModel.notifyStripIdx != notifyOrigin {
		t.Fatalf("notifyStripIdx after second left = %d, want %d", testModel.notifyStripIdx, notifyOrigin)
	}
	testModel.navigateNotifyStrip(" ")
	if !testModel.notifyOnOrigin {
		t.Fatal("expected notifyOnOrigin to be toggled true")
	}

	// Moving right twice from notifyOrigin wraps back to index 0 (notifyType).
	testModel.navigateNotifyStrip("right")
	testModel.navigateNotifyStrip("right")
	if testModel.notifyStripIdx != notifyType {
		t.Fatalf("notifyStripIdx after right wrap = %d, want %d", testModel.notifyStripIdx, notifyType)
	}
}

func TestHandleKeyOriginDestinationNotifyToggles(t *testing.T) {
	t.Parallel()

	theme := getDefaultTheme()
	style := initTableStyle(theme)
	testModel := model{
		tableStyle: style,
		theme:      theme,
		tables:     newTuiTables(style),
		inputFocus: focusTable,
	}

	testModel.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'O'}})
	if !testModel.notifyOnOrigin {
		t.Fatal("expected 'O' hotkey to toggle notifyOnOrigin true")
	}

	testModel.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'D'}})
	if !testModel.notifyOnDestination {
		t.Fatal("expected 'D' hotkey to toggle notifyOnDestination true")
	}
}

type mockRouteSource struct {
	routes map[string]ref.FlightrouteRecord
}

func (f mockRouteSource) GetFlightroutes(callsigns []string) map[string]ref.FlightrouteRecord {
	out := make(map[string]ref.FlightrouteRecord, len(callsigns))
	for _, cs := range callsigns {
		if r, ok := f.routes[cs]; ok {
			out[cs] = r
		}
	}
	return out
}

func (mockRouteSource) GetPendingCallsigns() []string    { return nil }
func (mockRouteSource) RestorePendingCallsigns([]string) {}

func TestUpdateFetchesFlightRoutesAsynchronously(t *testing.T) {
	t.Parallel()

	route := *ref.GetDefaultFlightrouteRecord()
	route.Callsign = "BAW123"
	route.Origin.IataCode = "LHR"
	route.Origin.Airport = "London Heathrow Airport"
	route.Destination.IataCode = "JFK"
	route.Destination.Airport = "John F Kennedy International Airport"

	theme := getDefaultTheme()
	style := initTableStyle(theme)
	testModel := &model{
		tableStyle:      style,
		theme:           theme,
		tables:          newTuiTables(style),
		dashboard:       srv.NewDashboard(53.55, 9.99, 250, nil, io.Discard),
		flightrouteRepo: mockRouteSource{routes: map[string]ref.FlightrouteRecord{"BAW123": route}},
	}

	records := AircraftResponseMsg{
		obs.AircraftRecord{Hex: "abc123", Flight: "BAW123", Lat: 53.6, Lon: 10.0},
	}

	_, cmd := testModel.Update(records)
	if cmd == nil {
		t.Fatal("expected async flight route command after AircraftResponseMsg")
	}

	msg := cmd()
	routesMsg, ok := msg.(FlightRoutesResponseMsg)
	if !ok {
		t.Fatalf("expected FlightRoutesResponseMsg, got %T", msg)
	}

	testModel.Update(routesMsg)
	sightings := testModel.dashboard.GetCurrentSightings()
	if len(sightings) != 1 || sightings[0].Flightroute.Origin.IataCode != "LHR" {
		t.Fatalf("expected route LHR->JFK assigned after FlightRoutesResponseMsg, got %+v", sightings)
	}

	originRows := testModel.tables.rarities[rarityByOrigin].table.Rows()
	if len(originRows) != 1 || originRows[0][1] != "London Heathrow Airport" {
		t.Fatalf("expected Origin rarity table populated, got %+v", originRows)
	}
	destRows := testModel.tables.rarities[rarityByDestination].table.Rows()
	if len(destRows) != 1 || destRows[0][1] != "John F Kennedy International Airport" {
		t.Fatalf("expected Destination rarity table populated, got %+v", destRows)
	}
}
