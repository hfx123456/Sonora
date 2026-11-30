package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

func TestQQDirectImportAndPlaybackFallback(t *testing.T) {
	dir := t.TempDir()
	localFile := filepath.Join(dir, "qingtian.flac")
	if err := os.WriteFile(localFile, []byte("flac"), 0o600); err != nil {
		t.Fatal(err)
	}

	prevSongMedia := fetchQQSongMedia
	prevSearch := searchSpotifyForQQ
	prevResolve := resolveSpotifyForQQ
	prevProbe := probeExternalMedia
	prevNESearch := searchNetEaseForQQ
	probeExternalMedia = func(context.Context, *spotify.Media) error { return nil }
	searchNetEaseForQQ = func(spotify.Track) []int64 { return nil }
	defer func() {
		fetchQQSongMedia = prevSongMedia
		searchSpotifyForQQ = prevSearch
		resolveSpotifyForQQ = prevResolve
		probeExternalMedia = prevProbe
		searchNetEaseForQQ = prevNESearch
		spotify.SetLocalTracks(nil)
	}()

	fetchQQSongMedia = func(ctx context.Context, cookie, uin, songMID string) (*spotify.Media, error) {
		switch songMID {
		case "00free":
			return &spotify.Media{File: "https://isure.stream.qqmusic.qq.com/M50000free.mp3", Duration: 210 * time.Second}, nil
		case "00trial":
			return nil, spotify.ErrQQTrialOnly
		default:
			return nil, spotify.ErrQQUnavailable
		}
	}
	searchSpotifyForQQ = func(q string, limit int) ([]spotify.Track, error) {
		if strings.Contains(q, "稻香") {
			return []spotify.Track{
				{ID: "sp-dj", Name: "稻香 (DJ版)", Artists: []spotify.Artist{{Name: "周杰伦"}}, Duration: 223000},
				{ID: "sp-daoxiang", Name: "稻香", Artists: []spotify.Artist{{Name: "周杰倫"}}, Album: spotify.Album{Name: "魔杰座"}, Duration: 223100},
			}, nil
		}
		return nil, nil
	}
	var resolvedURIs []string
	resolveSpotifyForQQ = func(uri string) (*spotify.Media, error) {
		resolvedURIs = append(resolvedURIs, uri)
		return &spotify.Media{Manifest: "#EXTM3U", Duration: 223 * time.Second}, nil
	}

	spotify.SetLocalTracks([]spotify.Track{{
		ID:        "local:qingtian",
		LocalPath: localFile,
		Name:      "晴天",
		Artists:   []spotify.Artist{{Name: "周杰伦"}},
		Duration:  269000,
	}})

	items := []spotify.QQPlaylistTrack{
		{ID: 1, MID: "00free", Name: "海屿你", Artists: []string{"马也_Crabbit"}, Album: "海屿你", Duration: 210000},
		{ID: 2, MID: "00trial", Name: "稻香", Artists: []string{"周杰伦"}, Album: "魔杰座", Duration: 223000},
		{ID: 3, MID: "00vip", Name: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", Duration: 269200},
	}
	tracks := make([]spotify.Track, len(items))
	for i, it := range items {
		tracks[i] = it.ToTrack()
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.finishQQImport("", "8830633219", "QQ音乐热歌榜", tracks, false)

	if len(a.hybrids) != 1 || a.hybrids[0].Name != "QQ音乐热歌榜" {
		t.Fatalf("expected new hybrid playlist, got %+v", a.hybrids)
	}
	pl := a.playlists[a.hybrids[0].ID]
	if countPlayableTracks(pl.Tracks) != 3 {
		t.Fatalf("all direct QQ tracks should be playable, got %d", countPlayableTracks(pl.Tracks))
	}
	if !pl.Tracks[0].QQMusic() || !pl.Tracks[1].QQMusic() || !pl.Tracks[2].QQMusic() {
		t.Fatalf("tracks should remain native QQ tracks: %+v", pl.Tracks)
	}

	// 1. Default playback uses QQ Music audio stream directly.
	m1, err := a.resolveQQPlayback(context.Background(), pl.Tracks[0])
	if err != nil || m1.File != "https://isure.stream.qqmusic.qq.com/M50000free.mp3" {
		t.Fatalf("track 1 should play via QQ directly, got (%+v, %v)", m1, err)
	}
	if got := a.trackSourceDisplay(&pl.Tracks[0]); got != "QQ 音乐" {
		t.Fatalf("track 1 source display = %q, want QQ 音乐", got)
	}

	// 2. Trial-only QQ track falls back seamlessly to Spotify.
	m2, err := a.resolveQQPlayback(context.Background(), pl.Tracks[1])
	if err != nil || m2.Manifest != "#EXTM3U" || len(resolvedURIs) != 1 || resolvedURIs[0] != "spotify:track:sp-daoxiang" {
		t.Fatalf("track 2 should fall back to Spotify, got (%+v, %v, uris=%v)", m2, err, resolvedURIs)
	}
	if got := a.trackSourceDisplay(&pl.Tracks[1]); got != "QQ 音乐（已切换 Spotify）" {
		t.Fatalf("track 2 source display = %q, want QQ 音乐（已切换 Spotify）", got)
	}

	// 3. Unavailable QQ track with a matching local file plays locally.
	m3, err := a.resolveQQPlayback(context.Background(), pl.Tracks[2])
	if err != nil || m3.LocalPath != localFile {
		t.Fatalf("track 3 should fall back to local file, got (%+v, %v)", m3, err)
	}
}

func TestQQSidebarSectionSettingsHybridJoinAndPriority(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.setQQAccount("123456", "QQ测试用户", "uin=o123456; qqmusic_key=Q_H_L_demo")
	a.qq.playlists = []spotify.QQPlaylistSummary{
		{ID: "8830633219", Name: "QQ华语精选", TrackCount: 20},
	}
	a.rebuildQQLists()

	tester := ui.NewTester(a.view, 1180, 780)
	tester.Frame()
	if !tester.HasText("QQ 音乐歌单") || !tester.HasText("QQ华语精选") {
		t.Fatal("sidebar missing dedicated QQ 音乐歌单 section or playlist row")
	}

	if err := tester.Click("添加 QQ 音乐歌单"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !a.qq.open || !tester.HasText("添加 QQ 音乐歌单") || !tester.HasText("我的 QQ 音乐歌单 · QQ测试用户") {
		t.Fatal("qq dialog did not open cleanly from sidebar '+'")
	}
	a.qq.open = false
	a.route = route{page: pageSettings}
	tester.Frame()
	if !tester.HasText("QQ测试用户") || !tester.HasText("QQ 音乐 · 已同步 1 个歌单") {
		t.Fatal("settings account section missing logged-in QQ row")
	}

	// Adding a QQ playlist into a hybrid playlist works directly.
	qqPL := spotify.QQPlaylistID("8830633219")
	a.playlists[qqPL] = &spotify.Playlist{
		ID:   qqPL,
		Name: "QQ华语精选",
		Tracks: []spotify.Track{
			(spotify.QQPlaylistTrack{ID: 777, MID: "00yequ", Name: "夜曲", Artists: []string{"周杰伦"}, Duration: 226000}).ToTrack(),
		},
	}
	hyb := a.createHybridPlaylist("混音优先级测试", nil)
	a.importPlaylistIntoHybrid(qqPL, hyb.ID)
	got := a.playlists[hyb.ID]
	if len(got.Tracks) != 1 || got.Tracks[0].ID != "qq:00yequ:777" || !got.Tracks[0].Playable() {
		t.Fatalf("hybrid playlist tracks after importing QQ playlist = %+v", got.Tracks)
	}

	// NetEase (2) upgrades QQ (1), and Spotify (4) upgrades NetEase (2);
	// lower-priority QQ duplicate of an existing NetEase/Spotify song is skipped.
	added, skipped := a.addManyToHybrid(hyb.ID, []spotify.Track{
		(spotify.NetEasePlaylistTrack{ID: 999, Name: "夜曲", Artists: []string{"周杰伦"}, Duration: 226000}).ToTrack(),
	})
	if added != 0 || skipped != 0 {
		t.Fatalf("NetEase upgrade over QQ = added:%d skipped:%d, want 0/0", added, skipped)
	}
	if !a.playlists[hyb.ID].Tracks[0].NetEase() {
		t.Fatalf("expected NetEase to upgrade QQ duplicate, got %+v", a.playlists[hyb.ID].Tracks[0])
	}
	added2, skipped2 := a.addManyToHybrid(hyb.ID, []spotify.Track{
		(spotify.QQPlaylistTrack{ID: 778, MID: "00yequ2", Name: "夜曲", Artists: []string{"周杰伦"}, Duration: 226000}).ToTrack(),
	})
	if added2 != 0 || skipped2 != 1 {
		t.Fatalf("lower-priority QQ duplicate should be skipped, got added:%d skipped:%d", added2, skipped2)
	}

	// Removing a synced QQ playlist hides it and can be restored.
	a.removeQQPlaylist(qqPL)
	if len(a.qqLists) != 0 || len(a.settings.HiddenQQIDs) != 1 {
		t.Fatalf("after removeQQPlaylist: lists=%d hidden=%v", len(a.qqLists), a.settings.HiddenQQIDs)
	}
	a.restoreHiddenQQPlaylists()
	if len(a.qqLists) != 1 {
		t.Fatalf("after restoreHiddenQQPlaylists: lists=%d", len(a.qqLists))
	}
}
