//nolint:exhaustruct_v5
package notify

import (
	"strings"
	"testing"

	obs "github.com/micutio/airspottr/internal/domain/observation"
	ref "github.com/micutio/airspottr/internal/domain/reference"
)

func TestFormatRareSightingOriginDestination(t *testing.T) {
	t.Parallel()

	route := *ref.GetDefaultFlightrouteRecord()
	route.Origin.Airport = "London Heathrow Airport"
	route.Destination.Airport = "John F Kennedy International Airport"

	sighting := obs.AircraftSighting{
		LastFlightNo: "BAW123",
		Registration: "G-ABCD",
		Distance:     42,
		Direction:    ref.Direction("N"),
		Flightroute:  route,
	}

	originMsgs := formatRareSighting(sighting, obs.RareOrigin)
	if len(originMsgs) != 1 || originMsgs[0].header != "Rare Origin: London Heathrow Airport" {
		t.Fatalf("unexpected RareOrigin messages: %+v", originMsgs)
	}

	destMsgs := formatRareSighting(sighting, obs.RareDestination)
	if len(destMsgs) != 1 || destMsgs[0].header != "Rare Destination: John F Kennedy International Airport" {
		t.Fatalf("unexpected RareDestination messages: %+v", destMsgs)
	}

	bothMsgs := formatRareSighting(sighting, obs.RareOrigin|obs.RareDestination)
	wantRoute := "London Heathrow Airport -> John F Kennedy International Airport"
	if len(bothMsgs) != 1 || !strings.Contains(bothMsgs[0].body, wantRoute) {
		t.Fatalf("unexpected RareOrigin|RareDestination messages: %+v", bothMsgs)
	}
}
