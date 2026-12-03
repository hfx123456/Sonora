package app

import (
	"context"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// TestMergeHybridPlaylistFilesCombinesDevicesAndRespectsDeletions verifies that
// two-device hybrid playlist merges keep additions from both sides, pick the
// newer playlist title, deduplicate cross-source tracks, and honor tombstones.
func TestMergeHybridPlaylistFilesCombinesDevicesAndRespectsDeletions(t *testing.T) {
	pidShared := spotify.HybridPlaylistPrefix + "shared1"
	pidLocalOnly := spotify.HybridPlaylistPrefix + "local1"
	pidRemoteOnly := spotify.HybridPlaylistPrefix + "remote1"
	pidDeleted := spotify.HybridPlaylistPrefix + "deleted1"

	local := hybridPlaylistFile{
		Version: 1,
		Playlists: []hybridPlaylistEntry{
			{
				ID:        pidShared,
				Name:      "Old Name",
				CreatedAt: 100,
				UpdatedAt: 200,
				Tracks: []hybridTrackRecord{
					{UID: "h-1", AddedAt: 110, Track: spotify.Track{ID: "netease:1", Name: "晴天", Artists: []spotify.Artist{{Name: "周杰伦"}}}},
					{UID: "h-2", AddedAt: 120, Track: spotify.Track{ID: "sp-local", Name: "七里香", Artists: []spotify.Artist{{Name: "周杰伦"}}}},
					{UID: "h-removed", AddedAt: 130, Track: spotify.Track{ID: "sp-gone", Name: "删掉的歌", Artists: []spotify.Artist{{Name: "测试"}}}},
				},
			},
			{
				ID:        pidLocalOnly,
				Name:      "Office Only",
				CreatedAt: 150,
				UpdatedAt: 150,
			},
			{
				ID:        pidDeleted,
				Name:      "To Be Deleted",
				CreatedAt: 100,
				UpdatedAt: 120,
			},
		},
	}

	remote := hybridPlaylistFile{
		Version: 1,
		Playlists: []hybridPlaylistEntry{
			{
				ID:        pidShared,
				Name:      "Renamed On Home",
				CreatedAt: 90,
				UpdatedAt: 300,
				Tracks: []hybridTrackRecord{
					{UID: "h-1-sp", AddedAt: 115, Track: spotify.Track{ID: "sp-1", Name: "晴天", Artists: []spotify.Artist{{Name: "周杰伦"}}}},
					{UID: "h-3", AddedAt: 250, Track: spotify.Track{ID: "sp-remote", Name: "夜曲", Artists: []spotify.Artist{{Name: "周杰伦"}}}},
				},
				DeletedTracks: map[string]int64{
					"h-removed": 260,
				},
			},
			{
				ID:        pidRemoteOnly,
				Name:      "Home Only",
				CreatedAt: 180,
				UpdatedAt: 280,
			},
		},
		DeletedPlaylists: map[string]int64{
			pidDeleted: 290,
		},
	}

	merged, localChanged, remoteChanged := mergeHybridPlaylistFiles(local, remote)
	if !localChanged || !remoteChanged {
		t.Fatalf("expected both sides to need updates, got localChanged=%v remoteChanged=%v", localChanged, remoteChanged)
	}
	if len(merged.Playlists) != 3 {
		t.Fatalf("expected 3 playlists after merge (deleted one removed), got %d", len(merged.Playlists))
	}

	var shared *hybridPlaylistEntry
	for i := range merged.Playlists {
		if merged.Playlists[i].ID == pidShared {
			shared = &merged.Playlists[i]
		}
		if merged.Playlists[i].ID == pidDeleted {
			t.Fatalf("deleted playlist %s should not survive merge", pidDeleted)
		}
	}
	if shared == nil {
		t.Fatalf("missing shared playlist")
	}
	if shared.Name != "Renamed On Home" {
		t.Fatalf("expected newer title 'Renamed On Home', got %q", shared.Name)
	}
	if shared.CreatedAt != 90 {
		t.Fatalf("expected earliest CreatedAt 90, got %d", shared.CreatedAt)
	}
	if len(shared.Tracks) != 3 {
		t.Fatalf("expected 3 merged tracks (晴天 deduped, 七里香, 夜曲; removed omitted), got %d", len(shared.Tracks))
	}
	for _, rec := range shared.Tracks {
		if rec.Track.ID == "sp-gone" {
			t.Fatalf("deleted track sp-gone should have been omitted")
		}
		if rec.Track.Name == "晴天" && rec.Track.ID != "sp-1" {
			t.Fatalf("expected higher-priority Spotify track sp-1 for 晴天, got %q", rec.Track.ID)
		}
	}
}

// TestRunHybridGistSyncCreatesDiscoversAndMerges checks that a first device
// creates a private Gist and a second device with the same token auto-discovers
// it, merges both devices' playlists, and patches the Gist.
func TestRunHybridGistSyncCreatesDiscoversAndMerges(t *testing.T) {
	var (
		mu          sync.Mutex
		gists       = map[string]githubGistPayload{}
		createCount int
		patchCount  int
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ghp_testtoken" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/gists":
			list := make([]githubGistPayload, 0, len(gists))
			for _, g := range gists {
				summary := g
				files := map[string]githubGistFile{}
				for name := range g.Files {
					files[name] = githubGistFile{Filename: name}
				}
				summary.Files = files
				list = append(list, summary)
			}
			_ = json.NewEncoder(w).Encode(list)
		case r.Method == http.MethodPost && r.URL.Path == "/gists":
			var req githubGistPayload
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if req.Public {
				t.Errorf("sync gist must be private (public=false)")
			}
			createCount++
			req.ID = "gist-sync-1"
			gists[req.ID] = req
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(req)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/gists/"):
			id := strings.TrimPrefix(r.URL.Path, "/gists/")
			g, ok := gists[id]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(g)
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/gists/"):
			id := strings.TrimPrefix(r.URL.Path, "/gists/")
			g, ok := gists[id]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var req githubGistPayload
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			patchCount++
			for k, v := range req.Files {
				g.Files[k] = v
			}
			gists[id] = g
			_ = json.NewEncoder(w).Encode(g)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	origBase := gistAPIBase
	origClient := gistHTTPClientFn
	gistAPIBase = srv.URL
	gistHTTPClientFn = func() *http.Client { return srv.Client() }
	defer func() {
		gistAPIBase = origBase
		gistHTTPClientFn = origClient
	}()

	devA := hybridPlaylistFile{
		Version: 1,
		Playlists: []hybridPlaylistEntry{
			{
				ID:        spotify.HybridPlaylistPrefix + "a1",
				Name:      "Home Mix",
				CreatedAt: 100,
				UpdatedAt: 200,
				Tracks: []hybridTrackRecord{
					{UID: "h-a", AddedAt: 150, Track: spotify.Track{ID: "sp-a", Name: "Song A", Artists: []spotify.Artist{{Name: "Artist A"}}}},
				},
			},
		},
	}
	resA := runHybridGistSync(context.Background(), srv.Client(), "ghp_testtoken", "", devA)
	if resA.err != nil {
		t.Fatalf("device A sync failed: %v", resA.err)
	}
	if resA.gistID != "gist-sync-1" || createCount != 1 {
		t.Fatalf("expected device A to create gist-sync-1 once, got id=%q creates=%d", resA.gistID, createCount)
	}

	devB := hybridPlaylistFile{
		Version: 1,
		Playlists: []hybridPlaylistEntry{
			{
				ID:        spotify.HybridPlaylistPrefix + "b1",
				Name:      "Office Mix",
				CreatedAt: 110,
				UpdatedAt: 210,
				Tracks: []hybridTrackRecord{
					{UID: "h-b", AddedAt: 160, Track: spotify.Track{ID: "sp-b", Name: "Song B", Artists: []spotify.Artist{{Name: "Artist B"}}}},
				},
			},
		},
	}
	resB := runHybridGistSync(context.Background(), srv.Client(), "ghp_testtoken", "", devB)
	if resB.err != nil {
		t.Fatalf("device B sync failed: %v", resB.err)
	}
	if resB.gistID != "gist-sync-1" || createCount != 1 || patchCount != 1 {
		t.Fatalf("expected device B to discover & patch gist-sync-1, got id=%q creates=%d patches=%d", resB.gistID, createCount, patchCount)
	}
	if len(resB.merged.Playlists) != 2 {
		t.Fatalf("expected 2 merged playlists on device B, got %d", len(resB.merged.Playlists))
	}
}

// TestSettingsGistSyncButtonsTriggerAndClear checks that saving a GitHub Token
// in Settings syncs remote hybrid playlists into the app and clicking 关闭同步
// clears the stored token and Gist ID.
func TestSettingsGistSyncButtonsTriggerAndClear(t *testing.T) {
	remoteFile := hybridPlaylistFile{
		Version: 1,
		Playlists: []hybridPlaylistEntry{
			{
				ID:        spotify.HybridPlaylistPrefix + "cloud1",
				Name:      "Synced Mix",
				CreatedAt: 100,
				UpdatedAt: 200,
				Tracks: []hybridTrackRecord{
					{UID: "h-c1", AddedAt: 150, Track: spotify.Track{ID: "sp-c1", Name: "Cloud Song", Artists: []spotify.Artist{{Name: "Cloud Artist"}}}},
				},
			},
		},
	}
	rawRemote, _ := json.Marshal(remoteFile)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/gists":
			_ = json.NewEncoder(w).Encode([]githubGistPayload{
				{ID: "gist-ui-1", Files: map[string]githubGistFile{hybridGistFilename: {Filename: hybridGistFilename}}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/gists/gist-ui-1":
			_ = json.NewEncoder(w).Encode(githubGistPayload{
				ID:    "gist-ui-1",
				Files: map[string]githubGistFile{hybridGistFilename: {Filename: hybridGistFilename, Content: string(rawRemote)}},
			})
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	origBase := gistAPIBase
	origClient := gistHTTPClientFn
	gistAPIBase = srv.URL
	gistHTTPClientFn = func() *http.Client { return srv.Client() }
	defer func() {
		gistAPIBase = origBase
		gistHTTPClientFn = origClient
	}()

	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.hybridStore = loadHybridPlaylistsFrom(filepath.Join(t.TempDir(), "hybrid-playlists.json"))
	a.gistSync.tokenInput = "ghp_ui_token"

	done := make(chan struct{}, 1)
	var postMu sync.Mutex
	var queued []func()
	origPost := hybridSyncPost
	hybridSyncPost = func(_ *app, fn func()) {
		postMu.Lock()
		queued = append(queued, fn)
		postMu.Unlock()
		select {
		case done <- struct{}{}:
		default:
		}
	}
	defer func() { hybridSyncPost = origPost }()

	tt := settingsTester(a)
	click(t, tt, "保存并同步")

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for background gist sync")
	}
	postMu.Lock()
	fns := queued
	queued = nil
	postMu.Unlock()
	for _, fn := range fns {
		fn()
	}

	if len(a.hybridStore.entries) != 1 || a.hybridStore.entries[0].Name != "Synced Mix" {
		t.Fatalf("expected Synced Mix after sync, got %+v", a.hybridStore.entries)
	}
	if a.settings.GistSyncID != "gist-ui-1" {
		t.Fatalf("expected GistSyncID gist-ui-1, got %q", a.settings.GistSyncID)
	}

	tt.Frame()
	click(t, tt, "关闭同步")
	if a.settings.gistSyncToken() != "" || a.settings.GistSyncID != "" {
		t.Fatalf("expected sync token and gist ID cleared after 关闭同步")
	}
}

// With NM_FRAMES set, saves screenshots of the Hybrid Playlist GitHub Gist
// sync settings card in light and dark mode for documentation.
func TestHybridGistSyncFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to render gist sync screenshots")
	}
	syncAt := time.Date(2026, 12, 3, 9, 30, 0, 0, time.Local).Unix()
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.Glass = true
		if dark {
			a.settings.Appearance = "dark"
		} else {
			a.settings.Appearance = "light"
		}
		a.profile = &spotify.Profile{UserID: "alex", Nickname: "Alex", Email: "alex@example.com", AvatarColor: 0x1DB954}
		a.settings.NetEaseUserID = 10001
		a.settings.NetEaseNickname = "Alex"
		a.settings.NetEasePlainCookie = "demo"
		a.neteaseLists = []spotify.Playlist{
			{ID: "netease:playlist:1", Name: "我喜欢的音乐"},
			{ID: "netease:playlist:2", Name: "华语经典"},
			{ID: "netease:playlist:3", Name: "夜间放松"},
		}
		a.settings.QQUIN = "10002"
		a.settings.QQNickname = "Alex"
		a.settings.QQPlainCookie = "demo"
		a.qqLists = []spotify.Playlist{
			{ID: "qq:playlist:1", Name: "QQ 音乐收藏"},
			{ID: "qq:playlist:2", Name: "粤语精选"},
		}

		a.settings.GistSyncPlainToken = "ghp_exampletoken1234567890"
		a.settings.GistSyncID = "a1b2c3d4e5f60718293a"
		a.settings.GistSyncLastAt = syncAt
		a.gistSync.tokenInput = "ghp_exampletoken1234567890"
		a.hybridStore = hybridPlaylistStore{
			entries: []hybridPlaylistEntry{
				{ID: spotify.HybridPlaylistPrefix + "1", Name: "通勤最爱"},
				{ID: spotify.HybridPlaylistPrefix + "2", Name: "深夜专注"},
				{ID: spotify.HybridPlaylistPrefix + "3", Name: "日系精选"},
			},
		}
		a.refreshHybridPlaylists()
		a.open(route{page: pageSettings})

		tt := ui.NewTester(a.view, 1180, 760)
		tt.SetScale(2)
		tt.SetDark(dark)
		tt.Frame()
		tt.Frame()

		name := "gist-sync-settings.png"
		if dark {
			name = "gist-sync-settings-dark.png"
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}
}
