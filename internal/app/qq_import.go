package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

var (
	fetchQQAccount       = spotify.QQAccountInfo
	fetchQQUserPlaylists = spotify.QQUserPlaylists
	fetchQQPlaylist      = spotify.QQPlaylist
	fetchQQSongMedia     = spotify.QQSongMedia
	resolveQQPlaylistID  = spotify.ResolveQQPlaylistID
	searchSpotifyForQQ   = spotify.Search
	resolveSpotifyForQQ  = spotify.ResolveMedia
	searchNetEaseForQQ   = spotify.SearchNetEaseSongIDs
)

type qqImportState struct {
	open           bool
	targetHybridID string // "" means create a new hybrid playlist named after the QQ playlist
	createNew      bool
	autoShuffle    bool
	input          string
	err            string
	status         string

	loginWin *mygo.Window
	loginGen int
	logging  bool

	playlists        []spotify.QQPlaylistSummary
	playlistsLoading bool
	playlistsErr     string
	playlistsGen     int
	listScroll       ui.ScrollState

	importing    bool
	importGen    int
	importCancel context.CancelFunc

	cache *qqCookieCache
}

type qqCookieCache struct {
	mu           sync.RWMutex
	cachedCookie string
	cookieLoaded bool
}

var qqCacheInitMu sync.Mutex

func (a *app) qqCookieStore() *qqCookieCache {
	qqCacheInitMu.Lock()
	defer qqCacheInitMu.Unlock()
	if a.qq.cache == nil {
		a.qq.cache = &qqCookieCache{}
	}
	return a.qq.cache
}

func (a *app) syncQQCookieCache(cookie string) {
	c := a.qqCookieStore()
	c.mu.Lock()
	c.cachedCookie = cookie
	c.cookieLoaded = true
	c.mu.Unlock()
}

func (a *app) qqPlaybackCookie() string {
	c := a.qqCookieStore()
	c.mu.RLock()
	loaded := c.cookieLoaded
	cookie := c.cachedCookie
	c.mu.RUnlock()
	if loaded {
		return cookie
	}
	cookie = a.settings.qqCookie()
	a.syncQQCookieCache(cookie)
	return cookie
}

func (a *app) openQQImport(targetHybridID string) {
	st := &a.qq
	st.open = true
	st.targetHybridID = targetHybridID
	st.createNew = targetHybridID == ""
	if !st.importing {
		st.err = ""
		st.status = ""
	}
	if !st.autoShuffle && !st.importing && st.input == "" && len(st.playlists) == 0 {
		st.autoShuffle = true
	}
	cookie := a.settings.qqCookie()
	a.syncQQCookieCache(cookie)
	if a.settings.QQUIN != "" && cookie != "" && len(st.playlists) == 0 && !st.playlistsLoading {
		a.loadQQPlaylists()
	}
}

func (a *app) closeQQLoginWindow() {
	a.qq.loginGen++
	if a.qq.loginWin != nil {
		w := a.qq.loginWin
		a.qq.loginWin = nil
		w.Close()
	}
	a.qq.logging = false
}

func (a *app) cancelQQImport() {
	a.qq.importGen++
	if a.qq.importCancel != nil {
		a.qq.importCancel()
		a.qq.importCancel = nil
	}
	if a.qq.importing {
		a.qq.importing = false
		a.qq.status = ""
		a.toast = "已取消 QQ 音乐歌单导入"
	}
}

var qqCookieURLs = []string{"https://y.qq.com/", "https://u.y.qq.com/", "https://c.y.qq.com/"}

func (a *app) signOutQQ() {
	a.closeQQLoginWindow()
	if a.win != nil {
		clearWebViewCookies(qqCookieURLs)
	}
	a.settings.clearQQAccount()
	a.settings.save()
	a.syncQQCookieCache("")
	a.qq.playlists = nil
	a.qq.playlistsErr = ""
	a.qq.playlistsLoading = false
	a.qq.playlistsGen++
	a.rebuildQQLists()
	a.toast = "已退出 QQ 音乐账号"
}

