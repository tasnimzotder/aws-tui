package ui

import (
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Column defines a column in a TableView.
type Column[T any] struct {
	Title string
	Width int
	Field func(T) string
}

// TableView is a generic, navigable, sortable, filterable table component.
type TableView[T any] struct {
	columns []Column[T]
	allItems []T
	allBlobs []string // per-item lowercased search text, columns joined by '\n'
	filtered []T
	idFunc  func(T) string

	cursor     int
	sortCol    int
	sortAsc    bool
	filtering  bool
	filterText string
	scrollX    int
	scrollY    int

	width  int
	height int
}

// NewTableView creates a TableView with the given columns, items, and ID function.
func NewTableView[T any](cols []Column[T], items []T, idFunc func(T) string) TableView[T] {
	tv := TableView[T]{
		columns:  cols,
		allItems: items,
		idFunc:   idFunc,
		sortAsc:  true,
	}
	tv.rebuildBlobs()
	tv.applyFilterAndSort()
	return tv
}

// rebuildBlobs precomputes a lowercased search string per item so filtering is
// a single Contains per item instead of lowercasing every column on every
// keystroke. Columns are joined with '\n' so a query can't match across a
// column boundary (preserving per-column filter semantics).
func (tv *TableView[T]) rebuildBlobs() {
	tv.allBlobs = make([]string, len(tv.allItems))
	parts := make([]string, len(tv.columns))
	for i, item := range tv.allItems {
		for c, col := range tv.columns {
			// Strip ANSI so a query can't match escape-sequence bytes from a
			// styled cell (e.g. the digits in "\x1b[38;5;42m").
			parts[c] = strings.ToLower(ansi.Strip(col.Field(item)))
		}
		tv.allBlobs[i] = strings.Join(parts, "\n")
	}
}

// Cursor returns the current cursor position.
func (tv TableView[T]) Cursor() int {
	return tv.cursor
}

// SortColumn returns the current sort column index.
func (tv TableView[T]) SortColumn() int {
	return tv.sortCol
}

// SortAsc returns true if sorting is ascending.
func (tv TableView[T]) SortAsc() bool {
	return tv.sortAsc
}

// Filtering returns true if filter mode is active.
func (tv TableView[T]) Filtering() bool {
	return tv.filtering
}

// FilteredCount returns the number of visible (filtered) items.
func (tv TableView[T]) FilteredCount() int {
	return len(tv.filtered)
}

// ItemCount returns the total number of items, ignoring any active filter.
func (tv TableView[T]) ItemCount() int {
	return len(tv.allItems)
}

// SelectedItem returns the item at the current cursor position.
// Returns the zero value of T if there are no items.
func (tv TableView[T]) SelectedItem() T {
	if len(tv.filtered) == 0 {
		var zero T
		return zero
	}
	return tv.filtered[tv.cursor]
}

// SelectedID returns the ID of the item at the current cursor position.
func (tv TableView[T]) SelectedID() string {
	if len(tv.filtered) == 0 {
		return ""
	}
	return tv.idFunc(tv.filtered[tv.cursor])
}

// SetItems replaces the item list and reapplies filter and sort. It takes
// ownership of items; callers must not mutate the slice afterward. The sorted
// view is kept in a separate slice, so items is never reordered in place.
func (tv *TableView[T]) SetItems(items []T) {
	tv.allItems = items
	tv.rebuildBlobs()
	tv.applyFilterAndSort()
}

// SetSize sets the viewport dimensions.
func (tv *TableView[T]) SetSize(w, h int) {
	tv.width = w
	tv.height = h
	tv.clampScroll()
}

// visibleRows returns how many item rows fit in the current height, reserving
// one line for the header. A non-positive height means the table has not been
// sized yet, so all rows are rendered (legacy behavior).
func (tv TableView[T]) visibleRows() int {
	if tv.height <= 0 {
		return len(tv.filtered)
	}
	n := tv.height - 1
	if n < 1 {
		n = 1
	}
	return n
}

// clampScroll keeps scrollY in range and ensures the cursor stays within the
// visible window.
func (tv *TableView[T]) clampScroll() {
	vis := tv.visibleRows()
	if vis <= 0 {
		tv.scrollY = 0
		return
	}
	if tv.cursor < tv.scrollY {
		tv.scrollY = tv.cursor
	}
	if tv.cursor >= tv.scrollY+vis {
		tv.scrollY = tv.cursor - vis + 1
	}
	if maxScroll := len(tv.filtered) - vis; tv.scrollY > maxScroll {
		tv.scrollY = maxScroll
	}
	if tv.scrollY < 0 {
		tv.scrollY = 0
	}
}

// Init satisfies the Bubble Tea Model interface.
func (tv TableView[T]) Init() tea.Cmd {
	return nil
}

// Update handles key messages for navigation, sorting, and filtering.
func (tv TableView[T]) Update(msg tea.Msg) (TableView[T], tea.Cmd) {
	if ws, ok := msg.(tea.WindowSizeMsg); ok {
		tv.SetSize(ws.Width, ws.Height)
		return tv, nil
	}

	km, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return tv, nil
	}

	if tv.filtering {
		return tv.updateFilterMode(km), nil
	}

	switch km.String() {
	case "j", "down":
		if len(tv.filtered) > 0 && tv.cursor < len(tv.filtered)-1 {
			tv.cursor++
		}
		tv.clampScroll()
	case "k", "up":
		if tv.cursor > 0 {
			tv.cursor--
		}
		tv.clampScroll()
	case "h":
		if tv.scrollX > 0 {
			tv.scrollX -= 4
			if tv.scrollX < 0 {
				tv.scrollX = 0
			}
		}
	case "l":
		maxScroll := tv.totalWidth() - tv.width
		if maxScroll < 0 {
			maxScroll = 0
		}
		tv.scrollX += 4
		if tv.scrollX > maxScroll {
			tv.scrollX = maxScroll
		}
	case "s":
		tv.sortCol = (tv.sortCol + 1) % len(tv.columns)
		tv.applyFilterAndSort()
	case "S":
		tv.sortAsc = !tv.sortAsc
		tv.applyFilterAndSort()
	case "/":
		tv.filtering = true
		tv.filterText = ""
	}

	return tv, nil
}

