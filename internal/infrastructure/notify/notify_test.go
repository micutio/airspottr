//nolint:exhaustruct_v5
package notify

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	obs "github.com/micutio/airspottr/internal/domain/observation"
	ref "github.com/micutio/airspottr/internal/domain/reference"
)

var errDbusUnavailable = errors.New("dbus unavailable")

type recordedNotification struct {
	title string
	body  string
}

func TestEmitRarityNotificationsOriginDestination(t *testing.T) {
	t.Parallel()

	route := *ref.GetDefaultFlightrouteRecord()
	route.Origin.Airport = "London Heathrow Airport"
	route.Destination.Airport = "John F Kennedy International Airport"

	tests := []struct {
		name           string
		rarities       obs.RarityFlag
		toggles        obs.RarityNotifyToggles
		wantCount      int
		wantTitle      string
		wantBodySubstr string
	}{
		{
			name:      "rare origin only",
			rarities:  obs.RareOrigin,
			toggles:   obs.RarityNotifyToggles{Origin: true, Destination: true},
			wantCount: 1,
			wantTitle: "Rare Origin: London Heathrow Airport",
		},
		{
			name:      "rare destination only",
			rarities:  obs.RareDestination,
			toggles:   obs.RarityNotifyToggles{Origin: true, Destination: true},
			wantCount: 1,
			wantTitle: "Rare Destination: John F Kennedy International Airport",
		},
		{
			name:           "rare origin and destination",
			rarities:       obs.RareOrigin | obs.RareDestination,
			toggles:        obs.RarityNotifyToggles{Origin: true, Destination: true},
			wantCount:      1,
			wantTitle:      "Rare Origin and Destination",
			wantBodySubstr: "London Heathrow Airport -> John F Kennedy International Airport",
		},
		{
			name:      "disabled toggle suppresses notification",
			rarities:  obs.RareOrigin,
			toggles:   obs.RarityNotifyToggles{Origin: false, Destination: true},
			wantCount: 0,
		},
		{
			name:      "no rarity skipped",
			rarities:  obs.NoRarity,
			toggles:   DefaultRarityNotifyToggles(),
			wantCount: 0,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var recorded []recordedNotification
			var out bytes.Buffer
			notifier := NewBeeepNotifierWithFunc(&out, func(title, message string, _ any) error {
				recorded = append(recorded, recordedNotification{title: title, body: message})
				return nil
			})

			sighting := obs.AircraftSighting{
				Rarities:     testCase.rarities,
				LastFlightNo: "BAW123",
				Registration: "G-ABCD",
				Distance:     42,
				Direction:    ref.Direction("N"),
				Flightroute:  route,
			}

			notifier.EmitRarityNotifications([]obs.AircraftSighting{sighting}, testCase.toggles)

			if len(recorded) != testCase.wantCount {
				t.Fatalf("notification count = %d, want %d (%+v)", len(recorded), testCase.wantCount, recorded)
			}
			if testCase.wantCount == 0 {
				return
			}
			if recorded[0].title != testCase.wantTitle {
				t.Fatalf("title = %q, want %q", recorded[0].title, testCase.wantTitle)
			}
			if testCase.wantBodySubstr != "" && !strings.Contains(recorded[0].body, testCase.wantBodySubstr) {
				t.Fatalf("body = %q, want substring %q", recorded[0].body, testCase.wantBodySubstr)
			}
			if !strings.Contains(out.String(), testCase.wantTitle) {
				t.Fatalf("console output %q missing title %q", out.String(), testCase.wantTitle)
			}
		})
	}
}

func TestEmitRarityNotificationsTocCombinations(t *testing.T) {
	t.Parallel()

	allOn := DefaultRarityNotifyToggles()
	tests := []struct {
		name      string
		rarities  obs.RarityFlag
		wantTitle string
	}{
		{name: "type only", rarities: obs.RareType, wantTitle: "Rare Type: A388"},
		{name: "operator only", rarities: obs.RareOperator, wantTitle: "Rare Operator: Emirates"},
		{name: "country only", rarities: obs.RareCountry, wantTitle: "Rare Country: UAE"},
		{name: "type and operator", rarities: obs.RareType | obs.RareOperator, wantTitle: "Rare Type & Operator: A388"},
		{name: "type and country", rarities: obs.RareType | obs.RareCountry, wantTitle: "Rare Type & Country: A388"},
		{
			name:      "operator and country",
			rarities:  obs.RareOperator | obs.RareCountry,
			wantTitle: "Rare Country & Operator: UAE",
		},
		{
			name:      "trifecta",
			rarities:  obs.RareType | obs.RareOperator | obs.RareCountry,
			wantTitle: "TRIFECTA: A388, UAE",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var recorded []recordedNotification
			notifier := NewBeeepNotifierWithFunc(nil, func(title, message string, _ any) error {
				recorded = append(recorded, recordedNotification{title: title, body: message})
				return nil
			})

			sighting := obs.AircraftSighting{
				Rarities:     testCase.rarities,
				LastFlightNo: "UAE1",
				Registration: "A6-EEU",
				TypeShort:    "A388",
				TypeDesc:     "Airbus A380-800",
				Operator:     "Emirates",
				Country:      "UAE",
				Distance:     15,
				Direction:    ref.Direction("north"),
			}

			notifier.EmitRarityNotifications([]obs.AircraftSighting{sighting}, allOn)

			if len(recorded) != 1 {
				t.Fatalf("expected 1 notification, got %d", len(recorded))
			}
			if recorded[0].title != testCase.wantTitle {
				t.Fatalf("title = %q, want %q", recorded[0].title, testCase.wantTitle)
			}
		})
	}
}

func TestEmitRarityNotificationsLogsDeliveryWarning(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	notifier := NewBeeepNotifierWithFunc(&out, func(_, _ string, _ any) error {
		return errDbusUnavailable
	})

	sighting := obs.AircraftSighting{
		Rarities:     obs.RareType,
		LastFlightNo: "BAW123",
		TypeDesc:     "Airbus A319",
	}

	notifier.EmitRarityNotifications([]obs.AircraftSighting{sighting}, notifier.DefaultRarityNotifyToggles())

	if !strings.Contains(out.String(), "warning: desktop notification failed: dbus unavailable") {
		t.Fatalf("expected failure warning in console output, got %q", out.String())
	}
}
