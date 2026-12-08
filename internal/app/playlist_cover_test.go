package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// Clicking a playlist's cover lets the user choose a track cover from the playlist, pick a local image, or reset back to the default cover.
func TestPlaylistCoverCustomizeAndReset(t *testing.T) {
	dir := t.TempDir()
	prevDir := playlistCoversDirOverride
	playlistCoversDirOverride = dir
	defer func() { playlistCoversDirOverride = prevDir }()

	// Create a valid local PNG image to test local file import.
	imgPath := filepath.Join(t.TempDir(), "custom.png")
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			img.SetRGBA(x, y, color.RGBA{40, 180, 220, 255})
		}
	}
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	prevChooser := choosePlaylistCoverFile
	choosePlaylistCoverFile = func(*mygo.Window) (string, error) { return imgPath, nil }
	defer func() { choosePlaylistCoverFile = prevChooser }()

	a := newTestApp()
	a.settings = defaultSettings()
	doneCh := make(chan func(), 16)
	a.postHook = func(fn func()) { doneCh <- fn }
	a.art.post = a.postHook

	pl := &spotify.Playlist{
		ID:       "hybrid:test-cover",
		Name:     "我的混合歌单",
		CoverURL: "https://example.invalid/default.jpg",
		Tracks: []spotify.Track{
			{ID: "t1", Name: "深海少女", Artists: []spotify.Artist{{Name: "ゆうゆ"}}, Album: spotify.Album{PicURL: "https://example.invalid/s1.jpg"}, Duration: 200000},
			{ID: "t2", Name: "千本樱", Artists: []spotify.Artist{{Name: "黒うさP"}}, Album: spotify.Album{PicURL: "https://example.invalid/s2.jpg"}, Duration: 240000},
		},
	}
	a.playlists[pl.ID] = pl
	a.route = route{page: pagePlaylist, playlist: pl.ID}

	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	// 1. Choose a track's cover from the playlist cover menu -> picker dialog.
	if err := tt.Click("更换歌单封面"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("从歌单歌曲中选择…"); err != nil {
		t.Fatalf("%v; menu=%q", err, tt.Menu())
	}
	tt.Frame()
	if !a.coverPicker.open {
		t.Fatal("expected cover picker dialog to open")
	}
	if err := tt.Click("千本樱 · 黒うさP"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.playlistCoverURL(pl); got != "https://example.invalid/s2.jpg" {
		t.Fatalf("after picking track cover: got %q, want s2.jpg", got)
	}
	if a.coverPicker.open {
		t.Fatal("cover picker dialog should close after picking a cover")
	}

	// 2. Choose a local image file and verify it is imported and loadable via fetchCover.
	if err := tt.Click("更换歌单封面"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("选择本地图片…"); err != nil {
		t.Fatalf("%v; menu=%q", err, tt.Menu())
	}
	waitImport := time.Now().Add(3 * time.Second)
	for !strings.HasPrefix(a.playlistCoverURL(pl), playlistCoverPrefix) {
		if time.Now().After(waitImport) {
			t.Fatalf("timed out waiting for local cover import, got %q", a.playlistCoverURL(pl))
		}
		select {
		case fn := <-doneCh:
			fn()
		case <-time.After(20 * time.Millisecond):
		}
	}
	tt.Frame()
	localURI := a.playlistCoverURL(pl)
	if !strings.HasPrefix(localURI, playlistCoverPrefix) {
		t.Fatalf("after local import: got %q, want %s prefix", localURI, playlistCoverPrefix)
	}
	raw, err := fetchCover("", localURI)
	if err != nil || len(raw) == 0 {
		t.Fatalf("fetchCover(%q) failed: len=%d err=%v", localURI, len(raw), err)
	}
	// Let the async artCache load finish and verify the cover actually paints the imported cyan pixels (not a blank gray box).
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case fn := <-doneCh:
			fn()
		default:
		}
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		if art := a.art.get(spotify.Sized(localURI, 600), false); art != nil && art.bmp != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Move(0, 0)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	rect, ok := tt.Find("更换歌单封面")
	if !ok {
		t.Fatal("missing playlist cover button")
	}
	px := tt.Image().RGBAAt(int(rect.X+rect.W/2), int(rect.Y+rect.H/2))
	if px.B < 150 || px.R > 100 {
		t.Fatalf("playlist cover center pixel = %+v, want imported cyan image (not blank gray)", px)
	}

	// 3. Reset back to default cover.
	if err := tt.Click("更换歌单封面"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("恢复默认封面"); err != nil {
		t.Fatalf("%v; menu=%q", err, tt.Menu())
	}
	tt.Frame()
	if got := a.playlistCoverURL(pl); got != "https://example.invalid/default.jpg" {
		t.Fatalf("after reset: got %q, want default.jpg", got)
	}
}
