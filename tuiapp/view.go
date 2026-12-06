package tuiapp

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	obs "github.com/micutio/airspottr/internal/domain/observation"
)

const (
	nmToKmConversionFactor = 1.852
)

func (m *model) View() string {
	column := m.baseStyle.Width(m.width).Padding(0, 0, 0, 0).Render
	var tableContent string
	switch m.uiState {
	case mainPage:
		tableContent = m.viewBorderedTable(&m.tables.aircraft)
	case globalStats:
		parts := make([]string, rarityTableCount)
		for i := range m.tables.rarities {
			parts[i] = m.viewBorderedTable(&m.tables.rarities[i])
		}
		topRow := lipgloss.JoinHorizontal(
			lipgloss.Top,
			parts[rarityByType],
			parts[rarityByOperator],
			parts[rarityByCountry],
		)
		bottomRow := lipgloss.JoinHorizontal(
			lipgloss.Top,
			parts[rarityByOrigin],
			parts[rarityByDestination],
		)
		tableContent = lipgloss.JoinVertical(lipgloss.Left, topRow, bottomRow)
	}

	var bottomLine string
	if m.uiState == mainPage {
		bottomLine = m.viewMainPageHotkeys()
	}
	if m.uiState == globalStats {
		bottomLine = m.viewRarityPageHotkeys()
	}
	body := []string{
		column(m.viewHeader()),
		column(tableContent),
		bottomLine,
	}

	return m.baseStyle.
		Width(m.width).
		Height(m.height).
		Render(lipgloss.JoinVertical(lipgloss.Left, body...))
}

func (m *model) viewBorderedTable(tbl *sortableTable) string {
	return m.viewStyle.Border(lipgloss.RoundedBorder()).Render(tbl.table.View())
}

func (m *model) viewHeader() string {
	list := m.baseStyle.
		Border(lipgloss.NormalBorder(), false, true, false, false).
		BorderForeground(m.theme.Border).
		Height(1).
		Padding(0, 0)

	leftPanel := list.Border(lipgloss.RoundedBorder()).Render(m.viewLeftPanel())
	notifyPanel := list.Border(lipgloss.RoundedBorder()).Render(m.viewNotifyListContent())
	rightPanel := list.Border(lipgloss.RoundedBorder()).Render(m.viewRightPanel())

	return m.viewStyle.Render(
		lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, notifyPanel, rightPanel),
	)
}

func (m *model) viewLeftPanel() string {
	keyStyle := m.baseStyle.Foreground(m.theme.Muted)
	const minutesInHour = 60.0
	const secsInMinute = 60.0
	radiusNM := m.dashboard.Radius
	radiusKm := int(float64(radiusNM) * nmToKmConversionFactor)
	tSince := time.Since(m.startTime)
	hours := tSince.Hours()
	mins := math.Mod(math.Floor(tSince.Minutes()), minutesInHour)
	secs := math.Mod(math.Floor(tSince.Seconds()), secsInMinute)

	labelCol := keyStyle.
		Align(lipgloss.Right).Render(strings.Join([]string{
		"Uptime",
		"Location",
		"Radius",
		"Last Update",
		"Sighted Flights",
	}, "\n"))

	valueCol := m.baseStyle.
		Align(lipgloss.Left).
		Render(strings.Join([]string{
			fmt.Sprintf("%.0f Hr %02.0f Min %02.0f Sec", hours, mins, secs),
			fmt.Sprintf("%.3f, %.3f", m.dashboard.Observer.Latitude, m.dashboard.Observer.Longitude),
			fmt.Sprintf("%d NM (%d Km)", radiusNM, radiusKm),
			fmt.Sprintf("%02.0f seconds ago", time.Since(m.lastUpdate).Seconds()),
			strconv.Itoa(len(m.dashboard.Sightings)),
		}, "\n"))

	leftPanel := lipgloss.JoinHorizontal(lipgloss.Top, labelCol, " ", valueCol)

	return leftPanel
}

