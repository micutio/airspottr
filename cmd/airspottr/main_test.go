package main

import (
	"errors"
	"io"
	"path/filepath"
	"testing"

	"github.com/micutio/airspottr/internal/infrastructure/adsb"
)

func TestParseConfigValid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		args     []string
		wantTick bool
		wantOpts adsb.RequestOptions
	}{
		{
			name:     "defaults",
			args:     nil,
			wantTick: false,
			wantOpts: adsb.RequestOptions{Lat: 0, Lon: 0, Radius: 250},
		},
		{
			name:     "predefined location with ticker flag",
			args:     []string{"--ticker", "--location", "hamburg", "--radius", "120"},
			wantTick: true,
			wantOpts: adsb.RequestOptions{Lat: 53.5511, Lon: 9.9937, Radius: 120},
		},
		{
			name:     "custom latlon coordinates",
			args:     []string{"-l", "1.3521,103.8198", "-r", "50"},
			wantTick: false,
			wantOpts: adsb.RequestOptions{Lat: 1.3521, Lon: 103.8198, Radius: 50},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseConfig(testCase.args)
			if err != nil {
				t.Fatalf("parseConfig(%v) unexpected error: %v", testCase.args, err)
			}
			if got.useTicker != testCase.wantTick {
				t.Fatalf("useTicker = %v, want %v", got.useTicker, testCase.wantTick)
			}
			if got.options != testCase.wantOpts {
				t.Fatalf("options = %+v, want %+v", got.options, testCase.wantOpts)
			}
		})
	}
}

func TestParseConfigInvalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		wantErr error
	}{
		{
			name:    "radius below minimum",
			args:    []string{"--radius", "0"},
			wantErr: errInvalidRadius,
		},
		{
			name:    "radius above maximum",
			args:    []string{"--radius", "251"},
			wantErr: errInvalidRadius,
		},
		{
			name:    "invalid latlon count",
			args:    []string{"--latlon", "53.55"},
			wantErr: errInvalidLatLon,
		},
		{
			name:    "unknown flag",
			args:    []string{"--does-not-exist"},
			wantErr: nil,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := parseConfig(testCase.args)
			if err == nil {
				t.Fatalf("parseConfig(%v) expected error, got nil", testCase.args)
			}
			if testCase.wantErr != nil && !errors.Is(err, testCase.wantErr) {
				t.Fatalf("parseConfig(%v) error = %v, want %v", testCase.args, err, testCase.wantErr)
			}
		})
	}
}

func TestBuildAppsWithDifferentLocations(t *testing.T) {
	t.Parallel()

	locations := []struct {
		name string
		lat  float64
		lon  float64
	}{
		{name: "hamburg", lat: 53.5511, lon: 9.9937},
		{name: "singapore", lat: 1.3521, lon: 103.8198},
		{name: "new-york", lat: 40.7128, lon: -74.0060},
	}

	for _, loc := range locations {
		t.Run(loc.name+"_ticker", func(t *testing.T) {
			t.Parallel()
			tmpDir := t.TempDir()
			cfg := buildConfig{
				statePath: filepath.Join(tmpDir, "state.json"),
				logPath:   filepath.Join(tmpDir, "airspottr.log"),
				stdout:    io.Discard,
				stderr:    io.Discard,
			}
			options := adsb.RequestOptions{Lat: loc.lat, Lon: loc.lon, Radius: 250}
			deps, err := buildTickerApp("testapp", options, cfg)
			if err != nil {
				t.Fatalf("failed to build ticker app for %s: %v", loc.name, err)
			}

			if deps.Dashboard.Observer.Latitude != loc.lat || deps.Dashboard.Observer.Longitude != loc.lon {
				t.Fatalf("expected dashboard coords (%f,%f), got (%f,%f)",
					loc.lat, loc.lon, deps.Dashboard.Observer.Latitude, deps.Dashboard.Observer.Longitude)
			}
		})

		t.Run(loc.name+"_tui", func(t *testing.T) {
			t.Parallel()
			tmpDir := t.TempDir()
			cfg := buildConfig{
				statePath: filepath.Join(tmpDir, "state.json"),
				logPath:   filepath.Join(tmpDir, "airspottr.log"),
				stdout:    io.Discard,
				stderr:    io.Discard,
			}
			options := adsb.RequestOptions{Lat: loc.lat, Lon: loc.lon, Radius: 250}
			deps, err := buildTUIApp("testapp", options, cfg)
			if err != nil {
				t.Fatalf("failed to build TUI app for %s: %v", loc.name, err)
			}

			t.Cleanup(func() {
				if closer, ok := deps.ErrorLog.(io.Closer); ok {
					_ = closer.Close()
				}
			})

			if deps.Dashboard.Observer.Latitude != loc.lat || deps.Dashboard.Observer.Longitude != loc.lon {
				t.Fatalf("expected dashboard coords (%f,%f), got (%f,%f)",
					loc.lat, loc.lon, deps.Dashboard.Observer.Latitude, deps.Dashboard.Observer.Longitude)
			}
		})
	}
}