func (a *app) loadQQLibrary() {
	cookie := a.settings.qqCookie()
	a.syncQQCookieCache(cookie)
	a.rebuildQQLists()
	if a.settings.QQUIN != "" && cookie != "" {
		a.loadQQPlaylists()
		if a.settings.QQAvatarURL == "" || a.settings.QQNickname == "" {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				acc, err := fetchQQAccount(ctx, cookie)
				if err != nil || acc == nil {
					return
				}
				a.post(func() {
					if a.quitting || a.settings.QQUIN != acc.UIN {
						return
					}
					if acc.AvatarURL != "" {
						a.settings.QQAvatarURL = acc.AvatarURL
					}
					if acc.Nickname != "" {
						a.settings.QQNickname = acc.Nickname
					}
					a.settings.save()
				})
			}()
		}
	}
}

func (a *app) rebuildQQLists() {
	seen := map[string]bool{}
	hidden := make(map[string]bool, len(a.settings.HiddenQQIDs))
	for _, id := range a.settings.HiddenQQIDs {
		hidden[id] = true
	}
	lists := make([]spotify.Playlist, 0, len(a.qq.playlists)+len(a.settings.QQPlaylists))
	addSummary := func(s spotify.QQPlaylistSummary) {
		if s.ID == "" || seen[s.ID] || hidden[s.ID] {
			return
		}
		seen[s.ID] = true
		name := strings.TrimSpace(s.Name)
		if name == "" {
			name = "QQ 音乐歌单 " + s.ID
		}
		lists = append(lists, spotify.Playlist{
			ID:         spotify.QQPlaylistID(s.ID),
			Name:       name,
			CoverURL:   s.CoverURL,
			TrackCount: s.TrackCount,
		})
	}
	for _, s := range a.qq.playlists {
		addSummary(s)
	}
	for _, s := range a.settings.QQPlaylists {
		addSummary(s)
	}
	a.qqLists = lists
}

var addQQPlaylistTrack = spotify.QQPlaylistAddTrack

func (a *app) writableQQPlaylists(excludeURI string) []spotify.QQPlaylistSummary {
	if !spotify.HasQQAuthCookie(a.qqPlaybackCookie()) {
		return nil
	}
	excludeID := spotify.ParseQQPlaylistURI(excludeURI)
	hidden := make(map[string]bool, len(a.settings.HiddenQQIDs))
	for _, id := range a.settings.HiddenQQIDs {
		hidden[id] = true
	}
	out := make([]spotify.QQPlaylistSummary, 0, len(a.qq.playlists))
	seen := map[string]bool{}
	for _, s := range a.qq.playlists {
		if s.ID == "" || s.Subscribed || s.DirID <= 0 || s.ID == excludeID || hidden[s.ID] || seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		out = append(out, s)
	}
	return out
}

func (a *app) addTrackToQQPlaylist(pl spotify.QQPlaylistSummary, tr *spotify.Track) {
	if tr == nil {
		return
	}
	mid := tr.QQMusicMID()
	cookie := a.qqPlaybackCookie()
	if mid == "" || pl.DirID <= 0 || !spotify.HasQQAuthCookie(cookie) {
		a.toast = "请先登录 QQ 音乐账号"
		return
	}
	plURI := spotify.QQPlaylistID(pl.ID)
	name := strings.TrimSpace(pl.Name)
	if name == "" {
		name = "QQ 音乐歌单 " + pl.ID
	}
	trackCopy := *tr
	a.toast = "正在添加到「" + name + "」…"
	go func() {
		err := addQQPlaylistTrack(context.Background(), cookie, pl.DirID, mid)
		a.post(func() {
			if err != nil {
				log.Printf("qq add track %s -> dir %d: %v", mid, pl.DirID, err)
				a.toast = "添加到 QQ 音乐歌单失败：" + err.Error()
				return
			}
			if cached := a.playlists[plURI]; cached != nil {
				if !slices.ContainsFunc(cached.Tracks, func(t spotify.Track) bool { return t.ID == trackCopy.ID }) {
					cached.Tracks = append([]spotify.Track{trackCopy}, cached.Tracks...)
					cached.TrackCount = len(cached.Tracks)
				}
			}
			for i := range a.qqLists {
				if a.qqLists[i].ID == plURI {
					a.qqLists[i].TrackCount++
					break
				}
			}
			a.toast = "已添加到「" + name + "」"
		})
	}()
}

