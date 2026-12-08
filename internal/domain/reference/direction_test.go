package reference

import "testing"

func TestGetDirection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		origLat  float64
		origLon  float64
		destLat  float64
		destLon  float64
		expected Direction
	}{
		{
			name:     "Due North",
			origLat:  0,
			origLon:  0,
			destLat:  10,
			destLon:  0,
			expected: dirN,
		},
		{
			name:     "Due East",
			origLat:  0,
			origLon:  0,
			destLat:  0,
			destLon:  10,
			expected: dirE,
		},
		{
			name:     "Due South",
			origLat:  10,
			origLon:  0,
			destLat:  0,
			destLon:  0,
			expected: dirS,
		},
		{
			name:     "Due West",
			origLat:  0,
			origLon:  10,
			destLat:  0,
			destLon:  0,
			expected: dirW,
		},
		{
			name:     "New York to London (northeast by east)",
			origLat:  40.7128,
			origLon:  -74.0060,
			destLat:  51.5074,
			destLon:  -0.1278,
			expected: dirNEbE,
		},
		{
			name:     "London to New York (west-northwest)",
			origLat:  51.5074,
			origLon:  -0.1278,
			destLat:  40.7128,
			destLon:  -74.0060,
			expected: dirWNW,
		},
		{
			name:     "Sydney to Tokyo (north by west)",
			origLat:  -33.8688,
			origLon:  151.2093,
			destLat:  35.6895,
			destLon:  139.6917,
			expected: dirNbW,
		},
		{
			name:     "Auckland to Honolulu crossing date line (northeast by north)",
			origLat:  -36.8485,
			origLon:  174.7633,
			destLat:  21.3069,
			destLon:  -157.8583,
			expected: dirNEbN,
		},
		{
			name:     "Quito to Nairobi (east)",
			origLat:  -0.1807,
			origLon:  -78.4678,
			destLat:  -1.2921,
			destLon:  36.8219,
			expected: dirE,
		},
		{
			name:     "South Pole to North Pole (north)",
			origLat:  -90.0,
			origLon:  0.0,
			destLat:  90.0,
			destLon:  0.0,
			expected: dirN,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := GetDirection(tc.origLat, tc.origLon, tc.destLat, tc.destLon)
			if got != tc.expected {
				t.Errorf("GetDirection() = %q, want %q", got, tc.expected)
			}
		})
	}
}
