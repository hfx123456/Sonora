package spotify

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseQQPlaylistID(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"8830633219", "8830633219"},
		{"https://y.qq.com/n/ryqq/playlist/8830633219", "8830633219"},
		{"https://y.qq.com/n/m/detail/taoge/index.html?id=7530428159&ADTAG=myqq", "7530428159"},
		{"https://i.y.qq.com/n2/m/share/details/taoge.html?disstid=123456789", "123456789"},
	}
	for _, tc := range cases {
		got, err := ParseQQPlaylistID(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("ParseQQPlaylistID(%q) = (%q, %v), want %q", tc.in, got, err, tc.want)
		}
	}
	if _, err := ParseQQPlaylistID("not a playlist"); err == nil {
		t.Fatal("expected error for invalid QQ playlist input")
	}
}

func TestParseQQCookieUINAndGTK(t *testing.T) {
	cookie := "uin=o0123456789; qqmusic_key=Q_H_L_63k3Nabc; pgv_pvid=123"
	if got := ParseQQCookieUIN(cookie); got != "123456789" {
		t.Fatalf("ParseQQCookieUIN = %q, want 123456789", got)
	}
	if !HasQQAuthCookie(cookie) {
		t.Fatal("expected HasQQAuthCookie true")
	}
	if qqGTK(cookie) == 5381 {
		t.Fatal("expected computed g_tk from qqmusic_key")
	}
	wxCookie := "wxuin=1152921504854203898; qm_keyst=W_X_67abc"
	if got := ParseQQCookieUIN(wxCookie); got != "1152921504854203898" {
		t.Fatalf("WeChat UIN = %q, want 1152921504854203898", got)
	}
}

func TestTrackSourcePriorityWithQQ(t *testing.T) {
	sp := Track{ID: "sp1"}
	local := Track{ID: "local:1", LocalPath: "a.flac"}
	ne := Track{ID: "netease:100"}
	qq := Track{ID: "qq:003aAYrm3GE0Ac:449205"}
	if !(sp.SourcePriority() > local.SourcePriority() && local.SourcePriority() > ne.SourcePriority() && ne.SourcePriority() > qq.SourcePriority()) {
		t.Fatalf("unexpected priority order: sp=%d local=%d ne=%d qq=%d",
			sp.SourcePriority(), local.SourcePriority(), ne.SourcePriority(), qq.SourcePriority())
	}
	if !qq.QQMusic() || !qq.Local() || qq.QQMusicMID() != "003aAYrm3GE0Ac" || qq.QQMusicSongID() != 449205 {
		t.Fatalf("unexpected QQ track helpers: mid=%q id=%d local=%v", qq.QQMusicMID(), qq.QQMusicSongID(), qq.Local())
	}
}

func TestQQUserPlaylistsAndZlibPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rsc/fcgi-bin/fcg_user_created_diss":
			_, _ = w.Write([]byte(`{"code":0,"data":{"hostname":"测试Q友","totoal":2,"disslist":[{"diss_name":"QZone背景音乐","dirid":205,"tid":0},{"diss_name":"我喜欢","diss_cover":"http://y.gtimg.cn/fav.jpg","song_cnt":12,"dirid":201,"tid":9001}]}}`))
		case "/fav/fcgi-bin/fcg_get_profile_order_asset.fcg":
			payload := []byte(`{"code":0,"data":{"totaldiss":1,"cdlist":[{"dissid":9002,"dissname":"深夜收藏","logo":"http://y.gtimg.cn/col.jpg","songnum":8}]}}`)
			var buf bytes.Buffer
			buf.Write([]byte{0, 0, 0, 0, 0})
			zw := zlib.NewWriter(&buf)
			_, _ = zw.Write(payload)
			_ = zw.Close()
			_, _ = w.Write(buf.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	prevC := qqMusicCBase
	qqMusicCBase = srv.URL
	defer func() { qqMusicCBase = prevC }()

	cookie := "uin=o123456; qqmusic_key=Q_H_L_test"
	acc, err := QQAccountInfo(context.Background(), cookie)
	if err != nil || acc.Nickname != "测试Q友" || acc.UIN != "123456" {
		t.Fatalf("QQAccountInfo = (%+v, %v)", acc, err)
	}
	lists, err := QQUserPlaylists(context.Background(), cookie, acc.UIN)
	if err != nil || len(lists) != 2 {
		t.Fatalf("QQUserPlaylists = (%+v, %v)", lists, err)
	}
	if lists[0].ID != "9001" || lists[0].Name != "我喜欢" || lists[0].Subscribed {
		t.Fatalf("unexpected first playlist: %+v", lists[0])
	}
	if lists[1].ID != "9002" || !lists[1].Subscribed || lists[1].CoverURL != "https://y.gtimg.cn/col.jpg" {
		t.Fatalf("unexpected second playlist: %+v", lists[1])
	}
}

func TestQQSongMediaDirectTrialAndUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		req0 := body["req_0"].(map[string]any)
		param := req0["param"].(map[string]any)
		mids := param["songmid"].([]any)
		mid := mids[0].(string)
		switch mid {
		case "00free":
			_, _ = w.Write([]byte(`{"code":0,"req_0":{"code":0,"data":{"sip":["https://isure.stream.qqmusic.qq.com/"],"midurlinfo":[{"songmid":"00free","purl":"","result":104003},{"songmid":"00free","purl":"M50000free.mp3?vkey=abc","result":0},{"songmid":"00free","purl":"C40000free.m4a?vkey=abc","result":0}]}}}`))
		case "00trial":
			_, _ = w.Write([]byte(`{"code":0,"req_0":{"code":0,"data":{"sip":["https://isure.stream.qqmusic.qq.com/"],"midurlinfo":[{"songmid":"00trial","purl":"RS0200trial.mp3?vkey=xyz","result":0}]}}}`))
		default:
			_, _ = w.Write([]byte(`{"code":0,"req_0":{"code":0,"data":{"sip":["https://isure.stream.qqmusic.qq.com/"],"midurlinfo":[{"songmid":"00vip","purl":"","result":104003}]}}}`))
		}
	}))
	defer srv.Close()
	prevU := qqMusicUBase
	prevProbe := probeQQStream
	qqMusicUBase = srv.URL
	probeQQStream = func(context.Context, string, map[string]string) error { return nil }
	defer func() {
		qqMusicUBase = prevU
		probeQQStream = prevProbe
	}()

	m, err := QQSongMedia(context.Background(), "", "", "00free")
	if err != nil || !strings.HasPrefix(m.File, "https://isure.stream.qqmusic.qq.com/M50000free.mp3") {
		t.Fatalf("free track media = (%+v, %v)", m, err)
	}
	if _, err := QQSongMedia(context.Background(), "", "", "00trial"); err != ErrQQTrialOnly {
		t.Fatalf("trial track err = %v, want ErrQQTrialOnly", err)
	}
	if _, err := QQSongMedia(context.Background(), "", "", "00vip"); err != ErrQQUnavailable {
		t.Fatalf("vip track err = %v, want ErrQQUnavailable", err)
	}
}

// QQSongMedia must try backup SIP CDN nodes when the primary node returns 503.
func TestQQSongMediaFallsBackToBackupSIPNode(t *testing.T) {
	var primaryHits, backupHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"req_0":{"code":0,"data":{"sip":["https://bad-node.qq.test/","https://good-node.qq.test/"],"midurlinfo":[{"songmid":"00node","purl":"M50000node.mp3?vkey=ok","result":0}]}}}`))
	}))
	defer srv.Close()

	prevU := qqMusicUBase
	prevProbe := probeQQStream
	qqMusicUBase = srv.URL
	probeQQStream = func(ctx context.Context, rawURL string, headers map[string]string) error {
		if strings.HasPrefix(rawURL, "https://bad-node.qq.test/") {
			primaryHits++
			return ErrQQUnavailable
		}
		if strings.HasPrefix(rawURL, "https://good-node.qq.test/") {
			backupHits++
			return nil
		}
		return ErrQQUnavailable
	}
	defer func() {
		qqMusicUBase = prevU
		probeQQStream = prevProbe
	}()

	m, err := QQSongMedia(context.Background(), "", "", "00node")
	if err != nil || m == nil || !strings.HasPrefix(m.File, "https://good-node.qq.test/") {
		t.Fatalf("expected backup SIP node, got (%+v, %v)", m, err)
	}
	if primaryHits != 1 || backupHits != 1 {
		t.Fatalf("hits = (primary:%d, backup:%d), want (1, 1)", primaryHits, backupHits)
	}
}

// SearchQQTracks prefers DoSearchForQQMusicMobile and falls back to signed musics.fcg when mobile search returns empty or error.
func TestSearchQQTracksMobilePrimaryAndDesktopFallback(t *testing.T) {
	var mobileHits, desktopHits int
	mobileFail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/musicu.fcg":
			mobileHits++
			if mobileFail {
				_, _ = w.Write([]byte(`{"code":0,"req":{"code":2001,"data":{"body":{"item_song":[]}}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"req":{"code":0,"data":{"body":{"item_song":[{"id":1,"mid":"00mob","name":"发如雪","interval":299,"singer":[{"name":"周杰伦"}],"album":{"mid":"00alb","name":"十一月的萧邦"}}]}}}}`))
		case "/cgi-bin/musics.fcg":
			desktopHits++
			sign := r.URL.Query().Get("sign")
			if !strings.HasPrefix(sign, "zzc") || len(sign) < 20 {
				t.Errorf("invalid zzc sign: %q", sign)
			}
			_, _ = w.Write([]byte(`{"code":0,"req":{"code":0,"data":{"body":{"song":{"list":[{"id":2,"mid":"00dsk","name":"晴天","interval":269,"singer":[{"name":"周杰伦"}],"album":{"mid":"00alb2","name":"叶惠美"}}]}}}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	prevU := qqMusicUBase
	qqMusicUBase = srv.URL
	defer func() { qqMusicUBase = prevU }()

	tracks, err := SearchQQTracks(context.Background(), "uin=o123456; qqmusic_key=stale", "周杰伦", 10)
	if err != nil || len(tracks) != 1 || tracks[0].QQMusicMID() != "00mob" {
		t.Fatalf("mobile primary = (%+v, %v)", tracks, err)
	}
	if mobileHits != 1 || desktopHits != 0 {
		t.Fatalf("expected only mobile call, got mobile=%d desktop=%d", mobileHits, desktopHits)
	}

	mobileFail = true
	tracks, err = SearchQQTracks(context.Background(), "uin=o123456; qqmusic_key=stale", "周杰伦", 10)
	if err != nil || len(tracks) != 1 || tracks[0].QQMusicMID() != "00dsk" {
		t.Fatalf("desktop fallback = (%+v, %v)", tracks, err)
	}
	if mobileHits != 2 || desktopHits != 1 {
		t.Fatalf("expected mobile+desktop fallback, got mobile=%d desktop=%d", mobileHits, desktopHits)
	}
}
