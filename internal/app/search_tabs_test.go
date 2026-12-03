package app

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// TestSearchTabsLazyLoadAndCache checks that switching search source tabs
// lazily fetches NetEase and QQ Music results only when selected and reuses
// cached results when switching back to a tab for the same query.
func TestSearchTabsLazyLoadAndCache(t *testing.T) {
	var (
		mu       sync.Mutex
		neCalls  int
		qqCalls  int
		queued   []func()
		postDone = make(chan struct{}, 4)
	)
	origNE := searchNetEaseTracks
	origQQ := searchQQTracks
	origPost := searchPost
	defer func() {
		searchNetEaseTracks = origNE
		searchQQTracks = origQQ
		searchPost = origPost
	}()

	searchNetEaseTracks = func(_ context.Context, q string, _ int) ([]spotify.Track, error) {
		mu.Lock()
		neCalls++
		mu.Unlock()
		return []spotify.Track{
			{ID: "netease:101", Name: q + " (网易云)", Artists: []spotify.Artist{{Name: "周杰伦"}}, Duration: 269000},
		}, nil
	}
	searchQQTracks = func(_ context.Context, _ string, q string, _ int) ([]spotify.Track, error) {
		mu.Lock()
		qqCalls++
		mu.Unlock()
		return []spotify.Track{
			{ID: "qq:mid001", Name: q + " (QQ)", Artists: []spotify.Artist{{Name: "周杰伦"}}, Duration: 269000},
		}, nil
	}
	searchPost = func(_ *app, fn func()) {
		mu.Lock()
		queued = append(queued, fn)
		mu.Unlock()
		select {
		case postDone <- struct{}{}:
		default:
		}
	}

	drain := func() {
		select {
		case <-postDone:
		case <-time.After(3 * time.Second):
			t.Fatalf("timed out waiting for search callback")
		}
		mu.Lock()
		fns := queued
		queued = nil
		mu.Unlock()
		for _, fn := range fns {
			fn()
		}
	}

	a := newTestApp()
	a.route = route{page: pageSearch}
	a.searched = "晴天"
	a.searchSpotifyLoaded = true
	a.results = []spotify.Track{
		{ID: "sp1", Name: "晴天", Artists: []spotify.Artist{{Name: "周杰伦"}}, Duration: 269000},
	}

	tt := ui.NewTester(a.view, 1100, 800)
	tt.Frame()
	if neCalls != 0 || qqCalls != 0 {
		t.Fatalf("expected 0 NetEase/QQ calls on Spotify tab, got ne=%d qq=%d", neCalls, qqCalls)
	}

	click(t, tt, "网易云")
	drain()
	tt.Frame()
	if a.searchTab != searchSourceNetEase || neCalls != 1 || len(a.searchNetEase.tracks) != 1 {
		t.Fatalf("after clicking 网易云: tab=%v neCalls=%d tracks=%d", a.searchTab, neCalls, len(a.searchNetEase.tracks))
	}

	click(t, tt, "QQ 音乐")
	drain()
	tt.Frame()
	if a.searchTab != searchSourceQQ || qqCalls != 1 || len(a.searchQQ.tracks) != 1 {
		t.Fatalf("after clicking QQ 音乐: tab=%v qqCalls=%d tracks=%d", a.searchTab, qqCalls, len(a.searchQQ.tracks))
	}

	// Switching back to NetEase for the same query should reuse cached results.
	click(t, tt, "网易云")
	tt.Frame()
	if a.searchTab != searchSourceNetEase || neCalls != 1 {
		t.Fatalf("expected cached NetEase tab with neCalls=1, got tab=%v neCalls=%d", a.searchTab, neCalls)
	}
}