func (a *app) unhideQQPlaylist(qqID string) {
	if i := slices.Index(a.settings.HiddenQQIDs, qqID); i >= 0 {
		a.settings.HiddenQQIDs = slices.Delete(slices.Clone(a.settings.HiddenQQIDs), i, i+1)
	}
}

func (a *app) restoreHiddenQQPlaylists() {
	if len(a.settings.HiddenQQIDs) == 0 {
		return
	}
	a.settings.HiddenQQIDs = nil
	a.settings.save()
	a.rebuildQQLists()
	a.expandSidebarSection(sidebarSectionQQ)
	a.toast = "已恢复全部 QQ 音乐歌单"
}

func (a *app) addManualQQPlaylist(detail *spotify.QQPlaylistDetail) string {
	if detail == nil || detail.ID == "" {
		return ""
	}
	a.unhideQQPlaylist(detail.ID)
	summary := spotify.QQPlaylistSummary{
		ID:         detail.ID,
		Name:       strings.TrimSpace(detail.Name),
		CoverURL:   detail.CoverURL,
		TrackCount: detail.TrackCount,
	}
	if summary.Name == "" {
		summary.Name = "QQ 音乐歌单 " + detail.ID
	}
	if idx := slices.IndexFunc(a.settings.QQPlaylists, func(s spotify.QQPlaylistSummary) bool { return s.ID == detail.ID }); idx >= 0 {
		a.settings.QQPlaylists[idx] = summary
	} else {
		a.settings.QQPlaylists = slices.Insert(a.settings.QQPlaylists, 0, summary)
	}
	a.settings.save()
	a.rebuildQQLists()
	a.expandSidebarSection(sidebarSectionQQ)
	return spotify.QQPlaylistID(detail.ID)
}

func (a *app) removeQQPlaylist(plID string) {
	qqID := spotify.ParseQQPlaylistURI(plID)
	if qqID == "" {
		return
	}
	changed := false
	if idx := slices.IndexFunc(a.settings.QQPlaylists, func(s spotify.QQPlaylistSummary) bool { return s.ID == qqID }); idx >= 0 {
		a.settings.QQPlaylists = slices.Delete(slices.Clone(a.settings.QQPlaylists), idx, idx+1)
		changed = true
	}
	if slices.ContainsFunc(a.qq.playlists, func(s spotify.QQPlaylistSummary) bool { return s.ID == qqID }) {
		if !slices.Contains(a.settings.HiddenQQIDs, qqID) {
			a.settings.HiddenQQIDs = append(slices.Clone(a.settings.HiddenQQIDs), qqID)
			changed = true
		}
	}
	if !changed {
		return
	}
	a.settings.save()
	a.unpinPlaylist(plID)
	gone := func(r route) bool { return r.page == pagePlaylist && r.playlist == plID }
	a.history = slices.DeleteFunc(a.history, gone)
	a.forward = slices.DeleteFunc(a.forward, gone)
	if gone(a.route) {
		r := route{page: pageHome}
		if n := len(a.history); n > 0 {
			r, a.history = a.history[n-1], a.history[:n-1]
		}
		a.showAgain(r)
	}
	a.rebuildQQLists()
	a.toast = "已从 QQ 音乐歌单列表移除"
}

func qqDetailToPlaylist(detail *spotify.QQPlaylistDetail) *spotify.Playlist {
	tracks := make([]spotify.Track, 0, len(detail.Tracks))
	for _, item := range detail.Tracks {
		if item.MID == "" || item.Name == "" {
			continue
		}
		tracks = append(tracks, item.ToTrack())
	}
	name := strings.TrimSpace(detail.Name)
	if name == "" {
		name = "QQ 音乐歌单 " + detail.ID
	}
	return &spotify.Playlist{
		ID:         spotify.QQPlaylistID(detail.ID),
		Name:       name,
		CoverURL:   detail.CoverURL,
		TrackCount: max(detail.TrackCount, len(tracks)),
		Tracks:     tracks,
	}
}

