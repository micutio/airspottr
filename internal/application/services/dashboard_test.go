//nolint:exhaustruct_v5
package services

import (
	"io"
	"slices"
	"testing"

	obs "github.com/micutio/airspottr/internal/domain/observation"
	ref "github.com/micutio/airspottr/internal/domain/reference"
)

func TestGetCallsignsRequiringRoutes(t *testing.T) {
	t.Parallel()

	assignedRoute := *ref.GetDefaultFlightrouteRecord()
	assignedRoute.Callsign = "DLH456"

	sightings := []obs.AircraftSighting{
		{LastFlightNo: obs.FlightUnknown},
		{LastFlightNo: "BAW123", Flightroute: ref.FlightrouteRecord{}},
		{LastFlightNo: "DLH456", Flightroute: assignedRoute},
		{LastFlightNo: "AFR789", Flightroute: *ref.GetDefaultFlightrouteRecord()},
	}

	got := GetCallsignsRequiringRoutes(sightings)
	want := []string{"BAW123"}
	if !slices.Equal(got, want) {
		t.Fatalf("GetCallsignsRequiringRoutes() = %v, want %v", got, want)
	}
}

func TestRefreshBatchAssignsFlightRoutesByCallsign(t *testing.T) {
	t.Parallel()

	dashboard := NewDashboard(
		53.55,
		9.99,
		250,
		nil,
		io.Discard,
	)

	expectedRoute := *ref.GetDefaultFlightrouteRecord()
	expectedRoute.Callsign = "BAW123"
	expectedRoute.Origin.IataCode = "LHR"
	expectedRoute.Destination.IataCode = "JFK"

	var requestedCallsigns []string
	dashboard.ConfigureRefresh(
		nil,
		func(callsigns []string) map[string]ref.FlightrouteRecord {
			requestedCallsigns = append(requestedCallsigns, callsigns...)
			return map[string]ref.FlightrouteRecord{
				"BAW123": expectedRoute,
			}
		})

	records := []obs.AircraftRecord{
		{
			Hex:    "abc123",
			Flight: "BAW123",
			Lat:    53.6,
			Lon:    10.0,
		},
	}

	current := dashboard.RefreshBatch(records, obs.RarityNotifyToggles{})
	if !slices.Equal(requestedCallsigns, []string{"BAW123"}) {
		t.Fatalf("requested callsigns = %v, want [BAW123]", requestedCallsigns)
	}
	if len(current) != 1 {
		t.Fatalf("len(current) = %d, want 1", len(current))
	}
	if current[0].Flightroute.Origin.IataCode != "LHR" ||
		current[0].Flightroute.Destination.IataCode != "JFK" {
		t.Fatalf("current sighting route not updated: %#v", current[0].Flightroute)
	}

	stored, exists := dashboard.Sightings["abc123"]
	if !exists {
		t.Fatal("expected sighting stored in dashboard under hex abc123")
	}
	if stored.Flightroute != expectedRoute {
		t.Fatalf("stored sighting route = %#v, want %#v", stored.Flightroute, expectedRoute)
	}

	// Subsequent refresh for the same aircraft/flight should preserve the route without re-requesting.
	requestedCallsigns = nil
	current = dashboard.RefreshBatch(records, obs.RarityNotifyToggles{})
	if len(requestedCallsigns) != 0 {
		t.Fatalf("expected no route lookup on second pass, got %v", requestedCallsigns)
	}
	if current[0].Flightroute != expectedRoute {
		t.Fatalf("expected route preserved on second pass, got %#v", current[0].Flightroute)
	}
}

type mockNotifier struct {
	calls []struct {
		sightings []obs.AircraftSighting
		toggles   obs.RarityNotifyToggles
	}
}

func (m *mockNotifier) EmitRarityNotifications(
	sightings []obs.AircraftSighting,
	toggles obs.RarityNotifyToggles,
) {
	m.calls = append(m.calls, struct {
		sightings []obs.AircraftSighting
		toggles   obs.RarityNotifyToggles
	}{sightings: sightings, toggles: toggles})
}

