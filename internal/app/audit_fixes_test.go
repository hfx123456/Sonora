package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

func TestPlaylistPlayEntryRespectsSort(t *testing.T) {
	a := newTestApp()
	pl := &spotify.Playlist{
		ID:   "spotify:playlist:sort-entry",
		Name: "Sorted List",
		Tracks: []spotify.Track{
			{ID: "t-z", Name: "Zulu", Artists: []spotify.Artist{{Name: "A"}}},
			{ID: "t-a", Name: "Alpha", Artists: []spotify.Artist{{Name: "B"}}},
		},
	}
	a.playlists[pl.ID] = pl
	a.playlistSorts = map[string]playlistSort{pl.ID: playlistByTitle}

	// Home card play button calls loadPlaylist(id, true) -> requestPlaylist -> playPlaylist.
	a.loadPlaylist(pl.ID, true)
	cur := a.pl.Current()
	if cur == nil || cur.Name != "Alpha" {
		t.Fatalf("cached loadPlaylist played %+v, want Alpha", cur)
	}

	// Freshly fetched playlist via receivePlaylist(thenPlay=true) must also follow user sort.
	delete(a.playlists, pl.ID)
	a.receivePlaylist(pl.ID, pl, nil, true, time.Now())
	cur = a.pl.Current()
	if cur == nil || cur.Name != "Alpha" {
		t.Fatalf("receivePlaylist played %+v, want Alpha", cur)
	}
}

func TestFilterLocalScopeCachesResult(t *testing.T) {
	a := newTestApp()
	ordered := []spotify.Track{
		{ID: "loc:1", Name: "Local 1", LocalPath: "/a.mp3"},
		{ID: "cloud:1", Name: "Cloud 1", CloudURL: "https://dav.example/1.mp3"},
		{ID: "cloud:2", Name: "Cloud 2", CloudURL: "https://dav.example/2.mp3"},
	}
	a.localScope = 2

	first := a.filterLocalScope(ordered)
	second := a.filterLocalScope(ordered)
	if len(first) != 2 || len(second) != 2 {
		t.Fatalf("got lens (%d, %d), want (2, 2)", len(first), len(second))
	}
	if &first[0] != &second[0] {
		t.Fatal("filterLocalScope should reuse cached slice across repaints")
	}

	a.localScope = 1
	localOnly := a.filterLocalScope(ordered)
	if len(localOnly) != 1 || localOnly[0].ID != "loc:1" {
		t.Fatalf("local scope got %+v, want only loc:1", localOnly)
	}
}

func TestDefaultSettingsStartupAnimation(t *testing.T) {
	if !defaultSettings().StartupAnimation {
		t.Fatal("StartupAnimation should be enabled by default")
	}
}

func TestToggleLikeUpdatesLikedPlaylistWithoutWiping(t *testing.T) {
	done := make(chan struct{}, 2)
	prevLike := likeSong
	likeSong = func(string, bool) error { done <- struct{}{}; return nil }
	defer func() { likeSong = prevLike }()

	a := newTestApp()
	a.playlists[spotify.LikedURI] = &spotify.Playlist{
		ID:         spotify.LikedURI,
		Name:       "我喜欢的音乐",
		TrackCount: 1,
		Tracks:     []spotify.Track{{ID: "old", Name: "Old Song"}},
	}
	tr := &spotify.Track{ID: "new", Name: "New Song"}

	a.toggleLike(tr)
	<-done
	pl := a.playlists[spotify.LikedURI]
	if pl == nil {
		t.Fatal("toggleLike wiped in-memory liked playlist instead of keeping it visible")
	}
	if len(pl.Tracks) != 2 || pl.Tracks[0].ID != "new" {
		t.Fatalf("after like: got %+v, want [new, old]", pl.Tracks)
	}

	a.toggleLike(tr)
	<-done
	pl = a.playlists[spotify.LikedURI]
	if pl == nil || len(pl.Tracks) != 1 || pl.Tracks[0].ID != "old" {
		t.Fatalf("after unlike: got %+v, want [old]", pl)
	}
}

// saveSession must be a no-op rather than panicking when quitting before player initialization.
func TestSaveSessionNilPlayerDoesNotPanic(t *testing.T) {
	a := &app{}
	a.saveSession()
}