func (a *app) requestQQPlaylist(id string, thenPlay, refresh bool) {
	qqID := spotify.ParseQQPlaylistURI(id)
	if qqID == "" {
		a.plErr[id] = "无效的 QQ 音乐歌单"
		return
	}
	if pl := a.playlists[id]; pl != nil && !refresh {
		if thenPlay {
			a.playPlaylist(pl)
		}
		return
	}
	if a.loadingPl[id] {
		if thenPlay {
			if a.plThenPlay == nil {
				a.plThenPlay = map[string]bool{}
			}
			a.plThenPlay[id] = true
		}
		return
	}
	a.loadingPl[id] = true
	if thenPlay {
		if a.plThenPlay == nil {
			a.plThenPlay = map[string]bool{}
		}
		a.plThenPlay[id] = true
	}
	delete(a.plErr, id)
	cookie := a.qqPlaybackCookie()
	asked := time.Now()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		detail, err := fetchQQPlaylist(ctx, cookie, qqID)
		var pl *spotify.Playlist
		if err == nil && detail != nil {
			pl = qqDetailToPlaylist(detail)
		}
		a.post(func() {
			if a.quitting {
				return
			}
			playNow := a.plThenPlay[id]
			delete(a.plThenPlay, id)
			a.receivePlaylist(id, pl, err, playNow, asked)
			if err == nil && pl != nil {
				for i := range a.qqLists {
					if a.qqLists[i].ID == id {
						a.qqLists[i].Name = pl.Name
						a.qqLists[i].CoverURL = pl.CoverURL
						a.qqLists[i].TrackCount = pl.TrackCount
					}
				}
			}
		})
	}()
}

func (a *app) importQQPlaylistIntoHybrid(srcID, qqID, dstHybridID string) {
	a.toast = "正在读取 QQ 音乐歌单并加入混合歌单…"
	cookie := a.qqPlaybackCookie()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		detail, err := fetchQQPlaylist(ctx, cookie, qqID)
		a.post(func() {
			if a.quitting {
				return
			}
			if err != nil || detail == nil {
				a.toast = "读取 QQ 音乐歌单失败，请稍后再试"
				return
			}
			pl := qqDetailToPlaylist(detail)
			if a.playlists == nil {
				a.playlists = map[string]*spotify.Playlist{}
			}
			a.playlists[srcID] = pl
			a.addManyToHybrid(dstHybridID, pl.Tracks)
		})
	}()
}

func (a *app) loadQQPlaylists() {
	uin := a.settings.QQUIN
	cookie := a.settings.qqCookie()
	a.syncQQCookieCache(cookie)
	if uin == "" || cookie == "" {
		return
	}
	a.qq.playlistsGen++
	gen := a.qq.playlistsGen
	a.qq.playlistsLoading = true
	a.qq.playlistsErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		lists, err := fetchQQUserPlaylists(ctx, cookie, uin)
		a.post(func() {
			if a.qq.playlistsGen != gen || a.quitting {
				return
			}
			a.qq.playlistsLoading = false
			if err != nil {
				a.qq.playlistsErr = "读取 QQ 音乐歌单失败：" + err.Error()
				return
			}
			a.qq.playlists = lists
			a.rebuildQQLists()
		})
	}()
}

