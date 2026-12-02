package tui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
	"github.com/yteraoka/sbottui/internal/domain"
)

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

func TestTruncateFits(t *testing.T) {
	tests := []struct {
		in   string
		max  int
		want string
	}{
		{"hello", 10, "hello"},
		{"hello", 5, "hello"},
		{"リビング", 8, "リビング"},
		{"hello", 1, "h"},
		{"hello", 0, ""},
	}
	for _, tt := range tests {
		if got := truncate(tt.in, tt.max); got != tt.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
		}
	}
}

func TestTruncateEllipsis(t *testing.T) {
	tests := []struct {
		in  string
		max int
	}{
		{"hello world", 8},
		{"リビングの照明", 7},
		{"リビングの照明", 6},
		{"ab", 1},
	}
	for _, tt := range tests {
		got := truncate(tt.in, tt.max)
		if w := runewidth.StringWidth(got); w > tt.max {
			t.Errorf("truncate(%q, %d) = %q, width %d exceeds max", tt.in, tt.max, got, w)
		}
		if tt.max > 1 {
			if !strings.HasSuffix(got, "…") {
				t.Errorf("truncate(%q, %d) = %q, want ellipsis", tt.in, tt.max, got)
			}
			if !strings.HasPrefix(tt.in, strings.TrimSuffix(got, "…")) {
				t.Errorf("truncate(%q, %d) = %q, not a prefix", tt.in, tt.max, got)
			}
		}
	}
}

func TestPadRight(t *testing.T) {
	tests := []struct {
		in    string
		width int
		want  string
	}{
		{"ab", 5, "ab   "},
		{"abcde", 5, "abcde"},
		{"abcdef", 3, "abcdef"},
		{"照明", 6, "照明  "},
	}
	for _, tt := range tests {
		if got := padRight(tt.in, tt.width); got != tt.want {
			t.Errorf("padRight(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
		}
	}
}

func listItems() []domain.ListItem {
	return []domain.ListItem{
		{ID: "a", Name: "Alpha", Kind: domain.KindScene},
		{ID: "b", Name: "Bravo", Kind: domain.KindPhysical, DeviceType: "Color Bulb"},
		{ID: "c", Name: "Charlie", Kind: domain.KindIR, RemoteType: "TV"},
	}
}

func TestListViewSelectionAndMovement(t *testing.T) {
	l := newListView()
	if l.selected() != nil {
		t.Fatal("empty list should have no selection")
	}

	l.setItems(listItems())
	if got := l.selected(); got == nil || got.ID != "a" {
		t.Fatalf("selected = %v, want a", got)
	}

	l.moveUp() // already at top
	if l.cursor != 0 {
		t.Errorf("cursor = %d, want 0", l.cursor)
	}
	l.moveDown()
	l.moveDown()
	l.moveDown() // already at bottom
	if l.cursor != 2 {
		t.Errorf("cursor = %d, want 2", l.cursor)
	}

	// Shrinking the list clamps the cursor.
	l.setItems(listItems()[:1])
	if l.cursor != 0 {
		t.Errorf("cursor after shrink = %d, want 0", l.cursor)
	}
}

func TestListViewSelectedReturnsCopy(t *testing.T) {
	l := newListView()
	l.setItems(listItems())
	sel := l.selected()
	sel.Name = "changed"
	if l.items[0].Name != "Alpha" {
		t.Error("selected() should return a copy")
	}
}

func TestListViewSetSortOrderKeepsSelection(t *testing.T) {
	l := newListView()
	l.setItems(listItems())
	l.moveDown()
	l.moveDown() // Charlie (IR)

	l.setSortOrder(domain.SortByKind) // physical, IR, scene
	if got := l.selected(); got == nil || got.ID != "c" {
		t.Errorf("selected after sort = %v, want c", got)
	}
	if l.items[0].ID != "b" || l.items[2].ID != "a" {
		t.Errorf("unexpected order after SortByKind: %v", l.items)
	}

	l.setSortOrder(domain.SortByName)
	if got := l.selected(); got == nil || got.ID != "c" {
		t.Errorf("selected after re-sort = %v, want c", got)
	}
}

func TestListViewView(t *testing.T) {
	l := newListView()
	if got := l.view(); !strings.Contains(got, "No devices found.") {
		t.Errorf("empty view = %q", got)
	}

	l.setSize(80, 20)
	l.setItems(listItems())
	out := stripANSI(l.view())
	for _, want := range []string{"Alpha", "Bravo", "Charlie", "Scene", "Color Bulb", "IR:TV", "Sort: Name"} {
		if !strings.Contains(out, want) {
			t.Errorf("view missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "%)") {
		t.Errorf("scroll indicator should not appear when all items fit:\n%s", out)
	}
}

func TestListViewScroll(t *testing.T) {
	l := newListView()
	// height 6 => 2 visible rows
	l.setSize(80, 6)
	l.setItems(listItems())
	l.moveDown()
	l.moveDown()

	out := stripANSI(l.view())
	if strings.Contains(out, "Alpha") {
		t.Errorf("Alpha should be scrolled out:\n%s", out)
	}
	if !strings.Contains(out, "Charlie") {
		t.Errorf("Charlie should be visible:\n%s", out)
	}
	if !strings.Contains(out, "3/3 (100%)") {
		t.Errorf("scroll indicator missing:\n%s", out)
	}
}
