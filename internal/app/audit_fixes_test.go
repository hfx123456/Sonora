package app

import (
	"context"
	"errors"
	"path/filepath"
	"runtime/debug"
	"testing"
	"time"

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
	if !errors.As(err, &thr) {
		t.Fatalf("expected *spotify.Throttled, got %v", err)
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