func (a *app) openQQLogin() {
	if a.qq.logging {
		return
	}
	a.closeQQLoginWindow()
	a.qq.loginGen++
	gen := a.qq.loginGen
	a.qq.logging = true
	a.qq.err = ""
	a.qq.status = "请在弹出的窗口中扫码登录 QQ 音乐，登录成功后将自动读取歌单…"

	clearWebViewCookies(qqCookieURLs)

	w := mygo.NewWindow(mygo.WindowOptions{
		Title:  "扫码登录 QQ 音乐",
		URL:    "https://y.qq.com/",
		Width:  980,
		Height: 680,
	})
	a.qq.loginWin = w
	w.OnClose(func(*mygo.CloseEvent) {
		if a.qq.loginWin == w {
			a.qq.loginWin = nil
		}
		if a.qq.loginGen == gen {
			a.qq.loginGen++
			a.qq.logging = false
			if a.qq.err == "" {
				a.qq.status = ""
			}
			a.redraw()
		}
	})
	w.Show()
	w.Focus()

	cookieURLs := qqCookieURLs
	go func() {
		lastChecked := ""
		var retryAt time.Time
		deadline := time.Now().Add(5 * time.Minute)
		ticker := time.NewTicker(1200 * time.Millisecond)
		defer ticker.Stop()

		for time.Now().Before(deadline) {
			<-ticker.C
			var active bool
			mygo.RunOnMain(func() {
				active = !a.quitting && a.qq.loginGen == gen && a.qq.loginWin == w
			})
			if !active {
				return
			}

			var cookie string
			mygo.RunOnMain(func() {
				cookie = collectWebViewCookies(cookieURLs)
			})
			if !spotify.HasQQAuthCookie(cookie) || (cookie == lastChecked && time.Now().Before(retryAt)) {
				continue
			}
			lastChecked = cookie

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			acc, err := fetchQQAccount(ctx, cookie)
			cancel()
			if err != nil || acc == nil {
				retryAt = time.Now().Add(4 * time.Second)
				continue
			}

			a.post(func() {
				if a.qq.loginGen != gen || a.quitting {
					return
				}
				a.closeQQLoginWindow()
				a.settings.setQQAccount(acc.UIN, acc.Nickname, cookie)
				a.settings.QQAvatarURL = acc.AvatarURL
				a.settings.save()
				a.syncQQCookieCache(cookie)
				a.qq.status = ""
				a.qq.err = ""
				a.toast = "已登录 QQ 音乐：" + acc.Nickname
				a.loadQQPlaylists()
			})
			return
		}

		a.post(func() {
			if a.qq.loginGen == gen {
				a.closeQQLoginWindow()
				a.qq.err = "等待 QQ 音乐扫码登录超时，请重试"
				a.qq.status = ""
			}
		})
	}()
}

func (a *app) startQQImportFromInput() {
	raw := strings.TrimSpace(a.qq.input)
	if raw == "" {
		a.qq.err = "请输入 QQ 音乐歌单链接或歌单 ID"
		return
	}
	a.startQQImport("", raw, "")
}

func (a *app) startQQImportBySummary(pl spotify.QQPlaylistSummary) {
	if a.qq.targetHybridID == "" {
		a.unhideQQPlaylist(pl.ID)
		a.settings.save()
		a.rebuildQQLists()
		a.qq.open = false
		a.expandSidebarSection(sidebarSectionQQ)
		a.open(route{page: pagePlaylist, playlist: spotify.QQPlaylistID(pl.ID)})
		return
	}
	a.startQQImport(pl.ID, "", pl.Name)
}

