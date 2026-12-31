package handlers

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/models"
)

func TestSlugify(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"simple", "Hello World", "hello-world"},
		{"surrounding space", "  Trim Me  ", "trim-me"},
		{"german lower umlauts", "äöüß", "aeoeuess"},
		{"german upper umlauts", "Über Öl & Äpfel an der Straße", "ueber-oel-aepfel-an-der-strasse"},
		{"accents", "Café Señor", "cafe-senor"},
		{"underscores and dashes", "a_b - c--d", "a-b-c-d"},
		{"punctuation", "What's new?!", "whats-new"},
		{"empty", "", "page"},
		{"only whitespace", "   ", "page"},
		{"only symbols", "!!! ???", "page"},
		{"non latin", "日本語", "page"},
		{"long", strings.Repeat("a", 200), strings.Repeat("a", 80)},
		{"no trailing dash after truncation", strings.Repeat("a", 79) + " tail", strings.Repeat("a", 79)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := slugify(tt.in); got != tt.want {
				t.Errorf("slugify(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestIsValidVisibility(t *testing.T) {
	for _, v := range []string{"public", "authenticated", "private"} {
		if !isValidVisibility(v) {
			t.Errorf("isValidVisibility(%q) = false", v)
		}
	}
	for _, v := range []string{"", "Public", "internal", "private "} {
		if isValidVisibility(v) {
			t.Errorf("isValidVisibility(%q) = true", v)
		}
	}
}

func TestIsValidSortMode(t *testing.T) {
	for _, v := range []string{"alpha", "manual"} {
		if !isValidSortMode(v) {
			t.Errorf("isValidSortMode(%q) = false", v)
		}
	}
	for _, v := range []string{"", "Alpha", "date"} {
		if isValidSortMode(v) {
			t.Errorf("isValidSortMode(%q) = true", v)
		}
	}
}

func TestPageVisibilitySQLFixedClauses(t *testing.T) {
	admin := &models.User{ID: "admin-id", Role: "admin"}
	tests := []struct {
		name      string
		user      *models.User
		allowAnon bool
		want      string
	}{
		{"anonymous allowed", nil, true, "p.visibility = 'public'"},
		{"anonymous blocked", nil, false, "FALSE"},
		{"admin", admin, true, "TRUE"},
		{"admin with anonymous read off", admin, false, "TRUE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clause, args := pageVisibilitySQL("p", tt.user, tt.allowAnon, 1)
			if clause != tt.want {
				t.Errorf("clause = %q, want %q", clause, tt.want)
			}
			if len(args) != 0 {
				t.Errorf("args = %v, want none", args)
			}
		})
	}
}

func TestPageVisibilitySQLRegularUser(t *testing.T) {
	user := &models.User{ID: "user-id", Role: "editor"}

	// The clause for a regular user does not depend on the anonymous-read setting.
	for _, allowAnon := range []bool{true, false} {
		clause, args := pageVisibilitySQL("pg", user, allowAnon, 3)
		for _, want := range []string{
			"pg.visibility IN ('public', 'authenticated')",
			"OR pg.created_by = $3",
			"pp.page_id = pg.id AND pp.user_id = $3",
		} {
			if !strings.Contains(clause, want) {
				t.Errorf("clause %q is missing %q", clause, want)
			}
		}
		// The OR chain must stay parenthesised so callers can AND it safely.
		if !strings.HasPrefix(clause, "(") || !strings.HasSuffix(clause, ")") {
			t.Errorf("clause is not wrapped in parentheses: %q", clause)
		}
		if !reflect.DeepEqual(args, []any{"user-id"}) {
			t.Errorf("args = %v, want [user-id]", args)
		}
	}
}

func treeFixture() []*models.PageTreeNode {
	node := func(id, title string, order int, children ...*models.PageTreeNode) *models.PageTreeNode {
		return &models.PageTreeNode{ID: id, Title: title, SortOrder: order, Children: children}
	}
	return []*models.PageTreeNode{
		node("1", "charlie", 0),
		node("2", "Alpha", 2,
			node("2a", "zulu", 0),
			node("2b", "Mike", 1),
		),
		node("3", "bravo", 1),
	}
}

func flatten(nodes []*models.PageTreeNode) []string {
	var out []string
	for _, n := range nodes {
		out = append(out, n.ID)
		out = append(out, flatten(n.Children)...)
	}
	return out
}

func TestSortTreeNodes(t *testing.T) {
	tests := []struct {
		mode string
		want []string
	}{
		{"alpha", []string{"2", "2b", "2a", "3", "1"}},
		{"", []string{"2", "2b", "2a", "3", "1"}}, // alpha is the default
		{"manual", []string{"1", "3", "2", "2a", "2b"}},
	}
	for _, tt := range tests {
		t.Run("mode="+tt.mode, func(t *testing.T) {
			nodes := treeFixture()
			sortTreeNodes(nodes, tt.mode)
			if got := flatten(nodes); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("order = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSortTreeNodesManualTieBreaksByTitleThenID(t *testing.T) {
	nodes := []*models.PageTreeNode{
		{ID: "c", Title: "Same"},
		{ID: "b", Title: "same"},
		{ID: "a", Title: "Zed"},
		{ID: "d", Title: "Apple"},
	}
	sortTreeNodes(nodes, "manual")
	want := []string{"d", "b", "c", "a"}
	if got := flatten(nodes); !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestValidatePassword(t *testing.T) {
	tests := []struct {
		name           string
		password       string
		minLength      int
		requireSpecial bool
		wantErr        bool
	}{
		{"empty rejected", "", 1, false, true},
		{"simple 1234 allowed by default", "1234", 1, false, false},
		{"single char allowed when min=1", "a", 1, false, false},
		{"too short for min=8", "1234567", 8, false, true},
		{"exact min=8 without special", "12345678", 8, false, false},
		{"special required missing", "password123", 8, true, true},
		{"special required present", "password!123", 8, true, false},
		{"space does not count as special", "password 123", 8, true, true},
		{"zero min defaults to 1", "x", 0, false, false},
		{"72 bytes is the most bcrypt takes", strings.Repeat("a", 72), 1, false, false},
		{"73 bytes rejected", strings.Repeat("a", 73), 1, false, true},
		{"limit counts bytes, not characters", strings.Repeat("ä", 37), 1, false, true},
		{"36 two-byte characters fit", strings.Repeat("ä", 36), 1, false, false},
		{"min above the limit is clamped", strings.Repeat("a", 72), 128, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePassword(tt.password, tt.minLength, tt.requireSpecial)
			if (err != nil) != tt.wantErr {
				t.Errorf("validatePassword(%q, %d, %v) err = %v, wantErr = %v", tt.password, tt.minLength, tt.requireSpecial, err, tt.wantErr)
			}
		})
	}
}

func TestAcceptedPasswordsCanBeHashed(t *testing.T) {
	longest := strings.Repeat("a", maxPasswordBytes)
	if err := validatePassword(longest, 1, false); err != nil {
		t.Fatalf("validatePassword: %v", err)
	}
	hash, err := auth.HashPassword(longest)
	if err != nil || !auth.VerifyPassword(hash, longest) {
		t.Fatalf("a %d byte password must hash and verify, err = %v", maxPasswordBytes, err)
	}
}

func TestDecodeJSONLimitsBodySize(t *testing.T) {
	for _, tt := range []struct {
		body string
		want int
	}{
		{`{"a":"b"}`, 0},
		{`{"a":`, http.StatusBadRequest},
		{`{"a":"` + strings.Repeat("x", maxJSONBytes) + `"}`, http.StatusRequestEntityTooLarge},
	} {
		var dst map[string]string
		err := decodeJSON(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body)), &dst)
		if tt.want == 0 {
			if err != nil {
				t.Errorf("decodeJSON: %v", err)
			}
			continue
		}
		if err == nil {
			t.Errorf("want an error with status %d", tt.want)
			continue
		}
		w := httptest.NewRecorder()
		writeDecodeError(w, err)
		if w.Code != tt.want {
			t.Errorf("status = %d, want %d (%v)", w.Code, tt.want, err)
		}
	}
}

func TestPageEditableSQL(t *testing.T) {
	if clause, args := pageEditableSQL("p", nil, 1); clause != "FALSE" || args != nil {
		t.Errorf("anonymous: %q %v", clause, args)
	}
	if clause, args := pageEditableSQL("p", &models.User{ID: "a", Role: "admin"}, 1); clause != "TRUE" || args != nil {
		t.Errorf("admin: %q %v", clause, args)
	}
	clause, args := pageEditableSQL("p", &models.User{ID: "u", Role: "editor"}, 2)
	for _, want := range []string{"p.created_by = $2", "pp.user_id = $2 AND pp.can_edit"} {
		if !strings.Contains(clause, want) {
			t.Errorf("clause %q is missing %q", clause, want)
		}
	}
	if !reflect.DeepEqual(args, []any{"u"}) {
		t.Errorf("args = %v", args)
	}
}

func TestCanAccessUnattached(t *testing.T) {
	uploader := "u1"
	for _, tt := range []struct {
		name string
		user *models.User
		by   *string
		want bool
	}{
		{"anonymous", nil, &uploader, false},
		{"uploader", &models.User{ID: "u1", Role: "editor"}, &uploader, true},
		{"someone else", &models.User{ID: "u2", Role: "editor"}, &uploader, false},
		{"uploader unknown", &models.User{ID: "u2", Role: "editor"}, nil, false},
		{"admin", &models.User{ID: "u3", Role: "admin"}, &uploader, true},
	} {
		if got := canAccessUnattached(tt.user, tt.by); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestReauthGuardFailsClosed(t *testing.T) {
	var g reauthGuard
	if !g.tolerate() || !g.tolerate() {
		t.Fatal("two errors in a row must be tolerated")
	}
	g.reset()
	if !g.tolerate() || !g.tolerate() {
		t.Fatal("a successful check must reset the count")
	}
	if g.tolerate() {
		t.Fatal("the third error in a row must disconnect")
	}
}
