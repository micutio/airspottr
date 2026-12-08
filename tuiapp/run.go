package tuiapp

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	srv "github.com/micutio/airspottr/internal/application/services"
	"github.com/micutio/airspottr/internal/infrastructure/adsb"
	noti "github.com/micutio/airspottr/internal/infrastructure/notify"
	pers "github.com/micutio/airspottr/internal/infrastructure/persistence"
)

var (
	// ErrMissingDashboard is returned when NewModel is called without a Dashboard.
	ErrMissingDashboard = errors.New("dashboard is required for TUI startup")
	// ErrMissingSources is returned when NewModel is called without aircraft or flight route sources.
	ErrMissingSources = errors.New("aircraft and route sources are required for TUI startup")
)

type Dependencies struct {
	AppName             string
	AircraftSource      srv.AircraftDataSource
	FlightRouteSource   srv.FlightRouteDataSource
	Dashboard           *srv.Dashboard
	NotificationService srv.NotificationService
	RequestOptions      adsb.RequestOptions
	ErrorLog            io.Writer
}

// NewModel validates dependencies and constructs the tea.Model for the TUI.
func NewModel(deps Dependencies) (tea.Model, error) { //nolint:ireturn // tea.Model interface
	if deps.Dashboard == nil {
		return nil, ErrMissingDashboard
	}
	if deps.AircraftSource == nil || deps.FlightRouteSource == nil {
		return nil, ErrMissingSources
	}
	if deps.NotificationService == nil {
		deps.NotificationService = noti.NewBeeepNotifier(deps.AppName, io.Discard)
	}

	theme := getDefaultTheme()
	tableStyle := initTableStyle(theme)
	deps.Dashboard.ConfigureRefresh(
		deps.NotificationService,
		nil, // Flight routes are fetched asynchronously via tea.Cmd in Update.
	)

	return &model{
		width:               0,
		height:              0,
		baseStyle:           lipgloss.NewStyle(),
		viewStyle:           lipgloss.NewStyle(),
		tableStyle:          tableStyle,
		theme:               theme,
		tables:              newTuiTables(tableStyle),
		selectedRarityIdx:   rarityByType,
		uiState:             mainPage,
		startTime:           time.Now(),
		lastUpdate:          time.Unix(0, 0),
		aircraftRepo:        deps.AircraftSource,
		flightrouteRepo:     deps.FlightRouteSource,
		dashboard:           deps.Dashboard,
		options:             deps.RequestOptions,
		inputFocus:          focusTable,
		notifyStripIdx:      notifyType,
		notifyOnType:        true,
		notifyOnOp:          true,
		notifyOnCountry:     true,
		notifyOnOrigin:      true,
		notifyOnDestination: true,
	}, nil
}

func RunWithDependencies(deps Dependencies) {
	if deps.ErrorLog == nil {
		deps.ErrorLog = io.Discard
	}
	logger := slog.New(slog.NewTextHandler(deps.ErrorLog, nil))
	appModel, err := NewModel(deps)
	if err != nil {
		logger.Error(err.Error())
		return
	}

	lipgloss.SetDefaultRenderer(lipgloss.NewRenderer(os.Stdout))

	p := tea.NewProgram(appModel, tea.WithAltScreen())
	if _, progErr := p.Run(); progErr != nil {
		logger.Error("error running program", slog.Any("error", progErr))
	}
	state := deps.Dashboard.SaveState(deps.FlightRouteSource.GetPendingCallsigns())
	if saveErr := pers.SaveState(pers.StateFilePath(), state); saveErr != nil {
		logger.Error("failed to save persistent state", slog.Any("error", saveErr))
	}
}
