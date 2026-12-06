package services

import (
	"errors"
	"io"
	"log/slog"
	"time"

	obs "github.com/micutio/airspottr/internal/domain/observation"
	ref "github.com/micutio/airspottr/internal/domain/reference"
)

// Errors used by the Dashboard.
var (
	errCoordMismatch = errors.New("state coordinate mismatch")
)

// noopClassifier is the fallback when no Dashboard is initialised without
// a classifier. This makes dashboard more ergonomic for testing.
type noopClassifier struct{}

func (noopClassifier) AircraftMake(string) (string, bool)           { return "", false }
func (noopClassifier) OperatorByIcao(string) (string, string, bool) { return "", "", false }
func (noopClassifier) OperatorByMil(string) (string, bool)          { return "", false }
func (noopClassifier) CountryByHex(string) (string, bool)           { return "", false }
func (noopClassifier) CountryByRegistration(string) (string, bool)  { return "", false }

// Dashboard coordinates aircraft observation evaluation, route lookups, and notifications.
type Dashboard struct {
	obs.State

	currentSightings  []obs.AircraftSighting // volatile cache of recent sightings
	classifier        obs.Classifier
	notifier          NotificationService
	flightRouteLookup func([]string) map[string]ref.FlightrouteRecord // flightroute cache
	ErrOut            *slog.Logger
}

func NewDashboard(lat, lon float64,
	radius int,
	classifier obs.Classifier,
	stderr io.Writer,
) *Dashboard {
	if classifier == nil {
		classifier = noopClassifier{}
	}
	if stderr == nil {
		stderr = io.Discard
	}
	logger := slog.New(slog.NewTextHandler(stderr, nil))
	dashboard := Dashboard{
		State:             obs.NewState(ref.NewCoordinates(lat, lon), radius),
		currentSightings:  []obs.AircraftSighting{},
		classifier:        classifier,
		notifier:          nil,
		flightRouteLookup: nil,
		ErrOut:            logger,
	}

	dashboard.ErrOut.Info("Dashboard init")

	return &dashboard
}

// ConfigureRefresh wires optional notification and flight-route lookup callbacks for RefreshBatch.
func (db *Dashboard) ConfigureRefresh(
	notifier NotificationService,
	flightRouteLookup func([]string) map[string]ref.FlightrouteRecord,
) {
	db.notifier = notifier
	db.flightRouteLookup = flightRouteLookup
}

// RefreshBatch evaluates a batch of aircraft records,
// i.e.: classify type, operator and country,
// and resolves missing routes.
// After that, notifications are sent out in case any rare items of the
// following categories have been detected:
// - type
// - operator
// - country
// - origin airport
// - destination airport.
func (db *Dashboard) RefreshBatch(
	records []obs.AircraftRecord,
	toggles obs.RarityNotifyToggles,
) []obs.AircraftSighting {
	db.ProcessAircraftRecords(records)
	if db.flightRouteLookup != nil {
		callsignsWithoutRoute := GetCallsignsRequiringRoutes(db.currentSightings)
		if len(callsignsWithoutRoute) > 0 {
			routes := db.flightRouteLookup(callsignsWithoutRoute)
			if len(routes) > 0 {
				db.AssignFlightRoutes(routes)
			}
		}
	}
	if db.notifier != nil {
		db.notifier.EmitRarityNotifications(db.currentSightings, toggles)
	}
	return db.currentSightings
}

//////////////////////////////////////////////////////////////////////////////
/// Processing of all aircraft: civilian, military, government, private.    //
//////////////////////////////////////////////////////////////////////////////

// ProcessAircraftRecords implements the interfaces.SpottingService method.
func (db *Dashboard) ProcessAircraftRecords(aircraftRecords []obs.AircraftRecord) {
	db.currentSightings = obs.EvaluateBatch(&db.State, aircraftRecords, db.classifier, time.Now())
}

// GetCurrentSightings implements the interfaces.SpottingService method.
func (db *Dashboard) GetCurrentSightings() []obs.AircraftSighting {
	return db.currentSightings
}

// GetFastest implements the interfaces.SpottingService method.
func (db *Dashboard) GetFastest() obs.AircraftSighting {
	return db.Fastest
}

// GetHighest implements the interfaces.SpottingService method.
func (db *Dashboard) GetHighest() obs.AircraftSighting {
	return db.Highest
}

// GetCallsignsRequiringRoutes attempts to assign route information to all
// sightings.
// It returns a list of callsigns without known routes, to allow querying
// online for these cases.
func GetCallsignsRequiringRoutes(currentSightings []obs.AircraftSighting) []string {
	emptyFlightroute := ref.FlightrouteRecord{} //nolint:exhaustruct_v5 // zero-value check
	var callsignsWithoutRoute []string
	for _, sighting := range currentSightings {
		if sighting.LastFlightNo == obs.FlightUnknown {
			// Can't get Flight routes for unknown Flight.
			continue
		}

		if sighting.Flightroute != emptyFlightroute {
			// A Flight route is already set.
			continue
		}

		// No routes found, record this callsign to request route from adsbdb
		callsignsWithoutRoute = append(callsignsWithoutRoute, sighting.LastFlightNo)
	}
	return callsignsWithoutRoute
}