// playbackTracker.matchesURI must continue matching the original track URI after binding a relinked Connect track.
func TestPlaybackTrackerMatchesRelinkedTrack(t *testing.T) {
	now := time.Now()
	pt := newPlaybackTracker(now)
	pt.start("spotify:track:orig123", "", "", 0, 180000, 0, 0, true, now)
	pt.bind("spotify:track:linked456", "orig123", "m1", "s1", 1000, 180000, 0, 0, true, now.Add(time.Second), false)
	if !pt.matchesURI("spotify:track:orig123") {
		t.Fatal("tracker should still match original URI after relinked bind")
	}
	if !pt.matchesURI("spotify:track:linked456") {
		t.Fatal("tracker should match relinked URI after bind")
	}
	if pt.matchesURI("spotify:track:other789") {
		t.Fatal("tracker should not match unrelated track URI")
	}
}

// resolveExternalFallback must not cache a 10-minute miss on transient search errors and must not search Spotify when primary provider returned 429.
func TestExternalFallbackTransientErrorAndPrimaryThrottle(t *testing.T) {
	a := newTestApp()
	tr := spotify.Track{
		ID:      "qq:001",
		Name:    "Test Song",
		Artists: []spotify.Artist{{Name: "Test Artist"}},
	}

	// Transient search error should not populate spotifyMissedUntil.
	searchCalls := 0
	_, err := a.resolveExternalFallback(
		context.Background(),
		"QQ 音乐",
		tr,
		spotify.ErrQQUnavailable,
		func(q string, limit int) ([]spotify.Track, error) {
			searchCalls++
			return nil, errors.New("network timeout")
		},
		func(uri string) (*spotify.Media, error) {
			return nil, errors.New("unused")
		},
	)
	if err == nil || searchCalls == 0 {
		t.Fatalf("expected fallback error after search attempt, err=%v calls=%d", err, searchCalls)
	}
	cache := a.externalCache()
	cache.mu.RLock()
	missed := cache.spotifyMissedUntil[tr.ID]
	cache.mu.RUnlock()
	if !missed.IsZero() {
		t.Fatalf("transient search error poisoned spotifyMissedUntil: %v", missed)
	}

	// Primary provider 429 should return Throttled directly without hammering Spotify search.
	searchCalls = 0
	primary429 := &spotify.Throttled{Wait: 15 * time.Second}
	_, err = a.resolveExternalFallback(
		context.Background(),
		"QQ 音乐",
		tr,
		primary429,
		func(q string, limit int) ([]spotify.Track, error) {
			searchCalls++
			return nil, nil
		},
		func(uri string) (*spotify.Media, error) {
			return nil, nil
		},
	)
	var thr *spotify.Throttled
	if !errors.As(err, &thr) || thr.Provider != "QQ 音乐" || thr.Wait != primary429.Wait {
		t.Fatalf("primary provider or wait lost: %v", err)
	}
	if searchCalls != 0 {
		t.Fatalf("expected 0 Spotify search calls on primary 429, got %d", searchCalls)
	}
}

// logFile.open must create missing parent directories on a fresh install.
func TestLogFileCreatesMissingParentDir(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nested", "sonora.log")
	lf := &logFile{path: p}
	defer func() {
		debug.SetCrashOutput(nil, debug.CrashOptions{})
		if lf.f != nil {
			lf.f.Close()
		}
	}()
	if _, err := lf.Write([]byte("hello\n")); err != nil {
		t.Fatalf("logFile.Write failed with missing parent dir: %v", err)
	}
}

// resolveQQPlayback must fall back to Spotify (and NetEase) when the direct QQ stream URL fails probing instead of passing a 403/404 URL to WebView2.
func TestQQUnusableDirectStreamFallsBackToSpotifyAndNetEase(t *testing.T) {
	prevQQ := fetchQQSongMedia
	prevNE := fetchNetEaseSongMedia
	prevSearch := searchSpotifyForQQ
	prevResolve := resolveSpotifyForQQ
	prevNESearch := searchNetEaseForQQ
	prevProbe := probeExternalMedia
	defer func() {
		fetchQQSongMedia = prevQQ
		fetchNetEaseSongMedia = prevNE
		searchSpotifyForQQ = prevSearch
		resolveSpotifyForQQ = prevResolve
		searchNetEaseForQQ = prevNESearch
		probeExternalMedia = prevProbe
	}()

	a := newTestApp()
	tr := (spotify.QQPlaylistTrack{
		MID:      "00dead",
		Name:     "VOiCE",
		Artists:  []string{"ラヴリーP"},
		Duration: 202000,
	}).ToTrack()

	fetchQQSongMedia = func(ctx context.Context, cookie, uin, mid string) (*spotify.Media, error) {
		return &spotify.Media{File: "https://isure.stream.qqmusic.qq.com/M80000dead.mp3"}, nil
	}
	probeExternalMedia = func(ctx context.Context, m *spotify.Media) error {
		if m != nil && m.File == "https://isure.stream.qqmusic.qq.com/M80000dead.mp3" {
			return errors.New("audio stream HTTP 403")
		}
		return nil
	}
	searchSpotifyForQQ = func(q string, limit int) ([]spotify.Track, error) {
		return nil, nil
	}
	searchNetEaseForQQ = func(track spotify.Track) []int64 {
		return []int64{424242}
	}
	fetchNetEaseSongMedia = func(ctx context.Context, cookie string, id int64) (*spotify.Media, error) {
		return &spotify.Media{File: "http://m701.music.126.net/voice.mp3", Duration: 202 * time.Second}, nil
	}

	m, err := a.resolveQQPlayback(context.Background(), tr)
	if err != nil || m == nil || m.File != "http://m701.music.126.net/voice.mp3" {
		t.Fatalf("expected NetEase cross-fallback after dead QQ stream & Spotify miss, got (%+v, %v)", m, err)
	}
	if got := a.trackSourceDisplay(&tr); got != "QQ 音乐（已切换 网易云）" {
		t.Fatalf("source display = %q, want QQ 音乐（已切换 网易云）", got)
	}
}

