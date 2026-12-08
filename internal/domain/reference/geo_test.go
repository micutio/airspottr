package reference

import (
	"errors"
	"math"
	"testing"
)

const coordEpsilon = 1e-7 // Precision for lat,lon comparisons, down to metre accuracy

func areFloat64Equal(a, b float64) bool {
	return math.Abs(a-b) < coordEpsilon
}

func TestHaversineDistance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		p     Coordinates
		q     Coordinates
		outKm float64
	}{
		{
			name:  "Rio de Janeiro to Bangkok",
			p:     NewCoordinates(22.55, 43.12),
			q:     NewCoordinates(13.45, 100.28),
			outKm: 6094.544408786774,
		},
		{
			name:  "Port Louis to Padang",
			p:     NewCoordinates(20.10, 57.30),
			q:     NewCoordinates(0.57, 100.21),
			outKm: 5145.525771394785,
		},
		{
			name:  "Oxford to Vatican City",
			p:     NewCoordinates(51.45, 1.15),
			q:     NewCoordinates(41.54, 12.27),
			outKm: 1389.1793118293067,
		},
		{
			name:  "Windhoek to Rotterdam",
			p:     NewCoordinates(22.34, 17.05),
			q:     NewCoordinates(51.56, 4.29),
			outKm: 3429.89310043882,
		},
		{
			name:  "Esperanza to Luanda",
			p:     NewCoordinates(63.24, 56.59),
			q:     NewCoordinates(8.50, 13.14),
			outKm: 6996.18595539861,
		},
		{
			name:  "North Pole to Paris",
			p:     NewCoordinates(90.00, 0.00),
			q:     NewCoordinates(48.51, 2.21),
			outKm: 4613.477506482742,
		},
		{
			name:  "Turin to Kuala Lumpur",
			p:     NewCoordinates(45.04, 7.42),
			q:     NewCoordinates(3.09, 101.42),
			outKm: 10078.111954385415,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			dist := Distance(testCase.p, testCase.q)
			kilometers := dist.Kilometers()

			if !areFloat64Equal(testCase.outKm, kilometers) {
				t.Errorf("Distance(%v, %v).Kilometers() = %v, want %v",
					testCase.p, testCase.q, kilometers, testCase.outKm)
			}
			if dist.Miles() <= 0 || dist.NauticalMiles() <= 0 {
				t.Errorf("expected positive Miles/NauticalMiles, got mi=%v nm=%v", dist.Miles(), dist.NauticalMiles())
			}
			if dist.Miles() >= kilometers || dist.NauticalMiles() >= dist.Miles() {
				t.Errorf("unexpected unit ordering: km=%v mi=%v nm=%v", kilometers, dist.Miles(), dist.NauticalMiles())
			}
		})
	}
}

func TestCoordinatesValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		lat     float64
		lon     float64
		wantErr error
	}{
		{name: "valid hamburg", lat: 53.55, lon: 9.99, wantErr: nil},
		{name: "boundary min", lat: -90, lon: -180, wantErr: nil},
		{name: "boundary max", lat: 90, lon: 180, wantErr: nil},
		{name: "latitude too high", lat: 91, lon: 0, wantErr: ErrLatitudeOutOfRange},
		{name: "latitude too low", lat: -90.1, lon: 0, wantErr: ErrLatitudeOutOfRange},
		{name: "longitude too high", lat: 0, lon: 181, wantErr: ErrLongitudeOutOfRange},
		{name: "longitude too low", lat: 0, lon: -180.1, wantErr: ErrLongitudeOutOfRange},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			coord, err := ParseCoordinates(testCase.lat, testCase.lon)
			if testCase.wantErr != nil {
				if !errors.Is(err, testCase.wantErr) {
					t.Fatalf("ParseCoordinates(%v, %v) error = %v, want %v",
						testCase.lat, testCase.lon, err, testCase.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseCoordinates(%v, %v) unexpected error: %v", testCase.lat, testCase.lon, err)
			}
			if validateErr := coord.Validate(); validateErr != nil {
				t.Fatalf("Validate() rejected valid coordinates: %v", validateErr)
			}
		})
	}
}

func TestLocationKeyRounding(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lat  float64
		lon  float64
		want string
	}{
		{name: "exact 4 decimals", lat: 53.5511, lon: 9.9937, want: "53.5511,9.9937"},
		{name: "rounds to 4 decimals", lat: 53.55114, lon: 9.99366, want: "53.5511,9.9937"},
		{name: "negative coordinates", lat: -33.86884, lon: -74.00604, want: "-33.8688,-74.0060"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := LocationKey(tc.lat, tc.lon); got != tc.want {
				t.Fatalf("LocationKey(%v, %v) = %q, want %q", tc.lat, tc.lon, got, tc.want)
			}
		})
	}
}
