package app

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// Clicking items and navigating submenus with the keyboard in the floating menu
// (used by the Mini Player and Desktop Lyrics windows) runs the action and closes cleanly.
func TestFloatingMenuClicksAndKeyboardNavigation(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.postHook = func(fn func()) { fn() }
	a.pl.Cue([]spotify.Track{{ID: "t1", Name: "深海少女", Artists: []spotify.Artist{{Name: "Yuuyu"}}, Duration: 220000}})

	closed := false
	items := a.buildMiniMenuItems()
	s := &floatingMenuSession{
		app:        a,
		items:      items,
		rowHandles: make([]ui.Handle, len(items)),
		hiRoot:     -1,
		subIdx:     -1,
		hiSub:      -1,
		onClose:    func() { closed = true },
	}
	a.floatMenu = s

	tt := ui.NewTester(s.rootView, 260, 420)
	tt.Frame()
	if err := tt.Click("封面卡片"); err != nil {
		t.Fatal(err)
	}
	if a.settings.effectiveMiniStyle() != miniStyleCard {
		t.Fatalf("mini style = %q, want %q", a.settings.effectiveMiniStyle(), miniStyleCard)
	}
	if !closed || !s.closed {
		t.Fatal("clicking floating menu item did not close session")
	}

	// Open a fresh session and drive submenu navigation via keyboard.
	closed = false
	items = a.buildMiniMenuItems()
	s2 := &floatingMenuSession{
		app:        a,
		items:      items,
		rowHandles: make([]ui.Handle, len(items)),
		hiRoot:     -1,
		subIdx:     -1,
		hiSub:      -1,
		onClose:    func() { closed = true },
	}
	a.floatMenu = s2
	tt2 := ui.NewTester(s2.rootView, 260, 420)
	tt2.Frame()

	// Move highlight down to "进度条样式", open submenu with Right, pick "呼吸光珠".
	for range len(items) {
		tt2.Key(0, ui.KeyDown)
		tt2.Frame()
		if s2.hiRoot >= 0 && items[s2.hiRoot].label == "进度条样式" {
			break
		}
	}
	if s2.hiRoot < 0 || items[s2.hiRoot].label != "进度条样式" {
		t.Fatalf("did not highlight 进度条样式: hiRoot=%d", s2.hiRoot)
	}
	tt2.Key(0, ui.KeyRight)
	tt2.Frame()
	if s2.subIdx != s2.hiRoot || !s2.inSub {
		t.Fatalf("Right did not open submenu: subIdx=%d inSub=%v", s2.subIdx, s2.inSub)
	}
	// Escape closes submenu first without closing root.
	tt2.Key(0, ui.KeyEscape)
	tt2.Frame()
	if s2.subIdx != -1 || s2.closed {
		t.Fatalf("Escape should close submenu only: subIdx=%d closed=%v", s2.subIdx, s2.closed)
	}
	// Reopen submenu, move to "呼吸光珠", and press Enter.
	tt2.Key(0, ui.KeyRight)
	tt2.Frame()
	for range 6 {
		if s2.hiSub >= 0 && items[s2.subIdx].submenu[s2.hiSub].label == "呼吸光珠" {
			break
		}
		tt2.Key(0, ui.KeyDown)
		tt2.Frame()
	}
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	if got := a.settings.effectiveProgressStyle(); got != progressStylePulse {
		t.Fatalf("progress style = %q, want %q", got, progressStylePulse)
	}
	if !closed || !s2.closed {
		t.Fatal("Enter on submenu item did not close floating menu")
	}
}

// Mini player track floating menu snapshots the track playing when opened so
// advancing playback before clicking an item still acts on the original track.
func TestFloatingMenuMiniTrackSnapshot(t *testing.T) {
	prevCopy := copyText
	var copied string
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = prevCopy }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.postHook = func(fn func()) { fn() }
	a.pl.Cue([]spotify.Track{
		{ID: "tA", Name: "Song A", Artists: []spotify.Artist{{Name: "Artist A"}}},
		{ID: "tB", Name: "Song B", Artists: []spotify.Artist{{Name: "Artist B"}}},
	})
	items := a.buildMiniTrackMenuItems(a.pl.Current())
	a.pl.Next()

	s := &floatingMenuSession{
		app:        a,
		items:      items,
		rowHandles: make([]ui.Handle, len(items)),
		hiRoot:     -1,
		subIdx:     -1,
		hiSub:      -1,
	}
	tt := ui.NewTester(s.rootView, 240, 260)
	tt.Frame()
	if err := tt.Click("复制歌名和歌手"); err != nil {
		t.Fatal(err)
	}
	if copied != "Song A - Artist A" {
		t.Fatalf("copied %q, want Song A - Artist A", copied)
	}
}