// addToHybrid must roll back memory state and show an error toast when saving the hybrid store fails.
func TestAddToHybridWriteFailureRollsBackAndShowsError(t *testing.T) {
	a := newTestApp()
	// Create a directory at the store file path so atomic rename/write fails on all platforms.
	badPath := filepath.Join(t.TempDir(), "hybrid-as-dir")
	if err := os.MkdirAll(badPath, 0o700); err != nil {
		t.Fatal(err)
	}
	pid := spotify.HybridPlaylistPrefix + "test1"
	a.hybridStore = hybridPlaylistStore{
		path: badPath,
		entries: []hybridPlaylistEntry{{
			ID:   pid,
			Name: "Test Hybrid",
		}},
	}
	a.refreshHybridPlaylists()

	a.addToHybrid(pid, &spotify.Track{ID: "sp-1", Name: "Song 1"})
	if len(a.hybridStore.entries[0].Tracks) != 0 {
		t.Fatalf("failed save left %d tracks in hybridStore", len(a.hybridStore.entries[0].Tracks))
	}
	if pl := a.playlists[pid]; pl != nil && len(pl.Tracks) != 0 {
		t.Fatalf("failed save left %d tracks in rendered playlist", len(pl.Tracks))
	}
	if a.toast == "已添加到混合歌单" || a.toast == "" {
		t.Fatalf("expected error toast on write failure, got %q", a.toast)
	}
}

// receivePlaylist for LikedURI must preserve newly liked tracks when a stale background refresh finishes.
func TestLikedRefreshPreservesPendingLikeInPlaylist(t *testing.T) {
	prevLike := likeSong
	likeDone := make(chan struct{}, 1)
	likeSong = func(string, bool) error {
		likeDone <- struct{}{}
		return nil
	}
	defer func() { likeSong = prevLike }()

	a := newTestApp()
	a.profile = &spotify.Profile{UserID: "u1"}
	a.playlists[spotify.LikedURI] = &spotify.Playlist{
		ID:         spotify.LikedURI,
		Name:       "我喜欢的音乐",
		TrackCount: 1,
		Tracks:     []spotify.Track{{ID: "old", Name: "Old"}},
	}

	askedBeforeLike := time.Now().Add(-2 * time.Second)
	a.toggleLike(&spotify.Track{ID: "fresh", Name: "Fresh"})
	<-likeDone

	// Stale background refresh that started before toggleLike returns without "fresh".
	stale := &spotify.Playlist{
		ID:         spotify.LikedURI,
		Name:       "我喜欢的音乐",
		TrackCount: 1,
		Tracks:     []spotify.Track{{ID: "old", Name: "Old"}},
	}
	a.receivePlaylist(spotify.LikedURI, stale, nil, false, askedBeforeLike)

	if !a.liked["fresh"] {
		t.Fatal("heart for fresh track was lost")
	}
	pl := a.playlists[spotify.LikedURI]
	if pl == nil || len(pl.Tracks) != 2 || pl.Tracks[0].ID != "fresh" {
		t.Fatalf("stale refresh dropped newly liked song from playlist: %+v", pl)
	}
}

