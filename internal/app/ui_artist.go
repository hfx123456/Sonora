package app

import (
	"log"
	"strings"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// artistURI is the URI of the artist id names: a track's artists carry
// their base62 ID, cards their URI.
func artistURI(id string) string {
	if strings.HasPrefix(id, "spotify:") {
		return id
	}
	return "spotify:artist:" + id
}

// openArtist opens the page of the artist id names, once the frame is
// built (goTo).
func (a *app) openArtist(id string) {
	a.goTo(route{page: pageArtist, artist: artistURI(id)})
}

// goTo opens the page of r once the frame is built: opening it at once from
// a link in a list's row would reset the list as it is being built.
func (a *app) goTo(r route) { a.next = &r }

// loadArtist loads the page of the artist uri, unless it has.
func (a *app) loadArtist(uri string) {
	if a.artists[uri] != nil || a.loadingAr[uri] {
		return
	}
	a.loadingAr[uri] = true
	delete(a.arErr, uri)
	gen := a.accountGen
	go func() {
		pg, err := spotify.ArtistDetail(uri)
		a.post(func() {
			if gen != a.accountGen || a.quitting {
				return
			}
			delete(a.loadingAr, uri)
			if err != nil {
				log.Printf("artist %s: %v", uri, err)
				a.arErr[uri] = "艺人加载失败"
				return
			}
			a.artists[uri] = pg
		})
	}()
}

// loadReleases loads all of an artist's releases of kind, in place of the
// few the page came with.
func (a *app) loadReleases(pg *spotify.ArtistPage, kind spotify.ReleaseKind) {
	key := pg.ID + "#" + string(kind)
	if a.loadingRel[key] {
		return
	}
	a.loadingRel[key] = true
	uri, name := pg.ID, pg.Name
	gen := a.accountGen
	go func() {
		all, err := spotify.ArtistReleases(uri, name, kind)
		a.post(func() {
			if gen != a.accountGen || a.quitting {
				return
			}
			delete(a.loadingRel, key)
			pg := a.artists[uri]
			if err != nil || pg == nil {
				if err != nil {
					log.Printf("releases %s: %v", key, err)
					a.toast = "加载失败，请稍后再试"
				}
				return
			}
			switch kind {
			case spotify.KindAlbums:
				pg.Albums = all
			case spotify.KindSingles:
				pg.Singles = all
			case spotify.KindCompilations:
				pg.Compilations = all
			}
		})
	}()
}

// toggleFollow follows the artist of pg, or stops following them, at once
// in the app and then with Spotify, which may refuse: it goes back then.
func (a *app) toggleFollow(pg *spotify.ArtistPage) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	follow := !pg.Followed
	pg.Followed = follow
	uri, gen := pg.ID, a.accountGen
	go func() {
		err := saveToLibrary(uri, follow)
		a.post(func() {
			if a.accountGen != gen {
				return
			}
			if err != nil {
				if pg := a.artists[uri]; pg != nil {
					pg.Followed = !follow
				}
				a.toast = "操作失败，请稍后再试"
				return
			}
			if a.profile != nil {
				a.loadMine(a.profile.UserID)
			}
		})
	}()
}

// saveToLibrary follows an artist or not with Spotify; tests replace it.
var saveToLibrary = spotify.Save