func (a *app) startQQImport(playlistID, rawInput, fallbackTitle string) {
	if a.qq.importing {
		return
	}
	if a.qq.importCancel != nil {
		a.qq.importCancel()
	}
	a.qq.importGen++
	gen := a.qq.importGen
	ctx, cancel := context.WithCancel(context.Background())
	a.qq.importCancel = cancel
	a.qq.importing = true
	a.qq.err = ""
	a.qq.status = "正在读取 QQ 音乐歌单…"

	cookie := a.settings.qqCookie()
	a.syncQQCookieCache(cookie)
	toHybrid := a.qq.targetHybridID != ""
	targetID := a.qq.targetHybridID
	if a.qq.createNew {
		targetID = ""
	}
	autoShuffle := a.qq.autoShuffle

	go func() {
		defer cancel()

		pid := strings.TrimSpace(playlistID)
		if pid == "" {
			resolved, err := resolveQQPlaylistID(ctx, rawInput)
			if err != nil {
				a.post(func() {
					if a.qq.importGen != gen {
						return
					}
					a.qq.importing = false
					a.qq.importCancel = nil
					a.qq.status = ""
					a.qq.err = err.Error()
				})
				return
			}
			pid = resolved
		}

		detail, err := fetchQQPlaylist(ctx, cookie, pid)
		if err != nil {
			a.post(func() {
				if a.qq.importGen != gen {
					return
				}
				a.qq.importing = false
				a.qq.importCancel = nil
				a.qq.status = ""
				a.qq.err = "读取 QQ 音乐歌单失败：" + err.Error()
			})
			return
		}
		if len(detail.Tracks) == 0 {
			a.post(func() {
				if a.qq.importGen != gen {
					return
				}
				a.qq.importing = false
				a.qq.importCancel = nil
				a.qq.status = ""
				a.qq.err = "该 QQ 音乐歌单没有可导入的歌曲"
			})
			return
		}
		if ctx.Err() != nil {
			return
		}

		title := detail.Name
		if title == "" {
			title = fallbackTitle
		}
		pl := qqDetailToPlaylist(detail)
		if pl.Name == "" {
			pl.Name = title
		}

		a.post(func() {
			if a.qq.importGen != gen || a.quitting {
				return
			}
			if !toHybrid {
				a.qq.importing = false
				a.qq.importCancel = nil
				a.qq.status = ""
				a.qq.open = false
				a.qq.input = ""
				if a.playlists == nil {
					a.playlists = map[string]*spotify.Playlist{}
				}
				a.playlists[pl.ID] = pl
				plID := a.addManualQQPlaylist(detail)
				a.open(route{page: pagePlaylist, playlist: plID})
				a.toast = fmt.Sprintf("已添加 QQ 音乐歌单「%s」（%d 首）", pl.Name, len(pl.Tracks))
				return
			}
			a.finishQQImport(targetID, detail.ID, title, pl.Tracks, autoShuffle)
		})
	}()
}

func (a *app) finishQQImport(targetID, qqID, title string, tracks []spotify.Track, autoShuffle bool) {
	a.qq.importing = false
	a.qq.importCancel = nil
	a.qq.status = ""
	a.qq.open = false
	a.qq.input = ""

	dstID := targetID
	if dstID == "" || a.hybridEntryIndex(dstID) < 0 {
		name := title
		if name == "" {
			name = "QQ 音乐歌单 " + qqID
		}
		made := a.createHybridPlaylist(name, nil)
		if made == nil {
			return
		}
		dstID = made.ID
	}
	added, skipped := a.addManyToHybrid(dstID, tracks)
	if autoShuffle && len(a.playlists[dstID].Tracks) >= 2 {
		a.shuffleHybridPlaylist(dstID)
	}
	a.open(route{page: pagePlaylist, playlist: dstID})

	switch {
	case added == 0 && skipped > 0:
		a.toast = "QQ 音乐歌单中的歌曲已全部在混合歌单中"
	case skipped > 0:
		a.toast = fmt.Sprintf("已导入 %d 首 QQ 音乐歌曲（跳过 %d 首重复）· 不可播时将自动切换 Spotify", added, skipped)
	default:
		a.toast = fmt.Sprintf("已直接导入 %d 首 QQ 音乐歌曲 · 默认走 QQ 音乐播放，不可播时自动切换 Spotify", added)
	}
}