// Mini player track menu must act on the song playing when the menu opened even if playback advances, and closing without choosing must release hover controls when the pointer leaves.
func TestMiniMenuSnapshotsTrackAndReleasesHoverOnDismiss(t *testing.T) {
	prevCopy := copyText
	var copied string
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = prevCopy }()

	a := newTestApp()
	a.settings.MiniStyle = miniStyleBar
	a.pl.Cue([]spotify.Track{
		{ID: "tA", Name: "Song A", Artists: []spotify.Artist{{Name: "Artist A"}}},
		{ID: "tB", Name: "Song B", Artists: []spotify.Artist{{Name: "Artist B"}}},
	})

	tester := ui.NewTester(a.miniView, miniBarW+miniShadowPad*2, miniBarH+miniShadowPad*2)
	// Hover compact bar to reveal transport controls and open "更多" while Song A is playing.
	tester.Move(float32(miniShadowPad+miniBarW/2), float32(miniShadowPad+miniBarH/2))
	tester.Advance(250 * time.Millisecond)
	if err := tester.Click("更多"); err != nil {
		t.Fatalf("Click 更多: %v", err)
	}
	// Advance playback to Song B while menu is open.
	a.pl.Next()
	if err := tester.ChooseMenuItem("复制歌名和歌手"); err != nil {
		t.Fatalf("ChooseMenuItem: %v", err)
	}
	if copied != "Song A - Artist A" {
		t.Fatalf("copied %q, want Song A - Artist A", copied)
	}

	// Open "更多" again, dismiss without choosing, then move pointer outside.
	tester.Move(float32(miniShadowPad+miniBarW/2), float32(miniShadowPad+miniBarH/2))
	tester.Advance(250 * time.Millisecond)
	if err := tester.Click("更多"); err != nil {
		t.Fatalf("Click 更多 (2nd): %v", err)
	}
	tester.CloseMenu()
	tester.Move(1, 1)
	tester.Advance(250 * time.Millisecond)
	if a.mini.menuOpen {
		t.Fatal("mini.menuOpen remained stuck true after closing menu and moving pointer outside")
	}
}

// Clicking "定位当前播放" in a playlist must scroll the track list to the currently playing track, clearing an active search filter if needed.
func TestPlaylistLocatePlayingScrollsToCurrentTrack(t *testing.T) {
	a := newTestApp()
	tracks := make([]spotify.Track, 60)
	for i := range tracks {
		tracks[i] = spotify.Track{
			ID:      "sp-" + string(rune('a'+i%26)) + "-" + time.Duration(i).String(),
			UID:     "u-" + time.Duration(i).String(),
			Name:    "Track",
			Artists: []spotify.Artist{{Name: "Artist"}},
		}
	}
	tracks[45].ID = "sp-wukong"
	tracks[45].UID = "u-wukong"
	tracks[45].Name = "悟空"

	pid := "spotify:playlist:locate-test"
	a.playlists[pid] = &spotify.Playlist{ID: pid, Name: "混合歌单", Tracks: tracks}
	a.route = route{page: pagePlaylist, playlist: pid}
	a.pl.Cue(tracks)
	a.pl.PlayQueue(tracks, 45)
	a.playlistQueries = map[string]string{pid: "no-match-filter"}

	tester := ui.NewTester(a.playlistPage, 1000, 700)
	if err := tester.Click("定位当前播放"); err != nil {
		t.Fatalf("Click 定位当前播放: %v", err)
	}
	if a.playlistQueries[pid] != "" {
		t.Fatalf("expected active search filter to clear on locate, got %q", a.playlistQueries[pid])
	}
	tester.Advance(16 * time.Millisecond)
	first, last := a.trackList.Visible()
	const wantListIdx = 45 + 1 // list index 0 is the playlist header
	if wantListIdx < first || wantListIdx > last {
		t.Fatalf("expected track list index %d to be visible after locate, got visible range [%d, %d]", wantListIdx, first, last)
	}
}

