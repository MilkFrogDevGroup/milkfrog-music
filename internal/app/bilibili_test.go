package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/bilibili"
)

// A collected 合集 keeps its creator and season id through the route and the scene's numeric target.
func TestBiliSeasonRouteRoundTrip(t *testing.T) {
	season := bilibili.Folder{ID: 9465322, Mid: 3747575452667567, Type: bilibili.FolderTypeSeason}
	ref := biliFolderRef(season)
	mid, id, ok := parseBiliSeasonRef(ref.ID)
	if !ok || mid != season.Mid || id != season.ID {
		t.Fatalf("season ref %q parsed as mid=%d season=%d ok=%v", ref.ID, mid, id, ok)
	}
	target, err := legacyID(ref)
	if err != nil || refFromID(target) != ref {
		t.Fatalf("scene target %d resolved to %+v (err=%v), want %+v", target, refFromID(target), err, ref)
	}
	plain := bilibili.Folder{ID: 9465322, Type: 11}
	if _, _, ok := parseBiliSeasonRef(biliFolderRef(plain).ID); ok {
		t.Fatal("a favourite folder's media id was read as a season")
	}
}

// The Bilibili account row shows the signed-in listener's name and opens account settings.
func TestBiliAccountRowShowsProfileAndOpensSettings(t *testing.T) {
	asPhone(t)
	a, reg := sourceSwitchTestApp(t)
	if err := reg.SetActive(context.Background(), source.SourceBilibili); err != nil {
		t.Fatal(err)
	}
	a.bili.user = &source.User{Ref: source.Ref{Source: source.SourceBilibili, ID: "42"}, Name: "小电视"}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(220).Children(func() { a.accountRow(c) })
	}, 220, 80)
	tt.Frame()
	node, ok := tt.AccessByRole(ui.RoleButton, "小电视")
	if !ok {
		t.Fatal("the Bilibili account name is missing from the sidebar row")
	}
	tt.ClickAt(node.Bounds.X+node.Bounds.W/2, node.Bounds.Y+node.Bounds.H/2)
	tt.Frame()
	if a.route.page != pageSettings || a.route.section != settingsAccount {
		t.Fatalf("account row opened page=%v section=%d, want account settings", a.route.page, a.route.section)
	}
}
