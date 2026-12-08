package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/spf13/pflag"

	srv "github.com/micutio/airspottr/internal/application/services"
	"github.com/micutio/airspottr/internal/infrastructure/adsb"
	"github.com/micutio/airspottr/internal/infrastructure/data"
	noti "github.com/micutio/airspottr/internal/infrastructure/notify"
	pers "github.com/micutio/airspottr/internal/infrastructure/persistence"
	"github.com/micutio/airspottr/tickerapp"
	"github.com/micutio/airspottr/tuiapp"
)

const (
	// thisAppName is the name of this application as shown on notifications.
	thisAppName = "airspottr"

	minRadiusNM      = 1
	maxRadiusNM      = 250
	expectedLatLonEl = 2
)

var (
	errInvalidRadius = errors.New("invalid radius, must be between 1 and 250 NM")
	errInvalidLatLon = errors.New("invalid latlon, must provide exactly two values")
)

type cliConfig struct {
	useTicker bool
	options   adsb.RequestOptions
}

type buildConfig struct {
	statePath string
	logPath   string
	stdout    io.Writer
	stderr    io.Writer
}

func defaultBuildConfig() buildConfig {
	return buildConfig{
		statePath: pers.StateFilePath(),
		logPath:   "./airspottr.log",
		stdout:    os.Stdout,
		stderr:    os.Stderr,
	}
}

func parseConfig(args []string) (cliConfig, error) {
	predefinedLocations := map[string][]float64{
		"hamburg":   {53.5511, 9.9937},
		"new-york":  {40.7128, -74.0060},
		"singapore": {1.3521, 103.8198},
	}

	var argIsUseTicker bool
	var argLatLon []float64
	var argRadius int
	var argLocation string

	flagSet := pflag.NewFlagSet(thisAppName, pflag.ContinueOnError)
	flagSet.SetOutput(io.Discard)
	setupCommandLineFlags(flagSet, &argIsUseTicker, &argLatLon, &argRadius, &argLocation)
	if err := flagSet.Parse(args); err != nil {
		return cliConfig{}, fmt.Errorf("parse flags: %w", err)
	}

	if val, ok := predefinedLocations[argLocation]; ok {
		argLatLon = val
	}

	if len(argLatLon) != expectedLatLonEl {
		return cliConfig{}, fmt.Errorf("%w: got %d", errInvalidLatLon, len(argLatLon))
	}

	if argRadius < minRadiusNM || argRadius > maxRadiusNM {
		return cliConfig{}, fmt.Errorf("%w: got %d", errInvalidRadius, argRadius)
	}

	return cliConfig{
		useTicker: argIsUseTicker,
		options: adsb.RequestOptions{
			Lat:    argLatLon[0],
			Lon:    argLatLon[1],
			Radius: argRadius,
		},
	}, nil
}

func main() {
	cfg, err := parseConfig(os.Args[1:])
	if err != nil {
		panic(err)
	}

	bCfg := defaultBuildConfig()
	if cfg.useTicker {
		app, buildErr := buildTickerApp(thisAppName, cfg.options, bCfg)
		if buildErr != nil {
			panic(buildErr)
		}
		tickerapp.RunWithDependencies(app)
		return
	}

	app, buildErr := buildTUIApp(thisAppName, cfg.options, bCfg)
	if buildErr != nil {
		panic(buildErr)
	}
	tuiapp.RunWithDependencies(app)
}