func (m *mockNotifier) DefaultRarityNotifyToggles() obs.RarityNotifyToggles {
	return obs.RarityNotifyToggles{Type: true, Operator: true, Country: true, Origin: true, Destination: true}
}

func TestAssignFlightRoutesAndNotifyOnlyForwardsODToggles(t *testing.T) {
	t.Parallel()

	notifier := &mockNotifier{}
	dashboard := NewDashboard(53.55, 9.99, 250, nil, io.Discard)
	dashboard.ConfigureRefresh(notifier, nil)

	records := []obs.AircraftRecord{{Hex: "abc123", Flight: "BAW123", Lat: 53.6, Lon: 10.0}}
	dashboard.RefreshBatch(records, obs.RarityNotifyToggles{Type: true, Origin: true, Destination: false})
	notifier.calls = nil

	route := *ref.GetDefaultFlightrouteRecord()
	route.Callsign = "BAW123"
	route.Origin.Airport = "Rare Airport"
	route.Destination.Airport = "Common Airport"

	dashboard.AssignFlightRoutesAndNotify(
		map[string]ref.FlightrouteRecord{"BAW123": route},
		obs.RarityNotifyToggles{Type: true, Operator: true, Country: true, Origin: true, Destination: false},
	)

	if len(notifier.calls) != 1 {
		t.Fatalf("expected 1 notification call, got %d", len(notifier.calls))
	}
	gotToggles := notifier.calls[0].toggles
	if gotToggles.Type || gotToggles.Operator || gotToggles.Country {
		t.Fatalf("expected Type/Operator/Country toggles cleared for route notification, got %+v", gotToggles)
	}
	if !gotToggles.Origin || gotToggles.Destination {
		t.Fatalf("expected Origin=true, Destination=false, got %+v", gotToggles)
	}
}

func TestAssignFlightRoutesCountsEachAirportOnce(t *testing.T) {
	t.Parallel()

	dashboard := NewDashboard(53.55, 9.99, 250, nil, io.Discard)
	records := []obs.AircraftRecord{{Hex: "abc123", Flight: "BAW123", Lat: 53.6, Lon: 10.0}}
	dashboard.RefreshBatch(records, obs.RarityNotifyToggles{})

	route := *ref.GetDefaultFlightrouteRecord()
	route.Callsign = "BAW123"
	route.Origin.Airport = "London Heathrow Airport"
	route.Destination.Airport = "John F Kennedy International Airport"

	routes := map[string]ref.FlightrouteRecord{"BAW123": route}
	dashboard.AssignFlightRoutes(routes)

	if got := dashboard.SeenOrigin[route.Origin.Airport]; got != 1 {
		t.Fatalf("SeenOrigin = %d, want 1", got)
	}
	if got := dashboard.SightedOrigins; got != 1 {
		t.Fatalf("SightedOrigins = %d, want 1", got)
	}
	if got := dashboard.SeenDestination[route.Destination.Airport]; got != 1 {
		t.Fatalf("SeenDestination = %d, want 1", got)
	}
	if got := dashboard.SightedDestinations; got != 1 {
		t.Fatalf("SightedDestinations = %d, want 1", got)
	}

	// Re-assigning the same route (e.g. cached replay) must not double-count.
	dashboard.AssignFlightRoutes(routes)
	if got := dashboard.SeenOrigin[route.Origin.Airport]; got != 1 {
		t.Fatalf("SeenOrigin after replay = %d, want 1", got)
	}
	if got := dashboard.SeenDestination[route.Destination.Airport]; got != 1 {
		t.Fatalf("SeenDestination after replay = %d, want 1", got)
	}
}