func (a *app) artistPage(c *ui.Context) {
	uri := a.route.artist
	pg := a.artists[uri]
	if pg == nil {
		if !a.loadingAr[uri] {
			a.centered(c, a.arErr[uri], func() { a.loadArtist(uri) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	a.trackRows(c, pg.TopTracks, a.settings.PlaylistTrackCovers,
		func(c *ui.Context) { a.artistHeader(c, pg) },
		func(c *ui.Context) { a.artistFooter(c, pg) })
}

// artistHeader is the top of an artist's page: their banner, if they have
// one, with their name over it, or else their picture beside it; then
// what they can be played or followed with.
func (a *app) artistHeader(c *ui.Context, pg *spotify.ArtistPage) {
	p := a.pal
	var stats []string
	if pg.MonthlyListeners > 0 {
		stats = append(stats, plays(float64(pg.MonthlyListeners))+" 位月听众")
	}
	if pg.Followers > 0 {
		stats = append(stats, plays(float64(pg.Followers))+" 人关注")
	}
	kind := func(color ui.Color) {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "艺人").FontSize(12).FontWeight(600).TextColor(color)
			if pg.Verified {
				ui.Text(c, "已认证").FontSize(10).FontWeight(700).TextColor(color).Padding(1, 6).Radius(999).Border(1, color.Alpha(0.6))
			}
		})
	}
	if pg.Banner != "" {
		ui.Box(c).Height(300).Radius(16).Margin(0, 0, 22, 0).Shadow(0, 18, 40, -14, p.cardShade).Children(func() {
			a.coverFill(c, pg.Banner, 1600, 16)
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(16).
				LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: ui.RGBA(0, 0, 0, 0), At: 0.3},
					{Color: ui.RGBA(0, 0, 0, 0.55), At: 1},
				}})
			ui.Column(c).Absolute().Left(28).Right(28).Bottom(24).Gap(6).TextColor(white).Children(func() {
				kind(white.Alpha(0.85))
				ui.Text(c, pg.Name).FontSize(44).FontWeight(800).LetterSpacing(-0.8).SingleLine()
				if len(stats) > 0 {
					ui.Text(c, strings.Join(stats, " · ")).FontSize(13).TextColor(white.Alpha(0.8))
				}
			})
		})
	} else {
		ui.Row(c).Gap(28).AlignItems(ui.Center).Padding(0, 0, 22, 0).Children(func() {
			a.avatar(c, pg.Avatar, 200, p.hover)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
				kind(p.accent)
				ui.Text(c, pg.Name).FontSize(40).FontWeight(800).LetterSpacing(-0.8).MaxLines(2).LineHeight(1.15)
				if len(stats) > 0 {
					ui.Text(c, strings.Join(stats, " · ")).FontSize(13).TextColor(p.muted)
				}
			})
		})
	}
	ui.Row(c).Gap(10).Children(func() {
		if len(pg.TopTracks) > 0 {
			if pillButton(c.Key("play"), iconPlay, "播放", p.accent, p.onAccent).Clicked() {
				a.playFrom(spotify.HomeItem{Artist: &pg.ArtistCard}, pg.TopTracks, firstPlayable(pg.TopTracks))
			}
			if a.secondaryPillButton(c.Key("shuffle"), iconShuffle, "随机播放").Clicked() {
				a.enableShuffle()
				a.playFrom(spotify.HomeItem{Artist: &pg.ArtistCard}, pg.TopTracks, randomPlayable(pg.TopTracks))
			}
			label := "电台"
			if a.radioStarting == radioName(pg.ID, pg.Name) {
				label = "正在开启…"
			}
			if a.secondaryPillButton(c.Key("radio"), iconRadio, label).Clicked() {
				a.startRadio(pg.ID, pg.Name)
			}
		}
		if a.profile != nil {
			icon, label := iconPlus, "关注"
			if pg.Followed {
				icon, label = iconCheck, "已关注"
			}
			if a.secondaryPillButton(c.Key("follow"), icon, label).Clicked() {
				a.toggleFollow(pg)
			}
		}
	})
	if len(pg.TopTracks) > 0 {
		a.section(c, "热门歌曲")
	}
}

