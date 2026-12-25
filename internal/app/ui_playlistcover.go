package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	_ "image/gif"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

const (
	playlistCoverPrefix  = "playlistcover://"
	playlistCoverMaxSize = 20 << 20 // 20 MB
)

// choosePlaylistCoverFile opens the native image picker; tests replace it.
var choosePlaylistCoverFile = func(parent *mygo.Window) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: parent,
		Title:  "选择歌单封面图片",
		Filters: []mygo.FileFilter{
			{Name: "图片文件", Extensions: []string{"png", "jpg", "jpeg", "webp"}},
		},
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// playlistCoversDirOverride lets tests redirect custom cover storage.
var playlistCoversDirOverride string

func playlistCoversDir() string {
	if playlistCoversDirOverride != "" {
		return playlistCoversDirOverride
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "playlist-covers")
}

// loadLocalPlaylistCover reads a stored custom cover referenced by
// playlistcover://<filename>.
func loadLocalPlaylistCover(uri string) ([]byte, error) {
	name := filepath.Base(strings.TrimPrefix(uri, playlistCoverPrefix))
	if name == "" || name == "." || name == ".." {
		return nil, os.ErrNotExist
	}
	dir := playlistCoversDir()
	if dir == "" {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(dir, name))
}

// importLocalPlaylistCover validates srcPath as a supported image and copies
// it into the app's playlist-covers folder, returning its playlistcover:// URI.
func importLocalPlaylistCover(srcPath string) (string, error) {
	info, err := os.Stat(srcPath)
	if err != nil {
		return "", err
	}
	if info.Size() <= 0 || info.Size() > playlistCoverMaxSize {
		return "", os.ErrInvalid
	}
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return "", err
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	ext := "." + strings.ToLower(format)
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	dir := playlistCoversDir()
	if dir == "" {
		return "", os.ErrNotExist
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:16]) + ext
	dst := filepath.Join(dir, name)
	if _, err := os.Stat(dst); err == nil {
		return playlistCoverPrefix + name, nil
	}
	if f, err := os.CreateTemp(dir, "*.part"); err == nil {
		_, werr := f.Write(data)
		cerr := f.Close()
		if werr != nil || cerr != nil {
			os.Remove(f.Name())
			if werr != nil {
				return "", werr
			}
			return "", cerr
		}
		if rerr := os.Rename(f.Name(), dst); rerr != nil {
			os.Remove(f.Name())
			return "", rerr
		}
	} else {
		return "", err
	}
	return playlistCoverPrefix + name, nil
}

// playlistCanCustomizeCover reports whether pl's cover can be customized by
// clicking it: all playlists (Spotify, hybrid, NetEase, QQ Music), excluding
// Liked Songs, albums, and podcast shows.
func playlistCanCustomizeCover(pl *spotify.Playlist) bool {
	if pl == nil || pl.ID == "" || pl.Liked() {
		return false
	}
	if strings.HasPrefix(pl.ID, "spotify:album:") || strings.HasPrefix(pl.ID, "spotify:show:") {
		return false
	}
	return true
}

// playlistCoverURL returns pl's custom cover if set, else its default cover.
func (a *app) playlistCoverURL(pl *spotify.Playlist) string {
	if pl == nil {
		return ""
	}
	if custom := a.settings.PlaylistCovers[pl.ID]; custom != "" {
		return custom
	}
	return pl.Cover()
}

func (a *app) setPlaylistCover(playlistID, coverURL string) {
	if playlistID == "" || coverURL == "" {
		return
	}
	if a.settings.PlaylistCovers == nil {
		a.settings.PlaylistCovers = map[string]string{}
	}
	a.settings.PlaylistCovers[playlistID] = coverURL
	if a.art != nil {
		for k := range a.art.art {
			if strings.HasPrefix(k, coverURL) {
				delete(a.art.art, k)
			}
		}
	}
	if err := a.settings.save(); err != nil {
		log.Printf("playlist cover save: %v", err)
	}
	a.toast = "已更换歌单封面"
	a.redraw()
}

func (a *app) resetPlaylistCover(playlistID string) {
	if playlistID == "" || a.settings.PlaylistCovers == nil {
		return
	}
	if _, ok := a.settings.PlaylistCovers[playlistID]; !ok {
		return
	}
	delete(a.settings.PlaylistCovers, playlistID)
	a.settings.save()
	a.toast = "已恢复默认封面"
	a.redraw()
}

// pickLocalPlaylistCover opens the native file picker off the UI thread and
// imports the chosen image as playlistID's custom cover.
func (a *app) pickLocalPlaylistCover(playlistID string) {
	win := a.win
	go func() {
		path, err := choosePlaylistCoverFile(win)
		if err != nil {
			log.Printf("playlist cover picker: %v", err)
			return
		}
		if path == "" {
			return
		}
		uri, err := importLocalPlaylistCover(path)
		if err != nil {
			log.Printf("playlist cover import %q: %v", path, err)
		}
		run := func() {
			if err != nil {
				a.toast = "封面图片无法读取或格式不支持"
				return
			}
			a.setPlaylistCover(playlistID, uri)
		}
		if a.postHook != nil {
			a.postHook(run)
		} else {
			a.post(run)
		}
	}()
}

// coverPickOption is one unique track cover offered in the playlist cover picker.
type coverPickOption struct {
	picURL string
	label  string
}

// coverPickerDialog holds the state of the "choose a song's cover" modal.
type coverPickerDialog struct {
	open       bool
	playlistID string
	title      string
	options    []coverPickOption
}