// viewNotifyListContent is the third header column: Notify list (Type / Operator / Country / Origin / Destination).
func (m *model) viewNotifyListContent() string {
	check := func(on bool) string {
		if on {
			return "[x]"
		}
		return "[ ]"
	}
	rows := []string{
		m.baseStyle.Foreground(m.theme.Primary).Bold(true).Render("Notifications"),
	}
	items := []struct {
		label string
		on    bool
		idx   int
	}{
		{"Type", m.notifyOnType, notifyType},
		{"Operator", m.notifyOnOp, notifyOperator},
		{"Country", m.notifyOnCountry, notifyCountry},
		{"Origin", m.notifyOnOrigin, notifyOrigin},
		{"Destination", m.notifyOnDestination, notifyDestination},
	}
	for _, it := range items {
		text := fmt.Sprintf("%s %s", check(it.on), it.label)
		if m.inputFocus == focusNotifyStrip && m.notifyStripIdx == it.idx {
			// Same selection treatment as tables; body text uses Primary like other header lists.
			rows = append(rows, lipgloss.NewStyle().
				Background(m.theme.Highlight).
				Foreground(m.theme.Primary).
				Padding(0, 1).
				Render(text))
			continue
		}
		rows = append(rows, " "+m.baseStyle.Foreground(m.theme.Primary).Render(text))
	}
	return strings.Join(rows, "\n")
}

func (m *model) viewRightPanel() string {
	keyStyle := m.baseStyle.Foreground(m.theme.Muted)
	listHeader := m.baseStyle.Foreground(m.theme.Primary).Bold(true).Render
	listItem := func(key, value string) string {
		listItemValue := m.baseStyle.Align(lipgloss.Right).Render(value)
		listItemKey := func(k string) string {
			return keyStyle.Render(k + ":")
		}
		return fmt.Sprintf("%s %s ", listItemKey(key), listItemValue)
	}

	var rightPanel string
	highest := m.dashboard.GetHighest()
	fastest := m.dashboard.GetFastest()
	if highest.TypeDesc != "" && highest.TypeDesc != obs.TypeUnknown &&
		fastest.TypeDesc != "" && fastest.TypeDesc != obs.TypeUnknown {
		rightPanel = lipgloss.JoinVertical(lipgloss.Left,
			listHeader("Highest"),
			lipgloss.JoinHorizontal(
				lipgloss.Left,
				listItem("ALT", highest.LastRecord.GetAltitudeAsStr()),
				listItem("FLT", highest.LastFlightNo),
				listItem("REG", highest.Registration),
				listItem("TID", highest.TypeDesc),
			),
			listHeader("Fastest"),
			lipgloss.JoinHorizontal(
				lipgloss.Left,
				listItem("SPD", fmt.Sprintf("%5.0f", fastest.LastRecord.GroundSpeed)),
				listItem("FLT", fastest.LastFlightNo),
				listItem("REG", fastest.Registration),
				listItem("TID", fastest.TypeDesc),
			),
		)
	} else {
		rightPanel = "  Awaiting\n  aircraft\n  data…"
	}

	return rightPanel
}

func (m *model) viewMainPageHotkeys() string {
	key := m.baseStyle.Bold(true).Foreground(m.theme.Muted).Render
	hints := strings.Join([]string{
		key("Space ") + "switch to rarity view",
		key("Tab ") + "notify",
		key("t") + "/" + key("o") + "/" + key("c") + "/" + key("O") + "/" + key("D") + " notify toggles",
		key("[ ]") + "/" + key("r") + "/" + key("1") + "-" + key("8 ") + " sort table",
	}, " · ")
	return m.baseStyle.
		Width(m.width).
		Render("Keys: " + hints)
}

func (m *model) viewRarityPageHotkeys() string {
	key := m.baseStyle.Bold(true).Foreground(m.theme.Muted).Render
	hints := strings.Join([]string{
		key("Space ") + "switch to observation",
		key("Tab ") + "notify",
		key("t") + "/" + key("o") + "/" + key("c") + "/" + key("O") + "/" + key("D") + " notify toggles",
		key("[ ]") + "/" + key("r") + "/" + key("1") + "-" + key("2 ") + " sort table",
	}, " · ")
	return m.baseStyle.
		Width(m.width).
		Render("Keys: " + hints)
}