// resolveQQPlayback resolves a QQ Music track for playback:
//  1. Default: fetch the direct audio stream from QQ Music's vkey API.
//  2. Fallback 1: if unavailable/trial-only on QQ Music, check the user's local/cloud library.
//  3. Fallback 2: if still unavailable, search Spotify and play the matched Spotify track.
func (a *app) resolveQQPlayback(ctx context.Context, tr spotify.Track) (*spotify.Media, error) {
	mid := tr.QQMusicMID()
	if mid == "" {
		return nil, spotify.ErrQQUnavailable
	}
	cookie := a.qqPlaybackCookie()
	uin := spotify.ParseQQCookieUIN(cookie)
	media, qqErr := fetchQQSongMedia(ctx, cookie, uin, mid)
	if qqErr == nil && media != nil {
		if err := probeExternalMedia(ctx, media); err != nil {
			log.Printf("QQ 音乐: %q (%s) direct stream unusable (%v), falling back", tr.Name, tr.ID, err)
			media, qqErr = nil, spotify.ErrQQUnavailable
		} else {
			if media.Duration <= 0 {
				media.Duration = tr.Length()
			}
			a.setExternalResolvedSource(tr.ID, "QQ 音乐")
			return media, nil
		}
	}
	if qqErr == nil {
		qqErr = spotify.ErrQQUnavailable
	}
	if m, err := a.resolveExternalFallback(ctx, "QQ 音乐", tr, qqErr, searchSpotifyForQQ, resolveSpotifyForQQ); err == nil && m != nil {
		return m, nil
	} else {
		var thr *spotify.Throttled
		if errors.As(err, &thr) || ctx.Err() != nil {
			return nil, err
		}
	}
	// 3. Cross-provider fallback: try NetEase when neither QQ Music nor Spotify has this track.
	if ids := searchNetEaseForQQ(tr); len(ids) > 0 {
		neCookie := a.neteasePlaybackCookie()
		for i, id := range ids {
			if i >= 3 || ctx.Err() != nil {
				break
			}
			m, err := fetchNetEaseSongMedia(ctx, neCookie, id)
			if err != nil || m == nil {
				continue
			}
			if probeExternalMedia(ctx, m) != nil {
				continue
			}
			if m.Duration <= 0 {
				m.Duration = tr.Length()
			}
			a.setExternalResolvedSource(tr.ID, "QQ 音乐（已切换 网易云）")
			log.Printf("QQ 音乐: %q (%s) unavailable on QQ/Spotify, playing NetEase fallback netease:%d", tr.Name, tr.ID, id)
			return m, nil
		}
	}
	return nil, qqErr
}

