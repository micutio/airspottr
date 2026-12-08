//nolint:exhaustruct_v5
package persistence

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	srv "github.com/micutio/airspottr/internal/application/services"
	ref "github.com/micutio/airspottr/internal/domain/reference"
)

func TestSaveAndLoadMultipleLocations(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	statePath := filepath.Join(tmpDir, "airspottr_state.json")

	singaporeKey := ref.LocationKey(1.3521, 103.8198)
	state1 := &srv.PersistentState{
		LocationStates: map[string]srv.DashboardState{
			singaporeKey: {
				Lat:            1.3521,
				Lon:            103.8198,
				SeenTypeCount:  map[string]int{"A320": 5},
				TotalTypeCount: 1,
			},
		},
	}
	if saveErr := SaveState(statePath, state1); saveErr != nil {
		t.Fatal(saveErr)
	}

	loaded1, load1Err := LoadState(statePath)
	if load1Err != nil {
		t.Fatal(load1Err)
	}

	sin, okSin := StateForLocation(loaded1, 1.3521, 103.8198)
	if !okSin || sin.SeenTypeCount["A320"] != 5 {
		t.Fatalf("expected Singapore location state to be found, got ok=%v, state=%+v", okSin, sin)
	}

	// Unsaved location should not be found.
	if _, okHam := StateForLocation(loaded1, 53.5511, 9.9937); okHam {
		t.Fatal("expected Hamburg location state to not be found initially")
	}

	// Save Hamburg location to the same state file; Singapore must be preserved.
	hamburgKey := ref.LocationKey(53.5511, 9.9937)
	state2 := &srv.PersistentState{
		LocationStates: map[string]srv.DashboardState{
			hamburgKey: {
				Lat:            53.5511,
				Lon:            9.9937,
				SeenTypeCount:  map[string]int{"B738": 3},
				TotalTypeCount: 1,
			},
		},
	}
	if save2Err := SaveState(statePath, state2); save2Err != nil {
		t.Fatal(save2Err)
	}

	loaded2, load2Err := LoadState(statePath)
	if load2Err != nil {
		t.Fatal(load2Err)
	}

	sin2, okSin2 := StateForLocation(loaded2, 1.3521, 103.8198)
	if !okSin2 || sin2.SeenTypeCount["A320"] != 5 {
		t.Fatalf("expected SG state to remain intact after adding HAM, got ok=%v, state=%+v", okSin2, sin2)
	}
	ham2, okHam2 := StateForLocation(loaded2, 53.5511, 9.9937)
	if !okHam2 || ham2.SeenTypeCount["B738"] != 3 {
		t.Fatalf("expected Hamburg location state to be found, got ok=%v, state=%+v", okHam2, ham2)
	}

	if _, okNY := StateForLocation(loaded2, 40.7128, -74.0060); okNY {
		t.Fatal("expected New York location state to not be found")
	}

	diskBytes, diskByteErr := os.ReadFile(statePath)
	if diskByteErr != nil {
		t.Fatal(diskByteErr)
	}
	if strings.Contains(string(diskBytes), `"dashboard"`) {
		t.Fatalf("expected 'dashboard' key not to be in JSON, got: %s", string(diskBytes))
	}
}

func TestPersistenceEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("SaveState rejects nil state", func(t *testing.T) {
		t.Parallel()
		statePath := filepath.Join(t.TempDir(), "state.json")
		err := SaveState(statePath, nil)
		if !errors.Is(err, errNilState) {
			t.Fatalf("SaveState(nil) error = %v, want %v", err, errNilState)
		}
	})

	t.Run("LoadState on non-existent file returns empty state", func(t *testing.T) {
		t.Parallel()
		statePath := filepath.Join(t.TempDir(), "missing.json")
		state, err := LoadState(statePath)
		if err != nil {
			t.Fatalf("LoadState(missing) unexpected error: %v", err)
		}
		if _, ok := StateForLocation(state, 53.55, 9.99); ok {
			t.Fatal("expected no location state for missing file")
		}
	})

	t.Run("LoadState on malformed JSON returns error", func(t *testing.T) {
		t.Parallel()
		statePath := filepath.Join(t.TempDir(), "corrupt.json")
		if err := os.WriteFile(statePath, []byte("{not-json"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadState(statePath); err == nil {
			t.Fatal("expected error for malformed JSON, got nil")
		}
	})

	t.Run("StateFilePath returns non-empty path ending with state file name", func(t *testing.T) {
		t.Parallel()
		path := StateFilePath()
		if !strings.HasSuffix(path, stateFileName) {
			t.Fatalf("StateFilePath() = %q, want suffix %q", path, stateFileName)
		}
	})
}
