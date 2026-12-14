package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/spotify"
)

// Offscreen shelves and sidebar rows used to decode every cover at startup and keep refreshing its cache entry.
func TestCoversFollowScroll(t *testing.T) {
	t.Run("shelves", func(t *testing.T) { checkCoverScroll(t, 10, 400, false) })
	t.Run("sidebar", func(t *testing.T) { checkCoverScroll(t, 60, 80, true) })
}

func checkCoverScroll(t *testing.T, count, px int, sidebar bool) {
	a := newTestApp()
	sections := testSections(count)
	now := time.Unix(1e9, 0)
	a.art.now, a.art.swept = func() time.Time { return now }, now
	// Seed the cache so a lookup only marks the cover used, without fetching it.
	covers := make([]*artwork, len(sections))
	for i, section := range sections {
		pl := section.Items[0].List
		pl.CoverURL = fmt.Sprintf("https://example.invalid/cover/%d", i)
		covers[i] = &artwork{used: now.Add(-time.Second)}
		a.art.art[spotify.Sized(pl.CoverURL, px)] = covers[i]
	}
	var page ui.ScrollState
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).TrackScroll(&page).Padding(0, 20, 0, 260).Children(func() {
			for i := range sections {
				if sidebar {
					a.myPlaylist(c, sections[i].Items[0].List, true, false, false, 0, 0)
				} else {
					a.shelf(c.Key(i), &sections[i])
				}
			}
		})
	}, 1100, 800)
	tt.Frame()
	tt.Frame()
	first, last := covers[0], covers[len(covers)-1]
	if first.used != now || last.used == now {
		t.Fatal("the first viewport should request only nearby covers")
	}
	tt.Wheel(600, 400, 0, 6000)
	tt.Advance(time.Second)
	now = now.Add(time.Second)
	tt.Frame()
	tt.Frame()
	if last.used != now || first.used == now {
		t.Fatalf("cover requests did not follow scrolling to %v of %v", page.Y, page.MaxY)
	}
}

// Shelf arrows and horizontal wheel input expose later cards without moving another shelf or opening a card.
func TestHomeShelvesScrollIndependently(t *testing.T) {
	a := newTestApp()
	sections := testSections(2)
	for index := range sections {
		sections[index].Items = nil
		for card := 0; card < 12; card++ {
			list := &spotify.Playlist{ID: fmt.Sprintf("spotify:playlist:%d-%d", index, card), Name: fmt.Sprintf("歌单 %d-%d", index, card)}
			sections[index].Items = append(sections[index].Items, spotify.HomeItem{List: list})
		}
		sections[index].Total = 12
	}
	var bounds ui.Rect
	var page ui.ScrollState
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).TrackScroll(&page).Padding(20, 20, 20, 260).Children(func() {
			for index := range sections {
				a.shelf(c.Key(index), &sections[index])
			}
			ui.Box(c).Height(500)
		})
		if state := a.homeShelves[":"+sectionKey(&sections[0])]; state != nil {
			bounds = state.Bounds(c)
		}
	}, 1100, 800)
	tt.Frame()
	tt.Frame()
	first := a.homeShelves[":"+sectionKey(&sections[0])]
	second := a.homeShelves[":"+sectionKey(&sections[1])]
	if first.MaxX <= 0 || second.MaxX <= 0 {
		t.Fatal("cards were truncated instead of placed in a scrollable row")
	}
	if err := tt.Click("分区 0：向右滑动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if first.X <= 0 || second.X != 0 || a.next != nil {
		t.Fatal("arrow did not scroll just its own shelf")
	}
	if err := tt.Click("分区 0：向左滑动"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if first.X > 1 {
		t.Fatalf("left arrow did not return: %v", first.X)
	}
	tt.Scroll(bounds.X+bounds.W/2, bounds.Y+40, 200, 0)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if first.X <= 0 || second.X != 0 || a.next != nil {
		t.Fatal("horizontal wheel did not scroll independently")
	}
	first.X = first.MaxX
	tt.Frame()
	before := first.X
	tt.Click("分区 0：向右滑动")
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if first.X > first.MaxX || first.X != before {
		t.Fatal("right boundary was not respected")
	}
	if err := tt.Click("歌单 0-11"); err != nil {
		t.Fatal(err)
	}
	if a.next == nil {
		t.Fatal("later card did not open after scrolling")
	}
	a.next = nil
	tt.Scroll(bounds.X+bounds.W/2, bounds.Y+40, 0, 200)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if page.Y <= 0 || first.X != before {
		t.Fatal("vertical wheel did not continue scrolling the page")
	}
}