// TestSearchTabsReorderAndDefaultPersists checks that reordering search tabs
// persists in settings and makes the first tab the default for new searches.
func TestSearchTabsReorderAndDefaultPersists(t *testing.T) {
	origQQ := searchQQTracks
	origPost := searchPost
	defer func() {
		searchQQTracks = origQQ
		searchPost = origPost
	}()

	qqQueries := make(chan string, 4)
	searchQQTracks = func(_ context.Context, _ string, q string, _ int) ([]spotify.Track, error) {
		qqQueries <- q
		return nil, nil
	}
	searchPost = func(_ *app, fn func()) { fn() }

	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.route = route{page: pageSearch}
	a.searched = "夜曲"

	a.setDefaultSearchSource(searchSourceQQ)
	want := []searchSource{searchSourceQQ, searchSourceSpotify, searchSourceNetEase}
	if got := a.settings.orderedSearchSources(); !slices.Equal(got, want) {
		t.Fatalf("expected order %v, got %v", want, got)
	}
	if a.searchTab != searchSourceQQ {
		t.Fatalf("expected active tab to switch to QQ, got %v", a.searchTab)
	}
	select {
	case got := <-qqQueries:
		if got != "夜曲" {
			t.Fatalf("expected initial QQ query 夜曲, got %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for initial QQ query")
	}

	// Move Spotify left (swap with QQ -> Spotify first again).
	a.moveSearchSource(searchSourceSpotify, -1)
	want2 := []searchSource{searchSourceSpotify, searchSourceQQ, searchSourceNetEase}
	if got := a.settings.orderedSearchSources(); !slices.Equal(got, want2) {
		t.Fatalf("expected order %v after move left, got %v", want2, got)
	}

	// Set QQ as default again and start a fresh search from Home: should land on QQ.
	a.setDefaultSearchSource(searchSourceQQ)
	a.route = route{page: pageHome}
	a.search("稻香")
	if a.searchTab != searchSourceQQ {
		t.Fatalf("expected fresh search from Home to default to QQ, got %v", a.searchTab)
	}
	select {
	case got := <-qqQueries:
		if got != "稻香" {
			t.Fatalf("expected QQ search for 稻香, got %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for QQ search for 稻香")
	}
}

// TestSearchTabsDragReorderAndStickyScroll verifies dragging a search source
// pill horizontally reorders the tabs and that the tabs remain pinned at the
// top after scrolling down a long search result list.
func TestSearchTabsDragReorderAndStickyScroll(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.route = route{page: pageSearch}
	a.searched = "初音未来"
	a.searchSpotifyLoaded = true
	for i := range 30 {
		a.results = append(a.results, spotify.Track{
			ID:       "sp-" + string(rune('a'+i%26)),
			Name:     "Song",
			Artists:  []spotify.Artist{{Name: "Artist"}},
			Duration: 180000,
		})
	}

	tt := ui.NewTester(a.view, 1100, 700)
	tt.Frame()
	tt.Frame()

	qqRect, ok := tt.Find("QQ 音乐")
	if !ok {
		t.Fatalf("could not find QQ 音乐 tab")
	}
	spRect, ok := tt.Find("Spotify")
	if !ok {
		t.Fatalf("could not find Spotify tab")
	}

	// Drag QQ 音乐 left past 网易云 and Spotify into the first slot.
	y := qqRect.Y + qqRect.H/2
	tt.Press(qqRect.X+qqRect.W/2, y)
	tt.Move(qqRect.X-30, y)
	tt.Frame()
	tt.Move(spRect.X+4, y)
	tt.Frame()
	tt.Release(spRect.X+4, y)
	tt.Frame()

	want := []searchSource{searchSourceQQ, searchSourceSpotify, searchSourceNetEase}
	if got := a.settings.orderedSearchSources(); !slices.Equal(got, want) {
		t.Fatalf("after drag left, expected order %v, got %v", want, got)
	}

	// Scroll down far past the heading; tabs must stay pinned and visible.
	a.trackList.ScrollTo(20, ui.Start)
	tt.Frame()
	pinnedRect, ok := tt.Find("QQ 音乐")
	if !ok || pinnedRect.Y < 0 || pinnedRect.Y > 120 {
		t.Fatalf("expected QQ 音乐 tab pinned near top after scrolling, got ok=%v rect=%+v", ok, pinnedRect)
	}

	// Switching to another tab resets scroll back to top.
	a.searchNetEase = searchExternalState{
		query:  "初音未来",
		loaded: true,
		tracks: []spotify.Track{{ID: "netease:1", Name: "NE Song", Duration: 180000}},
	}
	click(t, tt, "网易云")
	tt.Frame()
	if off, visible := a.trackHeaderOffset(); !visible || off > 1 {
		t.Fatalf("expected tab switch to reset scroll to top, got visible=%v offset=%v", visible, off)
	}
}

// TestSpotifySearchSectionToggles verifies that toggling the album, playlist,
// and podcast switches in Settings hides those sections on the Spotify search tab.
func TestSpotifySearchSectionToggles(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.found = []spotify.ArtistCard{{ID: "ar1", Name: "Demo Artist"}}
	a.foundAlbums = []spotify.Playlist{{ID: "spotify:album:a1", Name: "Demo Album"}}
	a.foundLists = []spotify.Playlist{{ID: "spotify:playlist:p1", Name: "Demo Playlist"}}
	a.foundShows = []spotify.Playlist{{ID: "spotify:show:s1", Name: "Demo Podcast"}}
	a.results = []spotify.Track{{ID: "sp1", Name: "Demo Song", Duration: 180000}}
	a.searched = "Demo"
	a.searchSpotifyLoaded = true

	// Toggle all four switches off in Settings.
	st := settingsTester(a)
	click(t, st, "Spotify 搜索显示艺人")
	click(t, st, "Spotify 搜索显示专辑")
	click(t, st, "Spotify 搜索显示歌单")
	click(t, st, "Spotify 搜索显示播客")
	if !a.settings.SearchHideArtists || !a.settings.SearchHideAlbums || !a.settings.SearchHidePlaylists || !a.settings.SearchHideShows {
		t.Fatalf("expected all 4 hide flags true, got artists=%v albums=%v lists=%v shows=%v",
			a.settings.SearchHideArtists, a.settings.SearchHideAlbums, a.settings.SearchHidePlaylists, a.settings.SearchHideShows)
	}

	a.route = route{page: pageSearch}
	a.searchTab = searchSourceSpotify
	tt := ui.NewTester(a.view, 1100, 800)
	tt.Frame()
	for _, hidden := range []string{"Demo Artist", "Demo Album", "Demo Playlist", "Demo Podcast"} {
		if _, found := tt.Find(hidden); found {
			t.Fatalf("expected %q hidden when disabled in settings", hidden)
		}
	}
	if _, found := tt.Find("Demo Song"); !found {
		t.Fatalf("expected Demo Song to remain visible")
	}

	// Clicking the quick-toggle pill on the search page re-enables Artists immediately.
	click(t, tt, "筛选艺人")
	tt.Frame()
	if a.settings.SearchHideArtists {
		t.Fatalf("expected SearchHideArtists false after clicking 筛选艺人")
	}
	if _, found := tt.Find("Demo Artist"); !found {
		t.Fatalf("expected Demo Artist visible after re-enabling on search page")
	}
}
