package app

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// Bottom player-bar menus (progress bar style and Fusion lyrics) both open above
// their buttons inside the window rather than spilling downward off the window.
func TestBottomBarMenusOpenAboveButtons(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]spotify.Track{{ID: "t1", Name: "深海少女", Artists: []spotify.Artist{{Name: "Yuuyu"}}, Duration: 220000}})

	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()

	// Progress style menu opens above the sparkles button and updates the style.
	styleBtn, ok := tt.Find("进度条样式")
	if !ok {
		t.Fatal("progress style button not found")
	}
	if err := tt.Click("进度条样式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	firstStyle, ok1 := tt.Find("极光扫光")
	lastStyle, ok2 := tt.Find("经典极简")
	if !ok1 || !ok2 {
		t.Fatalf("progress style menu items not rendered: ok1=%v ok2=%v menu=%q", ok1, ok2, tt.Menu())
	}
	if firstStyle.Y < 0 || lastStyle.Y+lastStyle.H > styleBtn.Y {
		t.Fatalf("progress style menu should open above button: first=%+v last=%+v btn=%+v", firstStyle, lastStyle, styleBtn)
	}
	if err := tt.ChooseMenuItem("呼吸光珠"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.settings.effectiveProgressStyle(); got != progressStylePulse {
		t.Fatalf("progress style = %q, want %q", got, progressStylePulse)
	}

	// Fusion lyrics menu also opens above its bottom-bar button inside the window.
	fusionBtn, ok := tt.Find("Fusion 双语歌词")
	if !ok {
		t.Fatal("fusion button not found")
	}
	if err := tt.Click("Fusion 双语歌词"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	fusionItem, ok := tt.Find("内部双语歌词面板")
	if !ok {
		t.Fatalf("fusion menu item not rendered: menu=%q", tt.Menu())
	}
	if fusionItem.Y < 0 || fusionItem.Y+fusionItem.H > fusionBtn.Y {
		t.Fatalf("fusion menu should open above button: item=%+v btn=%+v", fusionItem, fusionBtn)
	}
	if err := tt.ChooseMenuItem("内部双语歌词面板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.FusionPanel {
		t.Fatal("choosing fusion menu item did not open panel")
	}
}

// Right-clicking a track inside a hybrid playlist names that playlist in the
// remove item ("从「想听的歌」移除") and removes it only from that playlist.
func TestHybridTrackMenuRemoveNamesCurrentPlaylist(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.hybridStore = loadHybridPlaylistsFrom(filepath.Join(t.TempDir(), "hybrid.json"))
	wantList := a.createHybridPlaylist("想听的歌", nil)
	otherList := a.createHybridPlaylist("通勤混播", nil)
	tr := spotify.Track{
		ID:       "t-deep-sea",
		Name:     "深海少女",
		Artists:  []spotify.Artist{{Name: "Yuuyu"}},
		Duration: 220000,
	}
	a.addToHybrid(wantList.ID, &tr)
	a.addToHybrid(otherList.ID, &tr)
	a.route = route{page: pagePlaylist, playlist: wantList.ID}

	tt := ui.NewTester(a.view, 1200, 860)
	tt.Frame()
	if err := tt.RightClick("深海少女"); err != nil {
		t.Fatal(err)
	}
	items := tt.Menu()
	if slices.Contains(items, "从混合歌单移除") {
		t.Fatalf("menu still shows ambiguous generic remove label: %q", items)
	}
	if err := tt.ChooseMenuItem("从「想听的歌」移除"); err != nil {
		t.Fatalf("%v; menu=%q", err, items)
	}
	tt.Frame()

	if got := len(a.playlists[wantList.ID].Tracks); got != 0 {
		t.Fatalf("tracks left in 想听的歌 = %d, want 0", got)
	}
	if got := len(a.playlists[otherList.ID].Tracks); got != 1 {
		t.Fatalf("tracks left in 通勤混播 = %d, want 1", got)
	}
}

// Long hybrid playlist names are truncated cleanly for the menu label with the
// full name kept in the tooltip, while empty names fall back safely.
func TestRemoveFromHybridLabel(t *testing.T) {
	if label, tip := removeFromHybridLabel(""); label != "从当前混合歌单移除" || tip != "" {
		t.Fatalf("empty: label=%q tip=%q", label, tip)
	}
	if label, tip := removeFromHybridLabel("想听的歌"); label != "从「想听的歌」移除" || tip != "" {
		t.Fatalf("short: label=%q tip=%q", label, tip)
	}
	long := "这是一个非常非常长的自定义本机混合歌单名称"
	label, tip := removeFromHybridLabel(long)
	if label != "从「这是一个非常非常长的自定义本…」移除" {
		t.Fatalf("long label = %q", label)
	}
	if tip != "从混合歌单「"+long+"」移除" {
		t.Fatalf("long tip = %q", tip)
	}
}

// With NM_FRAMES set, saves screenshots of the unified popup menus alongside
// the credits hover card in light and dark themes for visual review.
func TestMenuUnifiedFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	save := func(name string, img *image.RGBA) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	for _, cfg := range []struct {
		suffix string
		dark   bool
		glass  bool
	}{
		{"light-glass", false, true},
		{"light-classic", false, false},
		{"dark-glass", true, true},
	} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.Glass = cfg.glass
		a.hybridStore = loadHybridPlaylistsFrom(filepath.Join(t.TempDir(), "hybrid.json"))
		wantList := a.createHybridPlaylist("想听的歌", nil)
		otherList := a.createHybridPlaylist("深夜循环", nil)
		tr := spotify.Track{
			ID:       "t1",
			Name:     "深海少女 -deep sea girl-",
			Artists:  []spotify.Artist{{Name: "Yuuyu"}, {Name: "Hatsune Miku"}},
			Album:    spotify.Album{Name: "Shinkaisyouzyo"},
			Duration: 220000,
		}
		a.addToHybrid(wantList.ID, &tr)
		a.addToHybrid(otherList.ID, &tr)
		a.barCredits = map[string][]spotify.Credit{
			"t1": {
				{Name: "黄文广", Roles: []string{"Lyricist"}},
				{Name: "黎允文", Roles: []string{"Composer"}},
			},
		}
		a.pl.Cue([]spotify.Track{tr})
		a.route = route{page: pagePlaylist, playlist: wantList.ID}

		tt := ui.NewTester(a.view, 1200, 820)
		tt.SetDark(cfg.dark)
		tt.Frame()

		// 1. Progress style menu (bottom bar, upward)
		if err := tt.Click("进度条样式"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		save("menu-progress-"+cfg.suffix+".png", tt.Image())
		tt.CloseMenu()

		// 2. Fusion lyrics menu (bottom bar, upward)
		if err := tt.Click("Fusion 双语歌词"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		save("menu-fusion-"+cfg.suffix+".png", tt.Image())
		tt.CloseMenu()

		// 3. Playlist cover menu
		if err := tt.Click("更换歌单封面"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		save("menu-cover-"+cfg.suffix+".png", tt.Image())
		tt.CloseMenu()

		// 4. Track right-click context menu in hybrid playlist
		if err := tt.RightClick("深海少女 -deep sea girl-"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		save("menu-track-"+cfg.suffix+".png", tt.Image())
		tt.CloseMenu()

		// 5. Credits hover card for side-by-side comparison
		infoRect, ok := tt.Find("打开正在播放")
		if ok {
			tt.Move(infoRect.X+24, infoRect.Y+infoRect.H/2)
			tt.Frame()
			tt.Advance(250 * time.Millisecond)
			tt.Frame()
			save("menu-credits-"+cfg.suffix+".png", tt.Image())
		}
	}
}