// artistFooter follows an artist's top tracks: their releases, artists
// like them, and who they are.
func (a *app) artistFooter(c *ui.Context, pg *spotify.ArtistPage) {
	p := a.pal
	ui.Column(c).PaddingX(12).Children(func() {
		cols := a.columns(c, 168)
		cards := func(list []spotify.Playlist) {
			ui.Grid(c).Columns(cols).GapX(0).GapY(12).Margin(0, -10, 0, -10).Children(func() {
				for i := range list {
					a.playlistCard(c.Key(list[i].ID), &list[i])
				}
			})
		}
		if len(pg.Popular) > 0 {
			a.section(c, "热门作品")
			cards(pg.Popular)
		}
		for _, s := range []struct {
			rs    *spotify.Releases
			title string
		}{{&pg.Albums, "专辑"}, {&pg.Singles, "单曲和 EP"}, {&pg.Compilations, "合辑"}} {
			if len(s.rs.Items) == 0 {
				continue
			}
			ui.Row(c.Key(s.title)).AlignItems(ui.Center).Margin(34, 0, 14, 0).Children(func() {
				ui.Text(c, s.title).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Grow(1)
				if more := s.rs.Total - len(s.rs.Items); more > 0 {
					label := "显示全部 " + plays(float64(s.rs.Total))
					if a.loadingRel[pg.ID+"#"+string(s.rs.Kind)] {
						label = "正在加载…"
					}
					if ui.Button(c.Key("all"), label).Clicked() {
						a.loadReleases(pg, s.rs.Kind)
					}
				}
			})
			cards(s.rs.Items)
		}
		if len(pg.Related) > 0 {
			a.section(c, "相似艺人")
			ui.Grid(c).Columns(a.columns(c, 150)).GapX(0).GapY(12).Margin(0, -10, 0, -10).Children(func() {
				for i := range pg.Related {
					a.artistCard(c.Key(pg.Related[i].ID), &pg.Related[i])
				}
			})
		}
		if bio := strings.TrimSpace(pg.Bio); bio != "" {
			a.section(c, "简介")
			ui.Text(c, bio).FontSize(13).TextColor(p.muted).LineHeight(1.6).MaxLines(8)
		}
	})
}

// artistCard is an artist's round picture with their name below: a click
// opens their page.
func (a *app) artistCard(c *ui.Context, ar *spotify.ArtistCard) (ui.Color, bool) {
	p := a.pal
	card := ui.ButtonBase(c).Column().Gap(10).Padding(10).AlignItems(ui.Stretch).FocusRing(false).Label(ar.Name)
	hovered := card.Hovered()
	a.styleBorderlessCard(card, 12, hovered)
	var tint ui.Color
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(999)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.AnimatePose(lift, ui.Snappy)
		art.Children(func() { tint = a.coverFill(c, ar.Avatar, 320, 999) })
		ui.Column(c).Gap(2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, ar.Name).FontSize(13).FontWeight(500).SingleLine()
			ui.Text(c, "艺人").FontSize(12).TextColor(p.muted)
		})
	})
	if card.Clicked() {
		a.openArtist(ar.ID)
	}
	return tint, hovered
}

// artistRow lists artists as cards, as many as fit across, in one row.
func (a *app) artistRow(c *ui.Context, list []spotify.ArtistCard) (ui.Color, bool) {
	cols := a.columns(c, 150)
	var tint ui.Color
	var anyHovered bool
	ui.Grid(c).Columns(cols).GapX(0).Margin(0, -10, 0, -10).Children(func() {
		for i := range list[:min(len(list), cols)] {
			if t, hov := a.artistCard(c.Key(list[i].ID), &list[i]); hov || i == 0 && tint == (ui.Color{}) {
				if t != (ui.Color{}) {
					tint = t
				}
				if hov {
					anyHovered = true
				}
			}
		}
	})
	return tint, anyHovered
}

// link is text that opens something when clicked, brighter under the
// pointer, as an artist's name or an album's in a line of credits.
func link(c *ui.Context, text string, size float32, color, hover ui.Color) ui.Element {
	b := ui.ButtonBase(c).FocusRing(false).Label(text).Shrink(1).MinWidth(0).Cursor(ui.CursorPointer)
	h := b.Hovered()
	b.Children(func() {
		t := ui.Text(c, text).FontSize(size).SingleLine()
		if h {
			t.TextColor(hover).Underline()
		} else {
			t.TextColor(color)
		}
	})
	return b
}

// selectableLink renders a single-line text link that can be dragged with the
// mouse to select and copy text, while a plain click activates it.
func selectableLink(c *ui.Context, text string, size float32, color, hover ui.Color) (ui.Element, bool) {
	t := ui.Text(c, text).FontSize(size).SingleLine().Selectable().
		FocusRing(false).Label(text).Shrink(1).MinWidth(0)
	if t.Hovered() {
		t.TextColor(hover).Underline()
	} else {
		t.TextColor(color)
	}
	_, _, dragged := t.DragEnded()
	return t, t.Clicked() && !dragged
}

