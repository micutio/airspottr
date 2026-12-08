package adsb

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func jsonResponse(status int, contentType, body string) *http.Response {
	header := make(http.Header)
	if contentType != "" {
		header.Set("Content-Type", contentType)
	}
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestAircraftRequestMapsJSONToDomainModel(t *testing.T) {
	t.Parallel()

	raw := `{
		"now": 1,
		"resultCount": 1,
		"ptime": 2,
		"aircraft": [
			{
				"hex": "abc123",
				"Flight": "BAW123",
				"alt_baro": 39000,
				"lat": 51.5,
				"lon": -0.12,
				"r": "G-ABCD",
				"t": "A319",
				"desc": "Airbus A319",
				"ownOp": "British Airways"
			}
		]
	}`

	client := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, "application/json", raw), nil
		}),
	}

	req, err := NewAircraftRequestWithClient(
		RequestOptions{Lat: 51.5, Lon: -0.12, Radius: 100},
		client,
		io.Discard,
	)
	if err != nil {
		t.Fatalf("NewAircraftRequestWithClient() error = %v", err)
	}

	records := req.RequestAircraft()
	if len(records) != 1 {
		t.Fatalf("len(records) = %d, want 1", len(records))
	}

	aircraft := records[0]
	if aircraft.Hex != "abc123" {
		t.Fatalf("hex mismatch: got %q", aircraft.Hex)
	}
	if aircraft.GetCallsignAsStr() != "BAW123" {
		t.Fatalf("callsign mismatch: got %q", aircraft.GetCallsignAsStr())
	}
	if aircraft.Description != "Airbus A319" {
		t.Fatalf("description mismatch: got %q", aircraft.Description)
	}
	if aircraft.OwnOp != "British Airways" {
		t.Fatalf("owner mismatch: got %q", aircraft.OwnOp)
	}
}

func TestFlightrouteRequestMapsJSONToDomainModel(t *testing.T) {
	t.Parallel()

	raw := `{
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
					"name": "Heathrow"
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
					"name": "John F. Kennedy"
				}
			}
		}
	}`

	client := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, "application/json", raw), nil
		}),
	}

	req, err := NewFlightrouteRequestWithClient(client, io.Discard)
	if err != nil {
		t.Fatalf("NewFlightrouteRequestWithClient() error = %v", err)
	}

	routes := req.GetFlightroutes([]string{"BAW123"})
	route, ok := routes["BAW123"]
	if !ok {
		t.Fatal("expected route for BAW123")
	}
	if route.Callsign != "BAW123" {
		t.Fatalf("callsign mismatch: got %q", route.Callsign)
	}
	if route.Airline.Country != "United Kingdom" {
		t.Fatalf("airline country mismatch: got %q", route.Airline.Country)
	}
	if route.Origin.Airport != "Heathrow" {
		t.Fatalf("origin airport mismatch: got %q", route.Origin.Airport)
	}
	if route.Destination.Airport != "John F. Kennedy" {
		t.Fatalf("destination airport mismatch: got %q", route.Destination.Airport)
	}
}

func TestPendingCallsignsAreDeduplicated(t *testing.T) {
	t.Parallel()

	var logBuf bytes.Buffer
	client := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, "application/json", `{"response":{"flightroute":{}}}`), nil
		}),
	}

	req, err := NewFlightrouteRequestWithClient(client, &logBuf)
	if err != nil {
		t.Fatalf("NewFlightrouteRequestWithClient() unexpected error: %v", err)
	}

	// RestorePendingCallsigns deduplicates and ignores empty strings.
	req.RestorePendingCallsigns([]string{"BAW123", "DLH456", "BAW123", ""})
	got := req.GetPendingCallsigns()
	want := []string{"BAW123", "DLH456"}
	if !slices.Equal(got, want) {
		t.Fatalf("GetPendingCallsigns() after restore = %v, want %v", got, want)
	}

	// Queue more than FlightRouteQueryThreshold callsigns with duplicates; overflow stays deduplicated in pending.
	batch := []string{
		"CS01", "CS02", "CS03", "CS04", "CS05",
		"CS06", "CS07", "CS08", "CS09", "CS10",
		"CS11", "CS11", "CS12", "",
	}
	req.GetFlightroutes(batch)

	// 2 restored + 12 unique new = 14 total; FlightRouteQueryThreshold (10) processed -> 4 remaining.
	gotRemaining := req.GetPendingCallsigns()
	wantRemaining := []string{"CS09", "CS10", "CS11", "CS12"}
	if !slices.Equal(gotRemaining, wantRemaining) {
		t.Fatalf("GetPendingCallsigns() after batch = %v, want %v", gotRemaining, wantRemaining)
	}
}
