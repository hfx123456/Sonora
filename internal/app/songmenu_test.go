package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

func TestSongMenuCopies(t *testing.T) {
	var copied string
	real := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = real }()

	a := newTestApp()
	a.settings = defaultSettings()
	tr := spotify.Track{ID: "1859245776", Name: "宝船", Artists: []spotify.Artist{{Name: "DOUDOU"}, {Name: "小明"}}, Duration: 200000}
	a.pl.Cue([]spotify.Track{tr})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()

	for _, c := range []struct{ item, want string }{
		{"复制链接", "https://open.spotify.com/track/1859245776"},
	} {
		if err := tt.Click("更多"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(c.item); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		tt.Frame()
		if copied != c.want {
			t.Errorf("%s copied %q, want %q", c.item, copied, c.want)
		}
	}
}

func TestSongMenuOnRightClick(t *testing.T) {
	var copied string
	real := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = real }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists["42"] = &spotify.Playlist{ID: "42", Name: "飙升榜", Tracks: []spotify.Track{
		{ID: "1", Name: "一张相片", Artists: []spotify.Artist{{Name: "林宥嘉"}}, Duration: 200000},
		{ID: "2", Name: "宝船", Artists: []spotify.Artist{{Name: "DOUDOU"}}, Duration: 200000},
	}}
	a.route = route{page: pagePlaylist, playlist: "42"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Menu(), []string{"下一首播放", "添加到待播清单", "开启电台", "-", "添加到歌单", "添加到混合歌单", "-", "复制链接", "-", "查看歌曲"}; !slices.Equal(got, want) {
		t.Fatalf("the menu shows %q, want %q", got, want)
	}
	if err := tt.ChooseMenuItem("复制链接"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if want := "https://open.spotify.com/track/2"; copied != want {
		t.Errorf("copied %q, want %q", copied, want)
	}
	if a.pl.Current() != nil {
		t.Error("the right click played the song")
	}
}

// A song's menu plays it after the one playing, or queues it at the end.
func TestSongMenuQueues(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]spotify.Track{{ID: "8", Name: "正在放"}, {ID: "9", Name: "接着放"}})
	a.playlists["42"] = &spotify.Playlist{ID: "42", Name: "飙升榜", Tracks: []spotify.Track{
		{ID: "1", Name: "一张相片", Artists: []spotify.Artist{{Name: "林宥嘉"}}, Duration: 200000},
		{ID: "2", Name: "宝船", Artists: []spotify.Artist{{Name: "DOUDOU"}}, Duration: 200000},
	}}
	a.route = route{page: pagePlaylist, playlist: "42"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	for _, c := range []struct{ song, item string }{{"宝船", "添加到待播清单"}, {"一张相片", "下一首播放"}} {
		if err := tt.RightClick(c.song); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(c.item); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		tt.Frame()
	}
	order, at := a.pl.PlayOrder()
	var got []string
	for _, k := range order[at:] {
		got = append(got, a.pl.Queue()[k].Name)
	}
	if want := []string{"正在放", "一张相片", "接着放", "宝船"}; !slices.Equal(got, want) {
		t.Errorf("plays %v, want %v", got, want)
	}
}

// NetEase and QQ Music tracks offer "添加到网易云歌单" and "添加到 QQ 音乐歌单" submenus for user-owned playlists.
func TestSongMenuAddsNetEaseAndQQTracksToNativePlaylists(t *testing.T) {
	prevNE := addNetEasePlaylistTrack
	prevQQ := addQQPlaylistTrack
	defer func() {
		addNetEasePlaylistTrack = prevNE
		addQQPlaylistTrack = prevQQ
	}()

	neDone := make(chan [2]int64, 1)
	addNetEasePlaylistTrack = func(_ context.Context, _ string, playlistID, songID int64) error {
		neDone <- [2]int64{playlistID, songID}
		return nil
	}
	qqDone := make(chan struct {
		dirID int64
		mid   string
	}, 1)
	addQQPlaylistTrack = func(_ context.Context, _ string, dirID int64, songMID string) error {
		qqDone <- struct {
			dirID int64
			mid   string
		}{dirID, songMID}
		return nil
	}

	a := newTestApp()
	a.postHook = func(fn func()) { fn() }
	a.syncNetEaseCookieCache("MUSIC_U=test-ne-token")
	a.syncQQCookieCache("uin=o123456; qm_keyst=test-qq-key")
	a.netease.playlists = []spotify.NetEasePlaylistSummary{
		{ID: 1001, Name: "我的网易云歌单", Subscribed: false},
		{ID: 1002, Name: "收藏的网易云歌单", Subscribed: true},
	}
	a.qq.playlists = []spotify.QQPlaylistSummary{
		{ID: "2001", Name: "我的 QQ 歌单", DirID: 201, Subscribed: false},
		{ID: "2002", Name: "收藏的 QQ 歌单", DirID: 0, Subscribed: true},
	}
	a.rebuildNetEaseLists()
	a.rebuildQQLists()

	a.playlists["search-list"] = &spotify.Playlist{
		ID:   "search-list",
		Name: "测试列表",
		Tracks: []spotify.Track{
			{ID: "netease:55501", Name: "蓝天之约", Duration: 219000, Artists: []spotify.Artist{{Name: "侯健"}}},
			{ID: "qq:00abcMID:99", Name: "晴天QQ", Duration: 240000, Artists: []spotify.Artist{{Name: "周杰伦"}}},
		},
	}
	a.route = route{page: pagePlaylist, playlist: "search-list"}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// NetEase track -> 添加到网易云歌单 -> 我的网易云歌单
	if err := tt.RightClick("蓝天之约"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("添加到网易云歌单", "我的网易云歌单"); err != nil {
		t.Fatalf("choose netease playlist: %v (menu=%q)", err, tt.Menu())
	}
	gotNE := <-neDone
	if gotNE != [2]int64{1001, 55501} {
		t.Fatalf("netease add got %v, want [1001 55501]", gotNE)
	}

	// QQ track -> 添加到 QQ 音乐歌单 -> 我的 QQ 歌单
	tt.Frame()
	if err := tt.RightClick("晴天QQ"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("添加到 QQ 音乐歌单", "我的 QQ 歌单"); err != nil {
		t.Fatalf("choose qq playlist: %v (menu=%q)", err, tt.Menu())
	}
	gotQQ := <-qqDone
	if gotQQ.dirID != 201 || gotQQ.mid != "00abcMID" {
		t.Fatalf("qq add got %+v, want dirID=201 mid=00abcMID", gotQQ)
	}
}
