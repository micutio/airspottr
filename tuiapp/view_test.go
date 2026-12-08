//nolint:exhaustruct_v5 // Don't enforce for bubbletea and test fixtures.
package tuiapp

import (
	"bytes"
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	srv "github.com/micutio/airspottr/internal/application/services"
	obs "github.com/micutio/airspottr/internal/domain/observation"
	"github.com/micutio/airspottr/internal/infrastructure/data"
)

func TestViewRendersMainPageAndGlobalStats(t *testing.T) {
	t.Parallel()

	classifier, err := data.NewClassifier(io.Discard)
	if err != nil {
		t.Fatalf("NewClassifier() error = %v", err)
	}
	dashboard := srv.NewDashboard(53.55, 9.99, 250, classifier, io.Discard)
	notifier := &stubNotifier{}
	appModel, err := NewModel(Dependencies{
		AppName:             "testapp",
		AircraftSource:      stubAircraftSource{},
		FlightRouteSource:   stubRouteSource{},
		Dashboard:           dashboard,
		NotificationService: notifier,
		ErrorLog:            io.Discard,
	})
	if err != nil {
		t.Fatalf("NewModel() error = %v", err)
	}

	appModel, _ = appModel.Update(tea.WindowSizeMsg{Width: 140, Height: 40})

	// Before any aircraft data arrives, the right panel displays awaiting data message.
	initialView := appModel.View()
	if !strings.Contains(initialView, "Awaiting") {
		t.Fatalf("expected awaiting data placeholder in initial view:\n%s", initialView)
	}
	if !strings.Contains(initialView, "switch to rarity view") {
		t.Fatalf("expected main page hotkey hints in initial view:\n%s", initialView)
	}

	// Send classified aircraft records and verify Highest/Fastest and table rows appear.
	appModel, _ = appModel.Update(AircraftResponseMsg{
		obs.AircraftRecord{
			Hex:          "4ca123",
			Flight:       "BAW123",
			IcaoType:     "B738",
			Registration: "G-ABCD",
			Lat:          53.6,
			Lon:          10.0,
			AltBaro:      36000.0,
			GroundSpeed:  460,
		},
	})
	populatedView := appModel.View()
	for _, want := range []string{"Highest", "Fastest", "BAW123", "G-ABCD"} {
		if !strings.Contains(populatedView, want) {
			t.Errorf("populated main view missing %q:\n%s", want, populatedView)
		}
	}

	// Exercise sorting hotkeys ([ , ] , r , 1..8) and table focus toggle (esc) without panicking.
	for _, r := range []rune{'[', ']', 'r', '2', '3'} {
		appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyEsc})
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// Switch to global stats view and navigate rarity panels with left/right.
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyRight})
	appModel, _ = appModel.Update(tea.KeyMsg{Type: tea.KeyLeft})

	statsView := appModel.View()
	if !strings.Contains(statsView, "switch to observation") {
		t.Fatalf("expected rarity page hotkey hints in global stats view:\n%s", statsView)
	}
}

func TestRunWithDependenciesLogsErrorOnMissingDeps(t *testing.T) {
	t.Parallel()

	var logBuf bytes.Buffer
	RunWithDependencies(Dependencies{ErrorLog: &logBuf})
	if !strings.Contains(logBuf.String(), ErrMissingDashboard.Error()) {
		t.Fatalf("expected missing dashboard log, got %q", logBuf.String())
	}
}
