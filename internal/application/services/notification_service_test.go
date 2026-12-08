//nolint:exhaustruct_v5
package services

import (
	"bytes"
	"io"
	"strings"
	"testing"

	obs "github.com/micutio/airspottr/internal/domain/observation"
)

func TestStdoutNotifierPrintSummary(t *testing.T) {
	t.Parallel()

	dashboard := NewDashboard(53.55, 9.99, 250, nil, io.Discard)
	dashboard.SeenType["Airbus A320"] = 2
	dashboard.SeenType["Boeing 737-800"] = 5
	dashboard.SeenOperator["Lufthansa"] = 3
	dashboard.SeenCountry["GERMANY"] = 4
	dashboard.Fastest = obs.AircraftSighting{
		LastFlightNo: "DLH123",
		Registration: "D-ABCD",
		TypeDesc:     "Airbus A320",
		Distance:     25,
		LastRecord:   obs.AircraftRecord{GroundSpeed: 520, AltBaro: 36000.0},
	}
	dashboard.Highest = obs.AircraftSighting{
		LastFlightNo: "BAW456",
		Registration: "G-EFGH",
		TypeDesc:     "Boeing 737-800",
		Distance:     40,
		LastRecord:   obs.AircraftRecord{GroundSpeed: 480, AltBaro: 41000.0},
	}

	var buf bytes.Buffer
	notifier := NewStdoutNotifier(&buf)
	notifier.PrintSummary(dashboard)

	output := buf.String()
	for _, want := range []string{
		"=== Summary ===",
		"Airbus A320",
		"Boeing 737-800",
		"Lufthansa",
		"GERMANY",
		"Fastest Aircraft:",
		"DLH123",
		"Highest Aircraft:",
		"BAW456",
		"=== End Summary ===",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("PrintSummary output missing %q:\n%s", want, output)
		}
	}
}

func TestStdoutNotifierNilWriterDoesNotPanic(t *testing.T) {
	t.Parallel()

	dashboard := NewDashboard(53.55, 9.99, 250, nil, nil)
	notifier := NewStdoutNotifier(nil)
	notifier.PrintSummary(dashboard)
}
