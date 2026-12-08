// Package tickerapp launches the ticker application which writes out all updates to stdout and
// can be piped into other programs and processed further.
// This is in contrast to the TUI app, which works more like htop.
package tickerapp

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	srv "github.com/micutio/airspottr/internal/application/services"
	"github.com/micutio/airspottr/internal/infrastructure/adsb"
	noti "github.com/micutio/airspottr/internal/infrastructure/notify"
	pers "github.com/micutio/airspottr/internal/infrastructure/persistence"
)

// SummaryPrinter prints periodic summaries of dashboard statistics.
type SummaryPrinter interface {
	PrintSummary(dash *srv.Dashboard)
}

type Dependencies struct {
	AppName            string
	Options            adsb.RequestOptions
	Logger             *slog.Logger
	AircraftRequest    srv.AircraftDataSource
	FlightrouteRequest srv.FlightRouteDataSource
	Dashboard          *srv.Dashboard
	Notify             srv.NotificationService
	SummaryNotify      SummaryPrinter
	Done               chan bool
	Stdout             io.Writer
	Stderr             io.Writer
	StatePath          string
	UpdateInterval     time.Duration
	SummaryInterval    time.Duration
}

// TickerApp holds the state and dependencies for the ticker application.
type TickerApp struct {
	appName            string
	options            adsb.RequestOptions
	logger             *slog.Logger
	aircraftRequest    srv.AircraftDataSource
	flightrouteRequest srv.FlightRouteDataSource
	dashboard          *srv.Dashboard
	notify             srv.NotificationService
	summaryNotify      SummaryPrinter
	done               chan bool
	stopOnce           sync.Once
	wg                 sync.WaitGroup
	statePath          string
	updateInterval     time.Duration
	summaryInterval    time.Duration
}

func NewWithDependencies(deps Dependencies) *TickerApp {
	if deps.Logger == nil {
		errOut := deps.Stderr
		if errOut == nil {
			errOut = io.Discard
		}
		deps.Logger = slog.New(slog.NewTextHandler(errOut, nil))
	}
	if deps.Done == nil {
		deps.Done = make(chan bool)
	}
	if deps.StatePath == "" {
		deps.StatePath = pers.StateFilePath()
	}
	if deps.UpdateInterval <= 0 {
		deps.UpdateInterval = adsb.AircraftUpdateInterval
	}
	if deps.SummaryInterval <= 0 {
		deps.SummaryInterval = adsb.SummaryInterval
	}
	if deps.Dashboard != nil && deps.FlightrouteRequest != nil {
		deps.Dashboard.ConfigureRefresh(deps.Notify, deps.FlightrouteRequest.GetFlightroutes)
	}
	return &TickerApp{
		appName:            deps.AppName,
		options:            deps.Options,
		logger:             deps.Logger,
		aircraftRequest:    deps.AircraftRequest,
		flightrouteRequest: deps.FlightrouteRequest,
		dashboard:          deps.Dashboard,
		notify:             deps.Notify,
		summaryNotify:      deps.SummaryNotify,
		done:               deps.Done,
		stopOnce:           sync.Once{},
		wg:                 sync.WaitGroup{},
		statePath:          deps.StatePath,
		updateInterval:     deps.UpdateInterval,
		summaryInterval:    deps.SummaryInterval,
	}
}

func RunWithDependencies(deps Dependencies) {
	app := NewWithDependencies(deps)
	stdout := deps.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	_, _ = fmt.Fprintf(
		stdout,
		"%s launching at Lat: %.3f, Lon: %.3f\n",
		app.appName,
		deps.Options.Lat,
		deps.Options.Lon,
	)
	app.Start()
	app.waitForShutdown()
}

// Start begins the application's main event loop in a goroutine.
func (app *TickerApp) Start() {
	aircraftUpdateTicker := time.NewTicker(app.updateInterval)
	summaryTicker := time.NewTicker(app.summaryInterval)

	app.wg.Go(func() {
		defer aircraftUpdateTicker.Stop()
		defer summaryTicker.Stop()

		for {
			select {
			case <-aircraftUpdateTicker.C:
				if app.aircraftRequest == nil || app.dashboard == nil {
					continue
				}
				aircraftRecords := app.aircraftRequest.RequestAircraft()
				toggles := noti.DefaultRarityNotifyToggles()
				if app.notify != nil {
					toggles = app.notify.DefaultRarityNotifyToggles()
				}
				app.dashboard.RefreshBatch(aircraftRecords, toggles)
			case <-summaryTicker.C:
				if app.summaryNotify != nil && app.dashboard != nil {
					app.summaryNotify.PrintSummary(app.dashboard)
				}
			case <-app.done:
				app.logger.Info("Stopping HTTP GET request routine.")
				return
			}
		}
	})
}

// Stop signals the event loop to stop, waits for completion, and persists dashboard state.
func (app *TickerApp) Stop() {
	app.stopOnce.Do(func() {
		close(app.done)
		app.wg.Wait()
		if app.dashboard == nil {
			return
		}
		var pending []string
		if app.flightrouteRequest != nil {
			pending = app.flightrouteRequest.GetPendingCallsigns()
		}
		state := app.dashboard.SaveState(pending)
		if saveErr := pers.SaveState(app.statePath, state); saveErr != nil {
			app.logger.Error("failed to save persistent state", slog.Any("error", saveErr))
		}
	})
}

// waitForShutdown blocks until an interrupt or terminate signal is received.
func (app *TickerApp) waitForShutdown() {
	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, syscall.SIGINT, syscall.SIGTERM)
	<-sigc
	app.logger.Info("Shutdown signal received, stopping...")
	app.Stop()
}