// trackTitleLink renders a track's name as selectable text that can be dragged
// to copy, and clicked to open its album (or show for podcast episodes) when
// Album.ID is set.
func (a *app) trackTitleLink(c *ui.Context, tr *spotify.Track, size float32, weight int, spacing float32, color, hover ui.Color) ui.Element {
	alreadyThere := !a.nowPlaying && tr.Album.ID != "" && a.route == (route{page: pagePlaylist, playlist: tr.Album.ID})
	t := ui.Text(c, tr.Name).FontSize(size).FontWeight(weight).SingleLine().Selectable().
		AlignSelf(ui.Start).MaxWidthPercent(100).Shrink(1).MinWidth(0).FocusRing(false)
	if spacing != 0 {
		t.LetterSpacing(spacing)
	}
	if tr.Album.ID == "" || alreadyThere {
		t.TextColor(color)
		return t
	}
	tip := "前往专辑"
	if tr.Episode {
		tip = "前往节目"
	}
	if tr.Album.Name != "" {
		tip += " · " + tr.Album.Name
	}
	t.Label(tr.Name).Tooltip(tip)
	if t.Hovered() {
		t.TextColor(hover).Underline()
	} else {
		t.TextColor(color)
	}
	_, _, dragged := t.DragEnded()
	if t.Clicked() && !dragged {
		a.goTo(route{page: pagePlaylist, playlist: tr.Album.ID})
	}
	return t
}

// artistLinks names artists, each selectable to drag-copy and clickable to
// open their page. Short of room, the last give way first, the first keeping
// their names whole, rather than each cut to a letter (H…, …, T…, …).
func (a *app) artistLinks(c *ui.Context, artists []spotify.Artist, size float32, color, hover ui.Color) ui.Element {
	return a.artistsFrom(c, artists, 0, size, color, hover)
}

// artistsFrom is artists from i on: the name of the i-th, which does not
// shrink but past the row, and the rest in a row of their own that does.
// A name sharing the shrinking at all, by a hair, ends in an ellipsis.
func (a *app) artistsFrom(c *ui.Context, artists []spotify.Artist, i int, size float32, color, hover ui.Color) ui.Element {
	row := ui.Row(c).Shrink(1).MinWidth(0).AlignItems(ui.Center)
	if i > 0 {
		row.Clip()
	}
	return row.Children(func() {
		if i >= len(artists) {
			return
		}
		ar := artists[i]
		if i > 0 {
			// A trailing space would be trimmed: the gap is a margin.
			ui.Text(c, ",").FontSize(size).TextColor(color).Shrink(0).Margin(0, size*0.3, 0, 0)
		}
		if ar.ID == "" {
			ui.Text(c, ar.Name).FontSize(size).TextColor(color).SingleLine().Selectable().Shrink(0).MaxWidthPercent(100)
		} else {
			el, clicked := selectableLink(c.Key("name"), ar.Name, size, color, hover)
			el.Shrink(0).MaxWidthPercent(100)
			if clicked {
				a.openArtist(ar.ID)
			}
		}
		if i+1 < len(artists) {
			a.artistsFrom(c.Key("rest"), artists, i+1, size, color, hover)
		}
	})
}

// followedArtists lists the artists the listener follows, in the sidebar.
func (a *app) followedArtists(c *ui.Context, prevHadItems bool) {
	if len(a.followed) == 0 {
		return
	}
	p := a.pal
	if a.sidebarSectionHeader(c, sidebarSectionFollowed, "关注的艺人", len(a.followed), prevHadItems, nil) {
		return
	}
	for i := range a.followed {
		ar := &a.followed[i]
		selected := a.route.page == pageArtist && a.route.artist == ar.ID && !a.nowPlaying
		b := ui.ButtonBase(c.Key(ar.ID)).Height(34).PaddingX(10).Gap(10).Radius(10).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(ar.Name)
		a.styleSidebarItem(b, selected, b.Hovered())
		b.Children(func() {
			a.avatar(c, ar.Avatar, 22, p.press)
			ui.Text(c, ar.Name).FontSize(13).SingleLine().Shrink(1).MinWidth(0)
		})
		if b.Clicked() {
			a.openArtist(ar.ID)
		}
	}
}
