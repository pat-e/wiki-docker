package handlers

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pat-e/wiki-docker/internal/models"
)

func TestIsValidTrashRetention(t *testing.T) {
	for days, want := range map[int]bool{-1: false, 0: true, 1: true, 30: true, 3650: true, 3651: false} {
		if got := isValidTrashRetention(days); got != want {
			t.Errorf("isValidTrashRetention(%d) = %v, want %v", days, got, want)
		}
	}
}

func TestTrashExpiry(t *testing.T) {
	deleted := time.Date(2026, 1, 31, 12, 30, 0, 0, time.UTC)
	for _, days := range []int{0, -5} {
		if got := trashExpiry(deleted, days); got != nil {
			t.Errorf("retention %d: expiry = %v, want none", days, got)
		}
	}
	want := time.Date(2026, 3, 2, 12, 30, 0, 0, time.UTC)
	if got := trashExpiry(deleted, 30); got == nil || !got.Equal(want) {
		t.Errorf("expiry = %v, want %v", got, want)
	}
	// The server's time zone makes no difference.
	if got := trashExpiry(deleted.In(time.FixedZone("CET", 3600)), 90); !got.Equal(deleted.Add(90 * 24 * time.Hour)) {
		t.Errorf("expiry = %v", got)
	}
}

func TestSlugSetTake(t *testing.T) {
	used := slugSet{"notes": true, "notes-2": true}
	for _, tt := range []struct{ in, want string }{
		{"notes", "notes-3"}, {"notes", "notes-4"}, {"free", "free"}, {"free", "free-2"}, {"", "page"},
	} {
		if got := used.take(tt.in); got != tt.want {
			t.Errorf("take(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestGroupTrash(t *testing.T) {
	early := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	page := func(id, parent string, at time.Time, editable bool) trashedPage {
		p := trashedPage{TrashItem: models.TrashItem{ID: id, Title: "T" + id, DeletedAt: at}, editable: editable}
		if parent != "" {
			p.parentID = &parent
		}
		return p
	}
	type item struct {
		id, parentTitle string
		children        int
	}
	tests := []struct {
		name       string
		pages      []trashedPage
		want       []item
		manageable []string
	}{
		{"empty", nil, nil, nil},
		{
			"subtree is folded into its root, also below an active parent",
			[]trashedPage{page("a", "active", late, true), page("b", "a", late, true), page("c", "b", late, true)},
			[]item{{"a", "", 2}}, []string{"a", "b", "c"},
		},
		{
			"a subpage deleted earlier than its parent keeps its own entry",
			[]trashedPage{page("a", "", late, true), page("b", "a", early, true), page("c", "b", early, true)},
			[]item{{"a", "", 2}, {"b", "Ta", 1}}, []string{"a", "b", "c"},
		},
		{
			"one foreign subpage hides its ancestors, but not its siblings",
			[]trashedPage{page("a", "", late, true), page("b", "a", late, true), page("c", "a", late, false)},
			[]item{{"b", "", 0}}, []string{"b"},
		},
		{
			"editable below a foreign page",
			[]trashedPage{page("a", "", late, false), page("b", "a", late, true)},
			[]item{{"b", "", 0}}, []string{"b"},
		},
		{
			"a corrupted cycle doesn't hang",
			[]trashedPage{page("a", "b", late, true), page("b", "a", late, true)},
			nil, nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items, manageable := groupTrash(tt.pages)
			var got []item
			for _, i := range items {
				got = append(got, item{i.ID, i.ParentTitle, i.ChildCount})
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("items = %v, want %v", got, tt.want)
			}
			if !slices.Equal(manageable, tt.manageable) {
				t.Errorf("manageable = %v, want %v", manageable, tt.manageable)
			}
		})
	}
}