// Regression: moving the pointer downward from one floating menu item to the
// next previously painted both items red in the same frame because hiRoot was
// updated mid-loop after the earlier row had already been styled.
func TestFloatingMenuHoverHighlightsOnlyOneItem(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.postHook = func(fn func()) { fn() }
	a.pl.Cue([]spotify.Track{{ID: "t1", Name: "深海少女", Artists: []spotify.Artist{{Name: "Yuuyu"}}, Duration: 220000}})

	items := a.buildMiniMenuItems()
	s := &floatingMenuSession{
		app:        a,
		items:      items,
		rowHandles: make([]ui.Handle, len(items)),
		hiRoot:     -1,
		subIdx:     -1,
		hiSub:      -1,
	}
	tt := ui.NewTester(s.rootView, 260, 420)
	tt.Frame()

	barRect, ok1 := tt.Find("紧凑长条")
	cardRect, ok2 := tt.Find("封面卡片")
	if !ok1 || !ok2 {
		t.Fatalf("items not found: ok1=%v ok2=%v", ok1, ok2)
	}
	isAccent := func(img *image.RGBA, r ui.Rect) bool {
		// Sample left edge of row pill (clear of checkmark/text) for red accent fill.
		x := int(r.X + 4)
		y := int(r.Y + r.H/2)
		c := img.RGBAAt(x, y)
		return c.R > 190 && c.G < 95 && c.B < 95
	}

	// Hover "紧凑长条" first (check immediately after Move without an extra Frame).
	tt.Move(barRect.X+barRect.W/2, barRect.Y+barRect.H/2)
	img1 := tt.Image()
	if !isAccent(img1, barRect) || isAccent(img1, cardRect) {
		t.Fatalf("after hovering 紧凑长条: barAccent=%v cardAccent=%v", isAccent(img1, barRect), isAccent(img1, cardRect))
	}

	// Move downward to "封面卡片": ONLY "封面卡片" may be highlighted on the very
	// first painted frame, never both.
	tt.Move(cardRect.X+cardRect.W/2, cardRect.Y+cardRect.H/2)
	img2 := tt.Image()
	if isAccent(img2, barRect) || !isAccent(img2, cardRect) {
		t.Fatalf("after moving to 封面卡片: barAccent=%v cardAccent=%v", isAccent(img2, barRect), isAccent(img2, cardRect))
	}

	// Moving pointer outside the menu clears the highlight immediately.
	tt.Move(1, 1)
	img3 := tt.Image()
	if isAccent(img3, barRect) || isAccent(img3, cardRect) {
		t.Fatalf("after leaving menu: barAccent=%v cardAccent=%v", isAccent(img3, barRect), isAccent(img3, cardRect))
	}
}

// With NM_FRAMES set, saves light and dark renderings of the floating mini
// player menu and its progress-style submenu for visual inspection.
func TestFloatingMenuFrames(t *testing.T) {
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

	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.pl.Cue([]spotify.Track{{ID: "t1", Name: "深海少女", Artists: []spotify.Artist{{Name: "Yuuyu"}}, Duration: 220000}})
		items := a.buildMiniMenuItems()
		s := &floatingMenuSession{
			app:        a,
			items:      items,
			rowHandles: make([]ui.Handle, len(items)),
			hiRoot:     -1,
			subIdx:     -1,
			hiSub:      -1,
		}
		suffix := "light"
		if dark {
			suffix = "dark"
		}

		tt := ui.NewTester(s.rootView, 240, 340)
		tt.SetDark(dark)
		tt.Frame()
		// Highlight "进度条样式" to inspect active accent pill + submenu arrow.
		for i, it := range items {
			if it.label == "进度条样式" {
				s.hiRoot = i
				s.subIdx = i
				break
			}
		}
		tt.Frame()
		save("float-mini-root-"+suffix+".png", tt.Image())

		ttSub := ui.NewTester(s.subView, 220, 260)
		ttSub.SetDark(dark)
		s.hiSub = 2
		ttSub.Frame()
		save("float-mini-sub-"+suffix+".png", ttSub.Image())
	}
}