// The app previously started without wiring up the player's fallback and cooldown callbacks.
func TestSpotifyThrottleFallbackSwitchesToNetEaseAndQQ(t *testing.T) {
	a := newTestApp()
	a.configurePlaybackSources()
	if a.pl.OnSpotifyThrottle == nil || a.pl.ResolveSpotifyFallback == nil {
		t.Fatal("Spotify playback cannot use the alternative sources")
	}
	prevNESearch := searchNetEaseForSpotify
	prevNEFetch := fetchNetEaseSongMedia
	prevQQSearch := searchQQForSpotify
	prevQQFetch := fetchQQSongMedia
	prevProbe := probeExternalMedia
	defer func() {
		searchNetEaseForSpotify = prevNESearch
		fetchNetEaseSongMedia = prevNEFetch
		searchQQForSpotify = prevQQSearch
		fetchQQSongMedia = prevQQFetch
		probeExternalMedia = prevProbe
	}()

	tr := spotify.Track{
		ID:       "spotify:track:wukong",
		Name:     "悟空",
		Artists:  []spotify.Artist{{Name: "古巨基"}},
		Duration: 252000,
	}
	// NetEase candidate returns a dead stream; QQ Music candidate succeeds.
	searchNetEaseForSpotify = func(context.Context, spotify.Track) []int64 { return []int64{1001} }
	fetchNetEaseSongMedia = func(context.Context, string, int64) (*spotify.Media, error) {
		return &spotify.Media{File: "http://dead.example/ne.mp3", Duration: 252 * time.Second}, nil
	}
	searchQQForSpotify = func(context.Context, string, spotify.Track) []string { return []string{"00qqmid"} }
	fetchQQSongMedia = func(context.Context, string, string, string) (*spotify.Media, error) {
		return &spotify.Media{File: "http://ok.example/qq.m4a", Duration: 252 * time.Second}, nil
	}
	probeExternalMedia = func(_ context.Context, m *spotify.Media) error {
		if m.File == "http://dead.example/ne.mp3" {
			return errors.New("403 forbidden")
		}
		return nil
	}

	until := time.Now().Add(time.Hour)
	a.pl.OnSpotifyThrottle(until)
	m, err := a.pl.ResolveSpotifyFallback(context.Background(), tr)
	if err != nil || m == nil || m.File != "http://ok.example/qq.m4a" {
		t.Fatalf("expected QQ fallback stream after dead NetEase probe, got (%+v, %v)", m, err)
	}
	a.pl.Cue([]spotify.Track{tr})
	a.pl.SetMedia(m)
	if got := a.trackSourceDisplay(&tr); got != "Spotify（限流已切换 QQ 音乐）" {
		t.Fatalf("trackSourceDisplay = %q, want %q", got, "Spotify（限流已切换 QQ 音乐）")
	}
	a.pl.SetMedia(&spotify.Media{Manifest: "#EXTM3U"})
	if got := a.trackSourceDisplay(&tr); got != "Spotify" {
		t.Fatalf("returning to Spotify kept a stale fallback: %s", got)
	}
	cache := a.externalCache()
	cache.mu.RLock()
	cd := cache.spotifyCooldownUntil
	cache.mu.RUnlock()
	if !cd.Equal(until) {
		t.Fatalf("fallback changed Spotify retry deadline from %v to %v", until, cd)
	}
	// A second song from a mixed playlist used to bypass the cooldown by
	// following its cached Spotify URI or looking it up again.
	tr.ID = "netease:123"
	cache.spotifyFallback[tr.ID] = "spotify:track:cached"
	m, err = a.resolveExternalFallback(context.Background(), "网易云", tr, spotify.ErrNetEaseUnavailable,
		func(string, int) ([]spotify.Track, error) {
			t.Fatal("searched Spotify during cooldown")
			return nil, nil
		},
		func(string) (*spotify.Media, error) {
			t.Fatal("resolved cached Spotify URI during cooldown")
			return nil, nil
		})
	if err != nil || m == nil || m.File != "http://ok.example/qq.m4a" {
		t.Fatalf("mixed playlist fallback: %v, %v", m, err)
	}
}

// Clicking a song's title text in a playlist row opens its album, while double-clicking the row still plays it.
func TestPlaylistRowTitleClickOpensAlbum(t *testing.T) {
	const albumURI = "spotify:album:chinese-paladin"
	a := newTestApp()
	a.loadingPl[albumURI] = true // avoid network fetch
	pid := "spotify:playlist:pl-title-click"
	a.playlists[pid] = &spotify.Playlist{
		ID:   pid,
		Name: "混合歌单",
		Tracks: []spotify.Track{{
			ID:       "sp-junerain",
			Name:     "June Rain",
			Artists:  []spotify.Artist{{ID: "ar-huge", Name: "Hu Ge"}},
			Album:    spotify.Album{ID: albumURI, Name: "Chinese Paladin"},
			Duration: 228000,
		}},
	}
	a.route = route{page: pagePlaylist, playlist: pid}

	tester := ui.NewTester(a.playlistPage, 1000, 700)
	rowRect, ok := tester.Find("June Rain")
	if !ok {
		t.Fatal("track row June Rain not found")
	}
	// Click directly on the title text area (paddingX=12 + number=26 + gap=14 = 52px; title sits around +60..100, top half).
	tester.ClickAt(rowRect.X+70, rowRect.Y+18)
	if a.next == nil || *a.next != (route{page: pagePlaylist, playlist: albumURI}) {
		t.Fatalf("clicking song title in playlist row: next=%+v want album %q", a.next, albumURI)
	}
}
