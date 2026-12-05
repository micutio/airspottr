package tuiapp

import (
	"fmt"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"

	obs "github.com/micutio/airspottr/internal/domain/observation"
	ref "github.com/micutio/airspottr/internal/domain/reference"
)

// Rarity table order on the global-stats view:
// top row: Type | Operator | Country; bottom row: Origin | Destination.
const (
	rarityByType = iota
	rarityByOperator
	rarityByCountry
	rarityByOrigin
	rarityByDestination
	rarityTableCount = 5
)

const (
	cellHorizontalPadding = 2 // default bubbles/table cell padding (1 left + 1 right)
	initialTableHeight    = 5
)

// colSpec defines a single column's base title and width behavior.
type colSpec struct {
	title string
	width int  // fixed width, or minimum width when flex is true
	flex  bool // absorbs remaining horizontal space
}

// sortableTable wraps a bubbles/table.Model with declarative column specs and sort state.
type sortableTable struct {
	table    table.Model
	specs    []colSpec
	sortCol  int
	sortDesc bool
	width    int
}

func newSortableTable(style table.Styles, specs []colSpec, defaultSortCol int) sortableTable {
	cols := make([]table.Column, len(specs))
	for i, s := range specs {
		cols[i] = table.Column{Title: s.title, Width: s.width}
	}
	tbl := table.New(
		table.WithColumns(cols),
		table.WithRows([]table.Row{}),
		table.WithFocused(false),
		table.WithHeight(initialTableHeight),
		table.WithStyles(style),
	)
	tbl.Blur()

	sortableTbl := sortableTable{
		table:    tbl,
		specs:    specs,
		sortCol:  defaultSortCol,
		sortDesc: false,
		width:    0,
	}
	sortableTbl.syncColumns()
	return sortableTbl
}

// resize updates the target inner width of the table and recalculates column widths.
func (st *sortableTable) resize(totalWidth int) {
	st.width = totalWidth
	st.syncColumns()
}

// syncColumns recalculates column widths for the current table width and applies sort arrows.
func (st *sortableTable) syncColumns() {
	colCount := len(st.specs)
	if colCount == 0 {
		return
	}

	fixedTotal := 0
	flexCount := 0
	for _, spec := range st.specs {
		if spec.flex {
			flexCount++
		} else {
			fixedTotal += spec.width
		}
	}

	availableForCols := st.width - colCount*cellHorizontalPadding
	flexWidth := 0
	if flexCount > 0 && availableForCols > fixedTotal {
		flexWidth = (availableForCols - fixedTotal) / flexCount
	}

	cols := make([]table.Column, colCount)
	for idx, spec := range st.specs {
		width := spec.width
		if spec.flex {
			width = max(spec.width, flexWidth)
		}
		title := spec.title
		if idx == st.sortCol {
			title += arrowForSort(st.sortDesc)
		}
		cols[idx] = table.Column{Title: title, Width: width}
	}

	st.table.SetColumns(cols)
	if st.width > 0 {
		st.table.SetWidth(st.width)
	}
}

func (st *sortableTable) SetHeight(height int) {
	st.table.SetHeight(height)
}

func (st *sortableTable) SetRows(rows []table.Row) {
	st.table.SetRows(rows)
}

func (st *sortableTable) cycleSortCol(delta int) {
	n := len(st.specs)
	if n == 0 {
		return
	}
	st.sortCol = (st.sortCol + delta + n) % n
	st.syncColumns()
}

func (st *sortableTable) setSortCol(col int) bool {
	if col < 0 || col >= len(st.specs) {
		return false
	}
	st.sortCol = col
	st.syncColumns()
	return true
}

func (st *sortableTable) toggleSortDir() {
	st.sortDesc = !st.sortDesc
	st.syncColumns()
}

func arrowForSort(desc bool) string {
	if desc {
		return "▼"
	}
	return "▲"
}

func initTableStyle(theme Theme) table.Styles {
	tableStyle := table.DefaultStyles()
	tableStyle.Header = tableStyle.Header.Padding(0, 1)
	tableStyle.Cell = tableStyle.Cell.Padding(0, 1)
	tableStyle.Selected = lipgloss.NewStyle().Background(theme.Highlight)
	return tableStyle
}