func (tv TableView[T]) updateFilterMode(km tea.KeyPressMsg) TableView[T] {
	switch km.String() {
	case "esc":
		tv.filtering = false
		tv.filterText = ""
		tv.applyFilterAndSort()
	case "enter":
		tv.filtering = false
	case "backspace":
		if len(tv.filterText) > 0 {
			tv.filterText = tv.filterText[:len(tv.filterText)-1]
			tv.applyFilterAndSort()
		}
	default:
		if km.Text != "" {
			tv.filterText += km.Text
			tv.applyFilterAndSort()
		}
	}
	return tv
}

func (tv *TableView[T]) applyFilterAndSort() {
	// Filter
	if tv.filterText == "" {
		tv.filtered = make([]T, len(tv.allItems))
		copy(tv.filtered, tv.allItems)
	} else {
		query := strings.ToLower(tv.filterText)
		tv.filtered = nil
		for i, item := range tv.allItems {
			if strings.Contains(tv.allBlobs[i], query) {
				tv.filtered = append(tv.filtered, item)
			}
		}
	}

	// Sort
	if len(tv.columns) > 0 && tv.sortCol < len(tv.columns) {
		field := tv.columns[tv.sortCol].Field
		asc := tv.sortAsc
		sort.SliceStable(tv.filtered, func(i, j int) bool {
			a, b := field(tv.filtered[i]), field(tv.filtered[j])
			if asc {
				return a < b
			}
			return a > b
		})
	}

	// Clamp cursor
	if tv.cursor >= len(tv.filtered) {
		if len(tv.filtered) > 0 {
			tv.cursor = len(tv.filtered) - 1
		} else {
			tv.cursor = 0
		}
	}

	tv.clampScroll()
}

// View renders the table with header, rows, and optional filter bar.
var (
	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("39"))

	selectedRowStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("236")).
				Foreground(lipgloss.Color("255"))

	normalRowStyle = lipgloss.NewStyle()

	filterBarStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("214"))

	sortIndicator = " ▲"
	sortIndicatorDesc = " ▼"
)

// totalWidth returns the total character width of all columns plus separators.
func (tv TableView[T]) totalWidth() int {
	w := 0
	for _, col := range tv.columns {
		w += col.Width
	}
	// Add 1 space separator between each column
	if len(tv.columns) > 1 {
		w += len(tv.columns) - 1
	}
	return w
}

// hscroll applies horizontal scroll offset to a rendered line.
func hscroll(line string, offset int) string {
	runes := []rune(line)
	if offset >= len(runes) {
		return ""
	}
	return string(runes[offset:])
}

func (tv TableView[T]) View() string {
	var b strings.Builder

	// Header
	var headerParts []string
	for i, col := range tv.columns {
		title := col.Title
		if i == tv.sortCol {
			if tv.sortAsc {
				title += sortIndicator
			} else {
				title += sortIndicatorDesc
			}
		}
		headerParts = append(headerParts, padRight(title, col.Width))
	}
	headerLine := strings.Join(headerParts, " ")
	b.WriteString(headerStyle.Render(hscroll(headerLine, tv.scrollX)))
	b.WriteString("\n")

	// Rows — render only the slice visible in the current viewport.
	start := max(tv.scrollY, 0)
	end := min(start+tv.visibleRows(), len(tv.filtered))
	for i := start; i < end; i++ {
		item := tv.filtered[i]
		var rowParts []string
		for _, col := range tv.columns {
			rowParts = append(rowParts, padRight(col.Field(item), col.Width))
		}
		row := hscroll(strings.Join(rowParts, " "), tv.scrollX)
		if i == tv.cursor {
			row = selectedRowStyle.Render(row)
		} else {
			row = normalRowStyle.Render(row)
		}
		b.WriteString(row)
		b.WriteString("\n")
	}

	// Filter bar
	if tv.filtering {
		b.WriteString(filterBarStyle.Render(fmt.Sprintf("/%s", tv.filterText)))
	} else if tv.filterText != "" {
		b.WriteString(filterBarStyle.Render(fmt.Sprintf("[filter: %s]", tv.filterText)))
	}

	return b.String()
}

// padRight pads or truncates s to exactly width display columns, measuring by
// rendered width (ANSI- and multibyte-aware) rather than byte length so colored
// cells and non-ASCII names are never cut mid-escape or mid-rune.
func padRight(s string, width int) string {
	w := lipgloss.Width(s)
	switch {
	case w == width:
		return s
	case w < width:
		return s + strings.Repeat(" ", width-w)
	default:
		return ansi.Truncate(s, width, "")
	}
}