func TestAssignFlightRoutesAndNotifyAfterAircraftLeavesCurrentBatch(t *testing.T) {
	t.Parallel()

	notifier := &mockNotifier{}
	dashboard := NewDashboard(53.55, 9.99, 250, nil, io.Discard)
	dashboard.ConfigureRefresh(notifier, nil)

	// Poll 1: aircraft is present, route lookup pending.
	dashboard.RefreshBatch(
		[]obs.AircraftRecord{{Hex: "abc123", Flight: "BAW123", Lat: 53.6, Lon: 10.0}},
		obs.RarityNotifyToggles{Origin: true, Destination: true},
	)
	// Poll 2: aircraft left currentSightings before route lookup completed.
	dashboard.RefreshBatch(nil, obs.RarityNotifyToggles{Origin: true, Destination: true})
	notifier.calls = nil

	route := *ref.GetDefaultFlightrouteRecord()
	route.Callsign = "BAW123"
	route.Origin.Airport = "London Heathrow Airport"
	route.Destination.Airport = "John F Kennedy International Airport"

	dashboard.AssignFlightRoutesAndNotify(
		map[string]ref.FlightrouteRecord{"BAW123": route},
		obs.RarityNotifyToggles{Origin: true, Destination: true},
	)

	if got := dashboard.SeenOrigin[route.Origin.Airport]; got != 1 {
		t.Fatalf("SeenOrigin = %d, want 1", got)
	}
	if len(notifier.calls) != 1 || len(notifier.calls[0].sightings) != 1 {
		t.Fatalf("expected 1 sighting notified from Sightings fallback, got %+v", notifier.calls)
	}
}

func TestDashboardSaveAndRestoreState(t *testing.T) {
	t.Parallel()

	dashboard := NewDashboard(53.55, 9.99, 250, nil, nil)
	dashboard.RefreshBatch([]obs.AircraftRecord{
		{Hex: "a1", Flight: "BAW1", Lat: 53.6, Lon: 10.0, GroundSpeed: 500, AltBaro: 38000.0},
		{Hex: "a2", Flight: "DLH2", Lat: 53.7, Lon: 10.1, GroundSpeed: 420, AltBaro: 41000.0},
	}, obs.RarityNotifyToggles{})

	if got := dashboard.GetFastest().LastFlightNo; got != "BAW1" {
		t.Fatalf("GetFastest() = %q, want BAW1", got)
	}
	if got := dashboard.GetHighest().LastFlightNo; got != "DLH2" {
		t.Fatalf("GetHighest() = %q, want DLH2", got)
	}
	if got := len(dashboard.GetCurrentSightings()); got != 2 {
		t.Fatalf("len(GetCurrentSightings()) = %d, want 2", got)
	}

	saved := dashboard.SaveState([]string{"BAW1"})
	locKey := ref.LocationKey(53.55, 9.99)
	locState, ok := saved.LocationStates[locKey]
	if !ok {
		t.Fatalf("expected LocationStates[%q] present", locKey)
	}

	restored := NewDashboard(53.55, 9.99, 250, nil, io.Discard)
	if err := restored.RestoreState(&locState); err != nil {
		t.Fatalf("RestoreState() unexpected error: %v", err)
	}
	if restored.GetFastest().LastFlightNo != "BAW1" || restored.GetHighest().LastFlightNo != "DLH2" {
		t.Fatalf("restored fastest/highest mismatch: fastest=%q highest=%q",
			restored.GetFastest().LastFlightNo, restored.GetHighest().LastFlightNo)
	}

	// Nil state is a no-op.
	if err := restored.RestoreState(nil); err != nil {
		t.Fatalf("RestoreState(nil) unexpected error: %v", err)
	}

	// Coordinate mismatch returns error.
	otherLoc := NewDashboard(1.35, 103.82, 250, nil, io.Discard)
	if err := otherLoc.RestoreState(&locState); err == nil {
		t.Fatal("expected error restoring state from different coordinates, got nil")
	}
}