func (a *app) qqImportDialog(c *ui.Context) {
	p := a.pal
	st := &a.qq
	ui.DialogBase(c.Key("qq-import"), &st.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.38))
		panel.Width(480).Padding(24).Gap(14).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})
		a.styleGlassPanel(panel, 20, p.bg, p.hairline, 60, 24, ui.RGBA(0, 0, 0, 0.4))

		toHybrid := st.targetHybridID != ""
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				heading := "添加 QQ 音乐歌单"
				subtitle := "默认走 QQ 音乐直接播放，无版权或仅试听时自动切换本地或 Spotify，也可随时加入混合歌单。"
				if toHybrid {
					heading = "从 QQ 音乐歌单导入"
					subtitle = "直接导入 QQ 音乐歌单到混合歌单。默认走 QQ 音乐播放，无版权或仅试听时自动切换本地或 Spotify。"
				}
				ui.Text(c, heading).FontSize(17).FontWeight(700)
				ui.Text(c, subtitle).FontSize(12).TextColor(p.muted)
			})
			if iconButton(c.Key("close-qq"), iconX, 14, p.muted, "关闭").Clicked() {
				st.open = false
			}
		})

		if toHybrid {
			targetName := "当前混合歌单"
			if pl := a.playlists[st.targetHybridID]; pl != nil {
				targetName = pl.Name
			}
			mode := 0
			if st.createNew {
				mode = 1
			}
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "导入到").FontSize(12).TextColor(p.muted)
				if segmented(c.Key("qq-dst-mode"), &mode, "「"+targetName+"」", "新建混合歌单") {
					st.createNew = mode == 1
				}
			})
		}

		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "粘贴 QQ 音乐歌单链接或 ID（公开歌单免登录）").FontSize(12).FontWeight(600).TextColor(p.muted)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				in := ui.TextInput(c.Key("qq-url"), &st.input).
					Placeholder("例如：https://y.qq.com/n/ryqq/playlist/8830633219 或 8830633219").
					Label("QQ 音乐歌单链接或 ID").FontSize(13).Grow(1).Disabled(st.importing)
				if in.Submitted() && !st.importing {
					a.startQQImportFromInput()
				}
				actionText := "添加"
				if toHybrid {
					actionText = "导入"
				}
				goBtn := pillButton(c.Key("qq-go"), nil, actionText, p.accent, p.onAccent)
				if st.importing || strings.TrimSpace(st.input) == "" {
					goBtn.Disabled(true).Opacity(0.5)
				}
				if goBtn.Clicked() {
					a.startQQImportFromInput()
				}
			})
		})

		if toHybrid {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, "导入完成后自动打乱顺序").FontSize(12.5).TextColor(p.text).Grow(1)
				ui.Switch(c.Key("qq-autoshuffle"), &st.autoShuffle).Label("导入完成后自动打乱顺序").Disabled(st.importing)
			})
		}

		if st.importing {
			ui.Row(c).Padding(12).Gap(10).Radius(12).Background(p.hover).AlignItems(ui.Center).Children(func() {
				ui.Text(c, st.status).FontSize(12.5).FontWeight(500).Grow(1)
				if ui.Button(c.Key("qq-cancel-import"), "取消").Clicked() {
					a.cancelQQImport()
				}
			})
		} else if st.status != "" {
			ui.Text(c, st.status).FontSize(12).TextColor(p.muted)
		}
		if st.err != "" {
			ui.Text(c, st.err).FontSize(12).TextColor(p.accent)
		}

		ui.Box(c).Height(1).Background(p.hairline)

		loggedIn := a.settings.QQUIN != "" && a.qqPlaybackCookie() != ""
		ui.Column(c).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				title := "我的 QQ 音乐歌单"
				if loggedIn && a.settings.QQNickname != "" {
					title = "我的 QQ 音乐歌单 · " + a.settings.QQNickname
				}
				ui.Text(c, title).FontSize(13).FontWeight(600).Grow(1).SingleLine()
				if loggedIn {
					if len(a.settings.HiddenQQIDs) > 0 {
						if ui.Button(c.Key("qq-restore-hidden"), fmt.Sprintf("恢复已移除(%d)", len(a.settings.HiddenQQIDs))).Disabled(st.importing).Clicked() {
							a.restoreHiddenQQPlaylists()
						}
					}
					if ui.Button(c.Key("qq-refresh"), "刷新").Disabled(st.playlistsLoading || st.importing).Clicked() {
						a.loadQQPlaylists()
					}
					if ui.Button(c.Key("qq-logout"), "退出").Disabled(st.importing).Clicked() {
						a.signOutQQ()
					}
				} else {
					label := "扫码登录 QQ 音乐"
					if st.logging {
						label = "等待扫码…"
					}
					if ui.Button(c.Key("qq-login"), label).Disabled(st.logging || st.importing).Clicked() {
						a.openQQLogin()
					}
				}
			})

			switch {
			case !loggedIn:
				ui.Text(c, "扫码登录后可直接导入你的「我喜欢」、自建歌单和收藏歌单。").FontSize(12).TextColor(p.muted)
			case st.playlistsLoading:
				ui.Text(c, "正在读取你的 QQ 音乐歌单…").FontSize(12).TextColor(p.muted).Padding(8, 0)
			case st.playlistsErr != "":
				ui.Text(c, st.playlistsErr).FontSize(12).TextColor(p.accent)
			case len(st.playlists) == 0:
				ui.Text(c, "没有读取到歌单，点击上方「刷新」重试。").FontSize(12).TextColor(p.muted)
			default:
				ui.Scroll(c.Key("qq-pl-list")).Height(200).TrackScroll(&st.listScroll).Children(func() {
					ui.Column(c).Gap(4).Children(func() {
						for _, pl := range st.playlists {
							row := ui.ButtonBase(c.Key(pl.ID)).Height(44).PaddingX(8).Gap(10).Radius(8).
								AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(pl.Name).Disabled(st.importing)
							if row.Hovered() {
								row.Background(p.hover)
							}
							row.Children(func() {
								a.cover(c, pl.CoverURL, 80, 30, 6).Shrink(0)
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									ui.Text(c, pl.Name).FontSize(13).FontWeight(500).SingleLine()
									sub := fmt.Sprintf("%d 首", pl.TrackCount)
									if pl.Subscribed {
										sub += " · 收藏"
									}
									ui.Text(c, sub).FontSize(11).TextColor(p.muted).SingleLine()
								})
								rowAction := "打开"
								if toHybrid {
									rowAction = "导入"
								}
								ui.Text(c, rowAction).FontSize(12).FontWeight(600).TextColor(p.accent).Shrink(0)
							})
							if row.Clicked() {
								a.startQQImportBySummary(pl)
							}
						}
					})
				})
			}
		})
	})
}