func buildCoreServices(
	options adsb.RequestOptions,
	statePath string,
	errOut io.Writer,
) (*adsb.AircraftRequest, *adsb.FlightrouteRequest, *srv.Dashboard, error) {
	appState, appStateErr := pers.LoadState(statePath)
	if appStateErr != nil {
		return nil, nil, nil, fmt.Errorf("load app state: %w", appStateErr)
	}

	aircraftReq, aircraftErr := adsb.NewAircraftRequest(options, errOut)
	if aircraftErr != nil {
		return nil, nil, nil, fmt.Errorf("new aircraft request: %w", aircraftErr)
	}
	flightrouteReq, flightrouteErr := adsb.NewFlightrouteRequest(errOut)
	if flightrouteErr != nil {
		return nil, nil, nil, fmt.Errorf("new flight route request: %w", flightrouteErr)
	}

	classifier, classifierErr := data.NewClassifier(errOut)
	if classifierErr != nil {
		return nil, nil, nil, fmt.Errorf("load reference data: %w", classifierErr)
	}

	dashboard := srv.NewDashboard(options.Lat, options.Lon, options.Radius, classifier, errOut)
	if currentState, ok := pers.StateForLocation(appState, options.Lat, options.Lon); ok {
		if loadErr := dashboard.RestoreState(&currentState); loadErr != nil {
			return nil, nil, nil, fmt.Errorf("restore dashboard state: %w", loadErr)
		}
	}

	return aircraftReq, flightrouteReq, dashboard, nil
}

func buildTickerApp(appName string, options adsb.RequestOptions, cfg buildConfig) (tickerapp.Dependencies, error) {
	stdout := cfg.stdout
	if stdout == nil {
		stdout = io.Discard
	}
	stderr := cfg.stderr
	if stderr == nil {
		stderr = io.Discard
	}
	aircraftReq, flightrouteReq, dashboard, err := buildCoreServices(options, cfg.statePath, stderr)
	if err != nil {
		return tickerapp.Dependencies{}, err
	}

	desktopNotify := noti.NewBeeepNotifier(appName, stdout)
	dashboard.ConfigureRefresh(desktopNotify, flightrouteReq.GetFlightroutes)
	return tickerapp.Dependencies{
		AppName:            appName,
		Options:            options,
		Logger:             slog.New(slog.NewTextHandler(stderr, nil)),
		AircraftRequest:    aircraftReq,
		FlightrouteRequest: flightrouteReq,
		Dashboard:          dashboard,
		Notify:             desktopNotify,
		SummaryNotify:      srv.NewStdoutNotifier(stdout),
		Done:               make(chan bool),
		Stdout:             stdout,
		Stderr:             stderr,
		StatePath:          cfg.statePath,
		UpdateInterval:     adsb.AircraftUpdateInterval,
		SummaryInterval:    adsb.SummaryInterval,
	}, nil
}

func buildTUIApp(appName string, options adsb.RequestOptions, cfg buildConfig) (tuiapp.Dependencies, error) {
	errLogFile, err := os.OpenFile(cfg.logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return tuiapp.Dependencies{}, fmt.Errorf("open log file: %w", err)
	}
	aircraftReq, flightrouteReq, dashboard, err := buildCoreServices(options, cfg.statePath, errLogFile)
	if err != nil {
		_ = errLogFile.Close()
		return tuiapp.Dependencies{}, err
	}

	return tuiapp.Dependencies{
		AppName:             appName,
		AircraftSource:      aircraftReq,
		FlightRouteSource:   flightrouteReq,
		Dashboard:           dashboard,
		NotificationService: noti.NewBeeepNotifier(appName, io.Discard),
		RequestOptions:      options,
		ErrorLog:            errLogFile,
	}, nil
}

func setupCommandLineFlags(
	flagSet *pflag.FlagSet,
	argIsUseTicker *bool,
	argLatLon *[]float64,
	argRadius *int,
	argLocation *string,
) {
	// Whether to launch the Ticker or TUI app.
	flagSet.BoolVarP(
		argIsUseTicker,
		"ticker",
		"t",
		false,
		"print plane spotting information on the command line without TUI")
	flagSet.Lookup("ticker").NoOptDefVal = "true"

	flagSet.Float64SliceVarP(
		argLatLon,
		"latlon",
		"l",
		[]float64{0, 0},
		"define the location where to spot planes")

	flagSet.IntVarP(
		argRadius,
		"radius",
		"r",
		maxRadiusNM,
		"define the radius to search around the location in NM [0-250]",
	)

	flagSet.StringVarP(
		argLocation,
		"location",
		"L",
		"",
		"define a predefined location, e.g. hamburg, new-york, singapore",
	)
}