//nolint:mnd // Allow magic numbers here.
func newCurrentAircraftTable(tableStyle table.Styles) sortableTable {
	specs := []colSpec{
		{title: "DST", width: 4, flex: false},
		{title: "HDG", width: 4, flex: false},
		{title: "SPD", width: 4, flex: false},
		{title: "ALT", width: 7, flex: false},
		{title: "FLT", width: 8, flex: false},
		{title: "TYP", width: 8, flex: true},
		{title: "DEP", width: 4, flex: false},
		{title: "ARR", width: 4, flex: false},
	}
	return newSortableTable(tableStyle, specs, fnoCol)
}

//nolint:mnd // Allow magic numbers here.
func newRarityTable(tableStyle table.Styles, valueColumnTitle string) sortableTable {
	specs := []colSpec{
		{title: "Count", width: 6, flex: false},
		{title: valueColumnTitle, width: 8, flex: true},
	}
	return newSortableTable(tableStyle, specs, 0)
}

// tuiTables groups the aircraft table and the five rarity tables.
type tuiTables struct {
	aircraft sortableTable
	rarities [rarityTableCount]sortableTable
}

func newTuiTables(tableStyle table.Styles) tuiTables {
	return tuiTables{
		aircraft: newCurrentAircraftTable(tableStyle),
		rarities: [rarityTableCount]sortableTable{
			newRarityTable(tableStyle, "Type"),
			newRarityTable(tableStyle, "Operator"),
			newRarityTable(tableStyle, "Country"),
			newRarityTable(tableStyle, "Origin"),
			newRarityTable(tableStyle, "Destination"),
		},
	}
}

func (t *tuiTables) setTableHeights(bodyHeight int) {
	t.aircraft.SetHeight(bodyHeight)

	// globalStats renders two stacked rows of bordered tables (2 extra border lines for the second row).
	const secondRowBorderHeight = 2
	const rarityRowCount = 2
	totalRarityInner := max(rarityRowCount, bodyHeight-secondRowBorderHeight)
	topHeight := totalRarityInner / rarityRowCount
	bottomHeight := totalRarityInner - topHeight
	for i := rarityByType; i <= rarityByCountry; i++ {
		t.rarities[i].SetHeight(topHeight)
	}
	for i := rarityByOrigin; i < rarityTableCount; i++ {
		t.rarities[i].SetHeight(bottomHeight)
	}
}

// resizeForTerminal applies widths for main view (aircraft full width) and global stats (two-row grid).
//
//nolint:mnd // Allow magic numbers here.
func (t *tuiTables) resizeForTerminal(terminalWidth int) {
	const borderWidth = 2 // left + right rounded border characters
	t.aircraft.resize(max(0, terminalWidth-borderWidth))

	const topRowCount = 3
	topPanelWidth := terminalWidth / topRowCount
	topInnerWidth := max(0, topPanelWidth-borderWidth)
	for i := rarityByType; i < rarityByCountry; i++ {
		t.rarities[i].resize(topInnerWidth)
	}
	lastTopPanelWidth := terminalWidth - 2*topPanelWidth
	t.rarities[rarityByCountry].resize(max(0, lastTopPanelWidth-borderWidth))

	const bottomRowCount = 2
	bottomPanelWidth := terminalWidth / bottomRowCount
	t.rarities[rarityByOrigin].resize(max(0, bottomPanelWidth-borderWidth))
	lastBottomPanelWidth := terminalWidth - bottomPanelWidth
	t.rarities[rarityByDestination].resize(max(0, lastBottomPanelWidth-borderWidth))
}

func aircraftToRow(sighting obs.AircraftSighting, route ref.FlightrouteRecord) table.Row {
	return table.Row{
		fmt.Sprintf("%3.0f", sighting.Distance),
		fmt.Sprintf("%3.0f", sighting.LastRecord.NavHeading),
		fmt.Sprintf("%3.0f", sighting.LastRecord.GroundSpeed),
		sighting.LastRecord.GetAltitudeAsStr(),
		sighting.LastRecord.GetCallsignAsStr(),
		sighting.TypeDesc,
		route.Origin.IataCode,
		route.Destination.IataCode,
	}
}

func propertyCountToRow(propCount ref.PropertyCountTuple) table.Row {
	return table.Row{fmt.Sprintf("%5d", propCount.Count), propCount.Property}
}
