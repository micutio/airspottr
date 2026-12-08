//nolint:exhaustruct_v5
package observation

import (
	"strings"
	"testing"
	"time"
)

func TestAircraftRecordGetCallsignAsIcaoCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		flightNo string
		want     string
	}{
		{name: "trimmed civilian callsign", flightNo: "SIA106  ", want: "SIA"},
		{name: "lowercase normalized", flightNo: " baw123 ", want: "BAW"},
		{name: "military callsign", flightNo: "RCH801", want: "RCH"},
		{name: "empty flight", flightNo: "   ", want: FlightUnknownCode},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			aircraft := AircraftRecord{Flight: tc.flightNo}
			if got := aircraft.GetCallsignAsIcaoCode(); got != tc.want {
				t.Errorf("GetCallsignAsIcaoCode() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAircraftRecordGetCallsignAsStr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		flightNo string
		want     string
	}{
		{name: "normalized uppercase", flightNo: " dlh456 ", want: "DLH456"},
		{name: "empty returns unknown", flightNo: "", want: FlightUnknown},
		{name: "whitespace returns unknown", flightNo: "   ", want: FlightUnknown},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			aircraft := AircraftRecord{Flight: tc.flightNo}
			if got := aircraft.GetCallsignAsStr(); got != tc.want {
				t.Errorf("GetCallsignAsStr() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAircraftRecordGetAltitudeAsStr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		altBaro any
		want    string
	}{
		{name: "float altitude formatted", altBaro: 35000.0, want: "35000"},
		{name: "ground string", altBaro: "ground", want: "ground"},
		{name: "nil returns unknown", altBaro: nil, want: AltitudeUnknown},
		{name: "unsupported type returns unknown", altBaro: 35000, want: AltitudeUnknown},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			aircraft := AircraftRecord{AltBaro: tc.altBaro}
			if got := aircraft.GetAltitudeAsStr(); got != tc.want {
				t.Errorf("GetAltitudeAsStr() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAircraftRecordGetRegistrationPrefix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		reg  string
		want string
	}{
		{name: "hyphenated prefix", reg: "G-ABCD", want: "G"},
		{name: "two-letter prefix", reg: "VH-FGB", want: "VH"},
		{name: "no hyphen returns whole registration", reg: "N12345", want: "N12345"},
		{name: "empty", reg: "", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			aircraft := AircraftRecord{Registration: tc.reg}
			if got := aircraft.GetRegistrationPrefix(); got != tc.want {
				t.Errorf("GetRegistrationPrefix() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNewSightingAndSightingToString(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 8, 12, 0, 10, 0, time.UTC)
	rec := AircraftRecord{
		Hex:          "abc123",
		Flight:       "BAW123",
		Registration: "G-ABCD",
		Lat:          54.55,
		Lon:          9.99,
		AltBaro:      32000.0,
		GroundSpeed:  450,
		NavHeading:   90,
		Seen:         5,
	}

	sighting := NewSighting(53.55, 9.99, rec, now)
	wantLastSeen := now.Add(-5 * time.Second)
	if !sighting.LastSeen.Equal(wantLastSeen) {
		t.Fatalf("LastSeen = %v, want %v", sighting.LastSeen, wantLastSeen)
	}
	if sighting.LastFlightNo != FlightUnknown {
		t.Fatalf("LastFlightNo = %q, want %q", sighting.LastFlightNo, FlightUnknown)
	}

	sighting.LastFlightNo = "BAW123"
	sighting.Distance = 111
	sighting.TypeDesc = "Boeing 737-800"
	formatted := sighting.SightingToString()
	for _, substr := range []string{"BAW123", "111 km", "32000", "450", "90", "Boeing 737-800", "G-ABCD"} {
		if !strings.Contains(formatted, substr) {
			t.Errorf("SightingToString() = %q, expected to contain %q", formatted, substr)
		}
	}
}