// AssignFlightRoutes assigns the given Flight routes to all flights matching the callsign.
func (db *Dashboard) AssignFlightRoutes(flightRouteRecords map[string]ref.FlightrouteRecord) {
	db.assignFlightRoutes(flightRouteRecords)
}

// AssignFlightRoutesAndNotify assigns flight routes and emits notifications for newly
// discovered rare origin or destination airports according to toggles.
func (db *Dashboard) AssignFlightRoutesAndNotify(
	flightRouteRecords map[string]ref.FlightrouteRecord,
	toggles obs.RarityNotifyToggles,
) {
	updatedSightings := db.assignFlightRoutes(flightRouteRecords)
	if db.notifier == nil || len(updatedSightings) == 0 {
		return
	}
	odToggles := obs.RarityNotifyToggles{
		Type:        false,
		Operator:    false,
		Country:     false,
		Origin:      toggles.Origin,
		Destination: toggles.Destination,
	}
	db.notifier.EmitRarityNotifications(updatedSightings, odToggles)
}

func (db *Dashboard) assignFlightRoutes(
	flightRouteRecords map[string]ref.FlightrouteRecord,
) []obs.AircraftSighting {
	emptyFlightroute := ref.FlightrouteRecord{} //nolint:exhaustruct_v5 // zero-value check
	var updatedSightings []obs.AircraftSighting
	for idx := range db.currentSightings {
		sighting := &db.currentSightings[idx]
		if sighting.LastFlightNo == obs.FlightUnknown || sighting.Flightroute != emptyFlightroute {
			continue
		}

		flightroute, ok := flightRouteRecords[sighting.LastFlightNo]
		if !ok || flightroute == emptyFlightroute {
			continue
		}

		obs.EvaluateFlightroute(&db.State, flightroute, sighting)
		sighting.Flightroute = flightroute
		if hex := sighting.LastRecord.Hex; hex != "" {
			if _, exists := db.Sightings[hex]; exists {
				db.Sightings[hex] = *sighting
			}
		}
		updatedSightings = append(updatedSightings, *sighting)
	}

	for hex, sighting := range db.Sightings {
		if sighting.LastFlightNo == obs.FlightUnknown || sighting.Flightroute != emptyFlightroute {
			continue
		}

		flightroute, ok := flightRouteRecords[sighting.LastFlightNo]
		if !ok || flightroute == emptyFlightroute {
			continue
		}

		obs.EvaluateFlightroute(&db.State, flightroute, &sighting)
		sighting.Flightroute = flightroute
		db.Sightings[hex] = sighting
		updatedSightings = append(updatedSightings, sighting)
	}
	return updatedSightings
}

func (db *Dashboard) SaveState(
	pendingCallsigns []string,
) *PersistentState {
	db.State.EnsureInitialized()

	dashboardState := DashboardState{
		Lat:                   db.Observer.Latitude,
		Lon:                   db.Observer.Longitude,
		Fastest:               db.Fastest,
		Highest:               db.Highest,
		AircraftSightings:     db.Sightings,
		TotalTypeCount:        db.SightedTypes,
		TotalOperatorCount:    db.SightedOperators,
		TotalCountryCount:     db.SightedCountries,
		TotalOriginCount:      db.SightedOrigins,
		TotalDestinationCount: db.SightedDestinations,
		SeenTypeCount:         db.SeenType,
		SeenOperatorCount:     db.SeenOperator,
		SeenCountryCount:      db.SeenCountry,
		SeenOriginCount:       db.SeenOrigin,
		SeenDestinationCount:  db.SeenDestination,
	}
	locationKey := ref.LocationKey(db.Observer.Latitude, db.Observer.Longitude)

	return &PersistentState{
		FlightrouteRepoState: FlightrouteRepoState{
			PendingCallsigns: append([]string(nil), pendingCallsigns...),
		},
		LocationStates: map[string]DashboardState{locationKey: dashboardState},
	}
}

func (db *Dashboard) RestoreState(state *DashboardState) error {
	if state == nil {
		return nil
	}
	if ref.LocationKey(state.Lat, state.Lon) != ref.LocationKey(db.Observer.Latitude, db.Observer.Longitude) {
		return errCoordMismatch
	}

	db.State = obs.State{
		Observer:            db.Observer,
		Radius:              db.Radius,
		Sightings:           state.AircraftSightings,
		SeenType:            state.SeenTypeCount,
		SeenOperator:        state.SeenOperatorCount,
		SeenCountry:         state.SeenCountryCount,
		SeenOrigin:          state.SeenOriginCount,
		SeenDestination:     state.SeenDestinationCount,
		SightedTypes:        state.TotalTypeCount,
		SightedOperators:    state.TotalOperatorCount,
		SightedCountries:    state.TotalCountryCount,
		SightedOrigins:      state.TotalOriginCount,
		SightedDestinations: state.TotalDestinationCount,
		Fastest:             state.Fastest,
		Highest:             state.Highest,
	}
	db.State.EnsureInitialized()

	return nil
}