func playlistHasTrackCovers(pl *spotify.Playlist) bool {
	if pl == nil {
		return false
	}
	for i := range pl.Tracks {
		if strings.TrimSpace(pl.Tracks[i].Album.PicURL) != "" {
			return true
		}
	}
	return false
}

func playlistTrackCoverOptions(pl *spotify.Playlist) []coverPickOption {
	if pl == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []coverPickOption
	for i := range pl.Tracks {
		tr := &pl.Tracks[i]
		pic := strings.TrimSpace(tr.Album.PicURL)
		if pic == "" || seen[pic] {
			continue
		}
		seen[pic] = true
		label := tr.Name
		if artists := tr.ArtistNames(); artists != "" {
			label += " · " + artists
		}
		out = append(out, coverPickOption{picURL: pic, label: label})
	}
	return out
}

func (a *app) openPlaylistCoverPicker(pl *spotify.Playlist) {
	opts := playlistTrackCoverOptions(pl)
	if len(opts) == 0 {
		a.toast = "歌单中暂无可选歌曲封面"
		return
	}
	a.coverPicker = coverPickerDialog{
		open:       true,
		playlistID: pl.ID,
		title:      pl.Name,
		options:    opts,
	}
}

// playlistCoverButton renders pl's header cover. For customizable playlists,
// hovering reveals an edit hint and clicking opens the cover menu.
func (a *app) playlistCoverButton(c *ui.Context, pl *spotify.Playlist) {
	p := a.pal
	if !playlistCanCustomizeCover(pl) {
		ui.Box(c).Size(playlistCoverSize, playlistCoverSize).Shrink(0).Radius(14).Shadow(0, 12, 28, -10, p.cardShade).Children(func() {
			a.listArt(c, pl, 600, 14)
		})
		return
	}
	hasCustom := a.settings.PlaylistCovers[pl.ID] != ""
	hasTrackCovers := playlistHasTrackCovers(pl)
	b := ui.ButtonBase(c.Key("playlist-cover")).Size(playlistCoverSize, playlistCoverSize).Shrink(0).Radius(14).
		FocusRing(false).Cursor(ui.CursorPointer).Label("更换歌单封面").Tooltip("点击更换歌单封面").
		Shadow(0, 12, 28, -10, p.cardShade)
	a.attachMenu(c, b, func(m *ui.Menu) {
		if m.Item("选择本地图片…").Chosen() {
			a.pickLocalPlaylistCover(pl.ID)
		}
		if hasTrackCovers && m.Item("从歌单歌曲中选择…").Chosen() {
			a.openPlaylistCoverPicker(pl)
		}
		if hasCustom {
			m.Separator()
			if m.Item("恢复默认封面").Chosen() {
				a.resetPlaylistCover(pl.ID)
			}
		}
	})
	hoverFade := b.AnimateTo("cover-hover", b2f(b.Hovered()), ui.Animation{Duration: 140 * time.Millisecond})
	b.Children(func() {
		ui.Box(c.Key(a.playlistCoverURL(pl))).Absolute().Top(0).Left(0).Right(0).Bottom(0).Children(func() {
			a.listArt(c, pl, 600, 14)
		})
		if hoverFade > 0.01 {
			ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(14).Center().Gap(6).
				Background(ui.RGBA(0, 0, 0, 0.48*hoverFade)).Opacity(hoverFade).PassThrough().Children(func() {
				ui.Icon(c, iconCamera).Size(22, 22).TextColor(white)
				ui.Text(c, "更换封面").FontSize(13).FontWeight(650).TextColor(white)
			})
		}
	})
}

// playlistCoverDialog lets the listener pick any track's cover from the
// playlist as the playlist's cover.
func (a *app) playlistCoverDialog(c *ui.Context) {
	p := a.pal
	d := &a.coverPicker
	ui.DialogBase(c.Key("playlist-cover-picker"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.38))
		panel.Width(520).MaxHeight(520).Padding(22).Gap(14).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})
		a.styleGlassPanel(panel, 20, p.bg, p.hairline, 60, 24, ui.RGBA(0, 0, 0, 0.4))
		panel.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, "选择歌曲封面").FontSize(17).FontWeight(700).TextColor(p.text)
					if d.title != "" {
						ui.Text(c, d.title).FontSize(12).TextColor(p.muted).MaxLines(1)
					}
				})
				if iconButton(c.Key("close"), iconX, 16, p.muted, "关闭").Clicked() {
					d.open = false
				}
			})
			current := a.settings.PlaylistCovers[d.playlistID]
			ui.Scroll(c.Key("grid-scroll")).MaxHeight(380).Children(func() {
				ui.Row(c).Wrap().Gap(12).Padding(4, 2, 8, 2).Children(func() {
					for i, opt := range d.options {
						opt := opt
						selected := current == opt.picURL
						tile := ui.ButtonBase(c.Key(i)).Size(106, 106).Radius(10).FocusRing(false).
							Cursor(ui.CursorPointer).Label(opt.label).Tooltip(opt.label)
						if selected {
							tile.Border(2.5, p.accent)
						} else if tile.Hovered() {
							tile.Border(2, p.text.Alpha(0.5))
						}
						tile.Children(func() {
							a.coverFill(c, opt.picURL, 240, 8)
						})
						if tile.Clicked() {
							a.setPlaylistCover(d.playlistID, opt.picURL)
							d.open = false
						}
					}
				})
			})
		})
	})
}
