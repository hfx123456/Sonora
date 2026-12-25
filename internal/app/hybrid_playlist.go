package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/localmusic"
	"vinyl/internal/spotify"
)

type hybridTrackRecord struct {
	UID     string        `json:"uid"`
	AddedAt int64         `json:"addedAt"`
	Track   spotify.Track `json:"track"`
}

type hybridPlaylistEntry struct {
	ID            string              `json:"id"`
	Name          string              `json:"name"`
	Description   string              `json:"description,omitempty"`
	CreatedAt     int64               `json:"createdAt"`
	UpdatedAt     int64               `json:"updatedAt"`
	Tracks        []hybridTrackRecord `json:"tracks,omitempty"`
	DeletedTracks map[string]int64    `json:"deletedTracks,omitempty"`
}

type hybridPlaylistFile struct {
	Version          int                   `json:"version"`
	Playlists        []hybridPlaylistEntry `json:"playlists"`
	DeletedPlaylists map[string]int64      `json:"deletedPlaylists,omitempty"`
}

type hybridPlaylistStore struct {
	path             string
	entries          []hybridPlaylistEntry
	deletedPlaylists map[string]int64
}

var statHybridLocalFile = os.Stat

func hybridPlaylistsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "hybrid-playlists.json"), nil
}

func loadHybridPlaylistsFrom(path string) hybridPlaylistStore {
	st := hybridPlaylistStore{path: path}
	if path == "" {
		return st
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return st
	}
	var raw hybridPlaylistFile
	if err := json.Unmarshal(data, &raw); err != nil || raw.Version != 1 {
		return st
	}
	for _, entry := range raw.Playlists {
		if !spotify.IsHybridPlaylistID(entry.ID) || strings.TrimSpace(entry.Name) == "" {
			continue
		}
		for i := range entry.Tracks {
			if entry.Tracks[i].UID == "" {
				entry.Tracks[i].UID = "h-" + randomHexID(6)
			}
			entry.Tracks[i].Track.UID = entry.Tracks[i].UID
		}
		st.entries = append(st.entries, entry)
	}
	if len(raw.DeletedPlaylists) > 0 {
		st.deletedPlaylists = make(map[string]int64, len(raw.DeletedPlaylists))
		for id, ts := range raw.DeletedPlaylists {
			if spotify.IsHybridPlaylistID(id) && ts > 0 {
				st.deletedPlaylists[id] = ts
			}
		}
	}
	return st
}

func (s *hybridPlaylistStore) snapshot() hybridPlaylistFile {
	var del map[string]int64
	if len(s.deletedPlaylists) > 0 {
		del = make(map[string]int64, len(s.deletedPlaylists))
		for k, v := range s.deletedPlaylists {
			del[k] = v
		}
	}
	return hybridPlaylistFile{
		Version:          1,
		Playlists:        cloneHybridEntries(s.entries),
		DeletedPlaylists: del,
	}
}

func (s *hybridPlaylistStore) save() error {
	if s.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(s.snapshot(), "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	return writeAtomic(s.path, b)
}

func (a *app) loadHybridPlaylists() {
	path, err := hybridPlaylistsPath()
	if err != nil {
		return
	}
	a.hybridStore = loadHybridPlaylistsFrom(path)
	a.refreshHybridPlaylists()
}

func normalizeLocalPathKey(path string) string {
	clean := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(clean)
	}
	return clean
}

func trackIdentityKey(name, artists string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return ""
	}
	return n + "\n" + strings.ToLower(strings.TrimSpace(artists))
}

// hybridTrackDedupKey identifies the same song across different sources
// (Spotify, NetEase, local, cloud) using Simplified Chinese + folded title & artists.
func hybridTrackDedupKey(tr spotify.Track) string {
	return tr.DedupKey()
}

type hybridHydrationIndex struct {
	byID      map[string]spotify.Track
	byPath    map[string]spotify.Track
	byName    map[string]spotify.Track
	ambiguous map[string]bool
}

func buildHybridHydrationIndex(localTracks []spotify.Track) hybridHydrationIndex {
	idx := hybridHydrationIndex{
		byID:      make(map[string]spotify.Track, len(localTracks)),
		byPath:    make(map[string]spotify.Track, len(localTracks)),
		byName:    make(map[string]spotify.Track, len(localTracks)),
		ambiguous: map[string]bool{},
	}
	for _, tr := range localTracks {
		if tr.ID != "" {
			idx.byID[tr.ID] = tr
		}
		if tr.LocalPath != "" {
			idx.byPath[normalizeLocalPathKey(tr.LocalPath)] = tr
		}
		if !tr.Cloud() {
			if nk := trackIdentityKey(tr.Name, tr.ArtistNames()); nk != "" {
				if _, exists := idx.byName[nk]; exists {
					idx.ambiguous[nk] = true
				} else {
					idx.byName[nk] = tr
				}
			}
		}
	}
	return idx
}

func hydrateHybridTrack(tr spotify.Track, idx hybridHydrationIndex, signedIn, cloudOffline bool) spotify.Track {
	uid := tr.UID
	switch {
	case tr.NetEase() || tr.QQMusic():
		// Direct NetEase and QQ Music tracks play via their own audio APIs by default
		// and automatically fall back to local/cloud or Spotify at playback time.
		tr.Unplayable = false
		tr.LocalError = ""
	case tr.Cloud():
		if live, ok := idx.byID[tr.ID]; ok {
			tr = live
		}
		if localmusic.CachedCloudAudio(tr.ID) != "" {
			tr.Unplayable = false
			tr.LocalError = ""
		} else if cloudOffline {
			tr.Unplayable = true
			tr.LocalError = "云盘离线且未缓存"
		} else if tr.CloudURL == "" {
			tr.Unplayable = true
			tr.LocalError = "云盘来源已移除"
		}
	case tr.Local():
		if live, ok := idx.byID[tr.ID]; ok {
			tr = live
		} else if tr.LocalPath != "" {
			if live, ok := idx.byPath[normalizeLocalPathKey(tr.LocalPath)]; ok {
				tr = live
			} else if info, err := statHybridLocalFile(tr.LocalPath); err == nil && info != nil && !info.IsDir() {
				tr.Unplayable = false
				tr.LocalError = ""
			} else if nk := trackIdentityKey(tr.Name, tr.ArtistNames()); nk != "" && !idx.ambiguous[nk] {
				if matched, ok := idx.byName[nk]; ok {
					tr = matched
				} else {
					tr.Unplayable = true
					tr.LocalError = "本地文件缺失"
				}
			} else {
				tr.Unplayable = true
				tr.LocalError = "本地文件缺失"
			}
		} else {
			tr.Unplayable = true
			tr.LocalError = "本地文件缺失"
		}
	default:
		if !signedIn {
			tr.Unplayable = true
			tr.LocalError = "需登录 Spotify"
		} else if tr.LocalError == "需登录 Spotify" {
			tr.Unplayable = false
			tr.LocalError = ""
		}
	}
	tr.UID = uid
	return tr
}

func hybridCoverURL(tracks []spotify.Track) string {
	for _, tr := range tracks {
		if tr.Album.PicURL != "" {
			return tr.Album.PicURL
		}
	}
	return ""
}

func (a *app) buildHybridPlaylist(entry hybridPlaylistEntry, idx hybridHydrationIndex) *spotify.Playlist {
	signedIn := a.profile != nil
	tracks := make([]spotify.Track, len(entry.Tracks))
	for i, rec := range entry.Tracks {
		tr := rec.Track
		tr.UID = rec.UID
		tracks[i] = hydrateHybridTrack(tr, idx, signedIn, a.cloudOffline)
	}
	return &spotify.Playlist{
		ID:          entry.ID,
		Name:        entry.Name,
		Description: entry.Description,
		CoverURL:    hybridCoverURL(tracks),
		TrackCount:  len(tracks),
		Tracks:      tracks,
	}
}

func (a *app) refreshHybridPlaylists() {
	if a.playlists == nil {
		a.playlists = map[string]*spotify.Playlist{}
	}
	idx := buildHybridHydrationIndex(a.localTracks)
	hybrids := make([]spotify.Playlist, 0, len(a.hybridStore.entries))
	for _, entry := range a.hybridStore.entries {
		pl := a.buildHybridPlaylist(entry, idx)
		a.playlists[pl.ID] = pl
		hybrids = append(hybrids, *pl)
	}
	a.hybrids = hybrids
	if a.route.page == pagePlaylist && spotify.IsHybridPlaylistID(a.route.playlist) {
		a.playlistOrderCache = playlistOrderCache{}
		a.playlistFilterCache = trackFilterCache{}
	}
}

func (a *app) hybridEntryIndex(id string) int {
	return slices.IndexFunc(a.hybridStore.entries, func(e hybridPlaylistEntry) bool { return e.ID == id })
}

func cloneHybridEntries(entries []hybridPlaylistEntry) []hybridPlaylistEntry {
	if len(entries) == 0 {
		return nil
	}
	cp := make([]hybridPlaylistEntry, len(entries))
	for i, e := range entries {
		e.Tracks = slices.Clone(e.Tracks)
		if len(e.DeletedTracks) > 0 {
			del := make(map[string]int64, len(e.DeletedTracks))
			for k, v := range e.DeletedTracks {
				del[k] = v
			}
			e.DeletedTracks = del
		}
		cp[i] = e
	}
	return cp
}

func (a *app) commitHybridStore(prev []hybridPlaylistEntry) bool {
	if err := a.hybridStore.save(); err != nil {
		log.Printf("hybrid playlists: %v", err)
		a.hybridStore.entries = prev
		a.refreshHybridPlaylists()
		a.toast = "保存混合歌单失败，请检查磁盘权限"
		return false
	}
	a.refreshHybridPlaylists()
	a.scheduleHybridGistSync()
	return true
}

func (a *app) newHybridPlaylist(tr *spotify.Track) {
	a.naming = nameDialog{open: true, add: tr, hybrid: true}
}

func (a *app) newHybridPlaylistFromPlaylist(pl *spotify.Playlist) {
	if pl == nil {
		return
	}
	a.naming = nameDialog{
		open:             true,
		name:             pl.Name,
		hybrid:           true,
		importPlaylistID: pl.ID,
	}
}

func (a *app) newHybridPlaylistFromTracks(defaultName string, tracks []spotify.Track) {
	a.naming = nameDialog{
		open:         true,
		name:         defaultName,
		hybrid:       true,
		importTracks: slices.Clone(tracks),
	}
}

func (a *app) createHybridPlaylist(name string, add *spotify.Track) *spotify.Playlist {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	now := time.Now().Unix()
	entry := hybridPlaylistEntry{
		ID:        spotify.HybridPlaylistPrefix + randomHexID(8),
		Name:      name,
		CreatedAt: now,
		UpdatedAt: now,
	}
	prev := cloneHybridEntries(a.hybridStore.entries)
	a.hybridStore.entries = slices.Insert(a.hybridStore.entries, 0, entry)
	if !a.commitHybridStore(prev) {
		return nil
	}
	a.expandSidebarSection(sidebarSectionHybrid)
	a.open(route{page: pagePlaylist, playlist: entry.ID})
	if add != nil {
		a.addToHybrid(entry.ID, add)
	} else {
		a.toast = "已创建混合歌单"
	}
	return a.playlists[entry.ID]
}

func (a *app) renameHybridPlaylist(id, name string) {
	name = strings.TrimSpace(name)
	i := a.hybridEntryIndex(id)
	if i < 0 || name == "" || a.hybridStore.entries[i].Name == name {
		return
	}
	prev := cloneHybridEntries(a.hybridStore.entries)
	a.hybridStore.entries[i].Name = name
	a.hybridStore.entries[i].UpdatedAt = time.Now().Unix()
	a.commitHybridStore(prev)
}

func (a *app) deleteHybridPlaylist(id string) {
	i := a.hybridEntryIndex(id)
	if i < 0 {
		return
	}
	prev := cloneHybridEntries(a.hybridStore.entries)
	prevDel := mapsCloneInt64(a.hybridStore.deletedPlaylists)
	a.hybridStore.entries = slices.Delete(a.hybridStore.entries, i, i+1)
	if a.hybridStore.deletedPlaylists == nil {
		a.hybridStore.deletedPlaylists = map[string]int64{}
	}
	a.hybridStore.deletedPlaylists[id] = time.Now().Unix()
	if !a.commitHybridStore(prev) {
		a.hybridStore.deletedPlaylists = prevDel
		return
	}
	delete(a.playlists, id)
	a.unpinPlaylist(id)
	gone := func(r route) bool { return r.page == pagePlaylist && r.playlist == id }
	a.history = slices.DeleteFunc(a.history, gone)
	a.forward = slices.DeleteFunc(a.forward, gone)
	if gone(a.route) {
		r := route{page: pageHome}
		if n := len(a.history); n > 0 {
			r, a.history = a.history[n-1], a.history[:n-1]
		}
		a.showAgain(r)
	}
	a.toast = "已删除混合歌单"
}

func (a *app) addToHybrid(pid string, tr *spotify.Track) {
	if tr == nil || tr.Episode {
		return
	}
	i := a.hybridEntryIndex(pid)
	if i < 0 {
		return
	}
	entry := &a.hybridStore.entries[i]
	dk := hybridTrackDedupKey(*tr)
	for idx, rec := range entry.Tracks {
		if rec.Track.ID == tr.ID {
			a.toast = "歌曲已在混合歌单中"
			return
		}
		if dk != "" && hybridTrackDedupKey(rec.Track) == dk {
			if tr.SourcePriority() > rec.Track.SourcePriority() {
				snap := *tr
				snap.UID = rec.UID
				if snap.LocalError == "需登录 Spotify" || snap.LocalError == "云盘离线且未缓存" {
					snap.LocalError = ""
					snap.Unplayable = false
				}
				prev := cloneHybridEntries(a.hybridStore.entries)
				now := time.Now().Unix()
				entry.Tracks[idx].Track = snap
				entry.UpdatedAt = now
				if !a.commitHybridStore(prev) {
					return
				}
				a.toast = "已替换为更高优先级音源"
				return
			}
			a.toast = "歌曲已在混合歌单中"
			return
		}
	}
	snap := *tr
	uid := "h-" + randomHexID(6)
	snap.UID = uid
	// Do not persist transient offline/auth warnings in the stored snapshot.
	if snap.LocalError == "需登录 Spotify" || snap.LocalError == "云盘离线且未缓存" {
		snap.LocalError = ""
		snap.Unplayable = false
	}
	prev := cloneHybridEntries(a.hybridStore.entries)
	now := time.Now().Unix()
	entry.Tracks = append(entry.Tracks, hybridTrackRecord{UID: uid, AddedAt: now, Track: snap})
	if len(entry.DeletedTracks) > 0 {
		delete(entry.DeletedTracks, uid)
		if dk != "" {
			delete(entry.DeletedTracks, dk)
		}
		if snap.ID != "" {
			delete(entry.DeletedTracks, snap.ID)
		}
	}
	entry.UpdatedAt = now
	if !a.commitHybridStore(prev) {
		return
	}
	a.toast = "已添加到混合歌单"
}

func (a *app) removeFromHybrid(pid, uid string) {
	if uid == "" {
		return
	}
	i := a.hybridEntryIndex(pid)
	if i < 0 {
		return
	}
	entry := &a.hybridStore.entries[i]
	ti := slices.IndexFunc(entry.Tracks, func(rec hybridTrackRecord) bool { return rec.UID == uid })
	if ti < 0 {
		return
	}
	prev := cloneHybridEntries(a.hybridStore.entries)
	removed := entry.Tracks[ti]
	now := time.Now().Unix()
	entry.Tracks = slices.Delete(slices.Clone(entry.Tracks), ti, ti+1)
	if entry.DeletedTracks == nil {
		entry.DeletedTracks = map[string]int64{}
	}
	entry.DeletedTracks[removed.UID] = now
	if dk := hybridTrackDedupKey(removed.Track); dk != "" {
		entry.DeletedTracks[dk] = now
	}
	if removed.Track.ID != "" {
		entry.DeletedTracks[removed.Track.ID] = now
	}
	entry.UpdatedAt = now
	if !a.commitHybridStore(prev) {
		return
	}
	if name := strings.TrimSpace(entry.Name); name != "" {
		a.toast = "已从「" + name + "」移除"
	} else {
		a.toast = "已从当前混合歌单移除"
	}
}

func (a *app) moveHybridTrack(pid, uid string, delta int) {
	if uid == "" || delta == 0 {
		return
	}
	i := a.hybridEntryIndex(pid)
	if i < 0 {
		return
	}
	entry := &a.hybridStore.entries[i]
	ti := slices.IndexFunc(entry.Tracks, func(rec hybridTrackRecord) bool { return rec.UID == uid })
	tj := ti + delta
	if ti < 0 || tj < 0 || tj >= len(entry.Tracks) {
		return
	}
	prev := cloneHybridEntries(a.hybridStore.entries)
	next := slices.Clone(entry.Tracks)
	next[ti], next[tj] = next[tj], next[ti]
	entry.Tracks = next
	entry.UpdatedAt = time.Now().Unix()
	a.commitHybridStore(prev)
}

func (a *app) reorderHybridTrack(pid, uid string, toIndex int) {
	if uid == "" {
		return
	}
	i := a.hybridEntryIndex(pid)
	if i < 0 {
		return
	}
	entry := &a.hybridStore.entries[i]
	ti := slices.IndexFunc(entry.Tracks, func(rec hybridTrackRecord) bool { return rec.UID == uid })
	if ti < 0 || len(entry.Tracks) < 2 {
		return
	}
	toIndex = min(max(toIndex, 0), len(entry.Tracks)-1)
	if ti == toIndex {
		return
	}
	prev := cloneHybridEntries(a.hybridStore.entries)
	next := make([]hybridTrackRecord, 0, len(entry.Tracks))
	moved := entry.Tracks[ti]
	without := append(slices.Clone(entry.Tracks[:ti]), entry.Tracks[ti+1:]...)
	next = append(next, without[:toIndex]...)
	next = append(next, moved)
	next = append(next, without[toIndex:]...)
	entry.Tracks = next
	entry.UpdatedAt = time.Now().Unix()
	a.commitHybridStore(prev)
}

func (a *app) hybridTrackPosition(pid, uid string) (index, total int) {
	i := a.hybridEntryIndex(pid)
	if i < 0 {
		return -1, 0
	}
	tracks := a.hybridStore.entries[i].Tracks
	return slices.IndexFunc(tracks, func(rec hybridTrackRecord) bool { return rec.UID == uid }), len(tracks)
}

func playableTracks(tracks []spotify.Track) []spotify.Track {
	out := make([]spotify.Track, 0, len(tracks))
	for _, tr := range tracks {
		if tr.Playable() {
			out = append(out, tr)
		}
	}
	return out
}

func countPlayableTracks(tracks []spotify.Track) int {
	n := 0
	for i := range tracks {
		if tracks[i].Playable() {
			n++
		}
	}
	return n
}

func hybridTrackSourceLabel(tr *spotify.Track) (label string, offlineCached bool) {
	switch {
	case strings.HasPrefix(tr.ID, "netease:"):
		return "网易云", false
	case strings.HasPrefix(tr.ID, "qq:"):
		return "QQ 音乐", false
	case tr.Cloud():
		return cmp.Or(strings.TrimSpace(tr.CloudSource), "云盘"), localmusic.CachedCloudAudio(tr.ID) != ""
	case tr.Local():
		return "本机", false
	default:
		return "Spotify", false
	}
}

func (a *app) addManyToHybrid(pid string, tracks []spotify.Track) (added, skipped int) {
	i := a.hybridEntryIndex(pid)
	if i < 0 {
		return 0, 0
	}
	prev := cloneHybridEntries(a.hybridStore.entries)
	entry := &a.hybridStore.entries[i]
	seen := make(map[string]bool, len(entry.Tracks)+len(tracks))
	keyIndex := make(map[string]int, len(entry.Tracks)+len(tracks))
	for idx, rec := range entry.Tracks {
		seen[rec.Track.ID] = true
		if k := hybridTrackDedupKey(rec.Track); k != "" {
			keyIndex[k] = idx
		}
	}
	now := time.Now().Unix()
	upgraded := 0
	for _, tr := range tracks {
		if tr.Episode || tr.ID == "" {
			continue
		}
		if seen[tr.ID] {
			skipped++
			continue
		}
		dk := hybridTrackDedupKey(tr)
		if dk != "" {
			if existingIdx, exists := keyIndex[dk]; exists {
				if tr.SourcePriority() > entry.Tracks[existingIdx].Track.SourcePriority() {
					snap := tr
					snap.UID = entry.Tracks[existingIdx].UID
					if snap.LocalError == "需登录 Spotify" || snap.LocalError == "云盘离线且未缓存" {
						snap.LocalError = ""
						snap.Unplayable = false
					}
					delete(seen, entry.Tracks[existingIdx].Track.ID)
					entry.Tracks[existingIdx].Track = snap
					seen[tr.ID] = true
					upgraded++
				} else {
					skipped++
				}
				continue
			}
		}
		seen[tr.ID] = true
		snap := tr
		uid := "h-" + randomHexID(6)
		snap.UID = uid
		if snap.LocalError == "需登录 Spotify" || snap.LocalError == "云盘离线且未缓存" {
			snap.LocalError = ""
			snap.Unplayable = false
		}
		if dk != "" {
			keyIndex[dk] = len(entry.Tracks)
		}
		if len(entry.DeletedTracks) > 0 {
			delete(entry.DeletedTracks, uid)
			if dk != "" {
				delete(entry.DeletedTracks, dk)
			}
			if snap.ID != "" {
				delete(entry.DeletedTracks, snap.ID)
			}
		}
		entry.Tracks = append(entry.Tracks, hybridTrackRecord{UID: uid, AddedAt: now, Track: snap})
		added++
	}
	if added > 0 || upgraded > 0 {
		entry.UpdatedAt = now
		if !a.commitHybridStore(prev) {
			return 0, skipped
		}
	}
	switch {
	case added == 0 && upgraded > 0 && skipped > 0:
		a.toast = fmt.Sprintf("已升级 %d 首高优先级音源（跳过 %d 首重复）", upgraded, skipped)
	case added == 0 && upgraded > 0:
		a.toast = fmt.Sprintf("已升级 %d 首高优先级音源", upgraded)
	case added == 0 && skipped > 0:
		a.toast = "歌单中的歌曲已全部在混合歌单中"
	case added == 0:
		a.toast = "没有可导入的歌曲"
	case skipped > 0:
		a.toast = fmt.Sprintf("已导入 %d 首歌曲（跳过 %d 首重复）", added, skipped)
	default:
		a.toast = fmt.Sprintf("已导入 %d 首歌曲", added)
	}
	return added, skipped
}

func shuffleSlice[T any](items []T, sameOrder func(a, b []T) bool) {
	if len(items) < 2 {
		return
	}
	orig := slices.Clone(items)
	for range 4 {
		rand.Shuffle(len(items), func(i, j int) {
			items[i], items[j] = items[j], items[i]
		})
		if sameOrder == nil || !sameOrder(orig, items) {
			return
		}
	}
	// Guarantee visible reorder when len >= 2 and random draws happened to match.
	items[0], items[1] = items[1], items[0]
}

func (a *app) shuffleHybridPlaylist(pid string) {
	i := a.hybridEntryIndex(pid)
	if i < 0 {
		return
	}
	entry := &a.hybridStore.entries[i]
	if len(entry.Tracks) < 2 {
		a.toast = "歌曲不足 2 首，无需打乱"
		return
	}
	next := slices.Clone(entry.Tracks)
	shuffleSlice(next, func(a, b []hybridTrackRecord) bool {
		for idx := range a {
			if a[idx].UID != b[idx].UID {
				return false
			}
		}
		return true
	})
	prev := cloneHybridEntries(a.hybridStore.entries)
	entry.Tracks = next
	entry.UpdatedAt = time.Now().Unix()
	if !a.commitHybridStore(prev) {
		return
	}
	if a.playlistSorts != nil && a.playlistSorts[pid] != playlistOriginal {
		a.playlistSorts[pid] = playlistOriginal
	}
	a.toast = "已打乱混合歌单顺序"
}

func (a *app) playHybridShuffled(pl *spotify.Playlist) {
	if pl == nil {
		return
	}
	playable := playableTracks(a.orderedPlaylistTracks(pl))
	if len(playable) == 0 {
		a.toast = "当前没有可播放的歌曲"
		return
	}
	shuffled := make([]spotify.Track, 0, len(playable))
	seenID := make(map[string]bool, len(playable))
	keyPos := make(map[string]int, len(playable))
	for _, tr := range playable {
		if tr.ID != "" && seenID[tr.ID] {
			continue
		}
		dk := hybridTrackDedupKey(tr)
		if dk != "" {
			if pos, exists := keyPos[dk]; exists {
				if tr.SourcePriority() > shuffled[pos].SourcePriority() {
					shuffled[pos] = tr
					if tr.ID != "" {
						seenID[tr.ID] = true
					}
				}
				continue
			}
		}
		if tr.ID != "" {
			seenID[tr.ID] = true
		}
		if dk != "" {
			keyPos[dk] = len(shuffled)
		}
		shuffled = append(shuffled, tr)
	}
	if len(shuffled) >= 2 {
		rand.Shuffle(len(shuffled), func(i, j int) {
			shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
		})
	}
	a.playFrom(spotify.HomeItem{List: pl}, shuffled, 0)
}

func (a *app) playHybridSequential(pl *spotify.Playlist) {
	if pl == nil {
		return
	}
	playable := playableTracks(a.orderedPlaylistTracks(pl))
	if len(playable) == 0 {
		a.toast = "当前没有可播放的歌曲"
		return
	}
	a.playFrom(spotify.HomeItem{List: pl}, playable, 0)
}

func (a *app) importPlaylistIntoHybrid(srcID, dstHybridID string) {
	if srcID == "" || dstHybridID == "" || srcID == dstHybridID {
		return
	}
	if spotify.IsHybridPlaylistID(srcID) {
		a.refreshHybridPlaylists()
		if src := a.playlists[srcID]; src != nil {
			a.addManyToHybrid(dstHybridID, src.Tracks)
		}
		return
	}
	if src := a.playlists[srcID]; src != nil && len(src.Tracks) > 0 {
		a.addManyToHybrid(dstHybridID, src.Tracks)
		return
	}
	if neID := spotify.ParseNetEasePlaylistURI(srcID); neID > 0 {
		a.importNetEasePlaylistIntoHybrid(srcID, neID, dstHybridID)
		return
	}
	if qqID := spotify.ParseQQPlaylistURI(srcID); qqID != "" {
		a.importQQPlaylistIntoHybrid(srcID, qqID, dstHybridID)
		return
	}
	user := ""
	if a.profile != nil {
		user = a.profile.UserID
	}
	if cached := readPlaylistSnapshot(a.playlistCacheRoot, user, srcID); cached != nil && cached.Playlist != nil && len(cached.Playlist.Tracks) > 0 {
		a.addManyToHybrid(dstHybridID, cached.Playlist.Tracks)
		return
	}
	a.toast = "正在读取歌单并导入…"
	root, gen, epoch, fetch := a.playlistCacheRoot, a.accountGen, accountEpoch(), playlistDetail
	asked := time.Now()
	go func() {
		pl, err := fetch(srcID)
		if err == nil && pl != nil && accountEpoch() == epoch {
			savePlaylistSnapshot(root, user, srcID, pl, asked)
		}
		a.post(func() {
			if a.accountGen != gen || a.quitting {
				return
			}
			if err != nil || pl == nil {
				a.toast = "读取歌单失败，请稍后再试"
				return
			}
			a.playlists[srcID] = pl
			a.addManyToHybrid(dstHybridID, pl.Tracks)
		})
	}()
}

func (a *app) importLocalScopeIntoHybrid(dstHybridID string, scope int) {
	tracks := make([]spotify.Track, 0, len(a.localTracks))
	for _, tr := range a.localTracks {
		switch scope {
		case 1:
			if !tr.Cloud() {
				tracks = append(tracks, tr)
			}
		case 2:
			if tr.Cloud() {
				tracks = append(tracks, tr)
			}
		default:
			tracks = append(tracks, tr)
		}
	}
	a.addManyToHybrid(dstHybridID, tracks)
}

func (a *app) playlistToHybridMenuItems(m *ui.Menu, pl *spotify.Playlist) {
	if pl == nil {
		return
	}
	if m.Item("新建混合歌单…").Chosen() {
		a.newHybridPlaylistFromPlaylist(pl)
	}
	var targets []*spotify.Playlist
	for i := range a.hybrids {
		if h := &a.hybrids[i]; h.ID != pl.ID {
			targets = append(targets, h)
		}
	}
	if len(targets) > 0 {
		m.Separator()
	}
	for _, h := range targets {
		if m.Item(h.Name).Chosen() {
			a.importPlaylistIntoHybrid(pl.ID, h.ID)
		}
	}
}

func (a *app) playlistToHybridMenu(m *ui.Menu, pl *spotify.Playlist) {
	if pl == nil || strings.HasPrefix(pl.ID, "spotify:show:") {
		return
	}
	m.Submenu("添加到混合歌单", func(m *ui.Menu) {
		a.playlistToHybridMenuItems(m, pl)
	})
}

func (a *app) tracksToHybridMenu(m *ui.Menu, defaultName string, tracks []spotify.Track) {
	if m.Item("新建混合歌单…").Chosen() {
		a.newHybridPlaylistFromTracks(defaultName, tracks)
	}
	if len(a.hybrids) > 0 {
		m.Separator()
	}
	for i := range a.hybrids {
		h := &a.hybrids[i]
		if m.Item(h.Name).Chosen() {
			a.addManyToHybrid(h.ID, tracks)
		}
	}
}

func (a *app) hybridImportSourcesMenu(m *ui.Menu, dstHybridID string) {
	if len(a.neteaseLists) > 0 {
		m.Submenu("网易云歌单", func(m *ui.Menu) {
			if m.Item("粘贴链接或登录其他账号…").Chosen() {
				a.openNetEaseImport(dstHybridID)
			}
			m.Separator()
			for i := range a.neteaseLists {
				pl := &a.neteaseLists[i]
				if m.Item(pl.Name).Chosen() {
					a.importPlaylistIntoHybrid(pl.ID, dstHybridID)
				}
			}
		})
	} else {
		if m.Item("从网易云歌单导入…").Chosen() {
			a.openNetEaseImport(dstHybridID)
		}
	}
	if len(a.qqLists) > 0 {
		m.Submenu("QQ 音乐歌单", func(m *ui.Menu) {
			if m.Item("粘贴链接或登录其他账号…").Chosen() {
				a.openQQImport(dstHybridID)
			}
			m.Separator()
			for i := range a.qqLists {
				pl := &a.qqLists[i]
				if m.Item(pl.Name).Chosen() {
					a.importPlaylistIntoHybrid(pl.ID, dstHybridID)
				}
			}
		})
	} else {
		if m.Item("从 QQ 音乐歌单导入…").Chosen() {
			a.openQQImport(dstHybridID)
		}
	}
	addedAny := true
	hasLocal, hasCloud := false, false
	for _, tr := range a.localTracks {
		if tr.Cloud() {
			hasCloud = true
		} else {
			hasLocal = true
		}
	}
	if hasLocal || hasCloud {
		m.Separator()
		if hasLocal && hasCloud {
			m.Submenu("本地与云盘音乐", func(m *ui.Menu) {
				if m.Item("全部本地与云盘音乐").Chosen() {
					a.importLocalScopeIntoHybrid(dstHybridID, 0)
				}
				if m.Item("仅本机音乐").Chosen() {
					a.importLocalScopeIntoHybrid(dstHybridID, 1)
				}
				if m.Item("仅云盘音乐").Chosen() {
					a.importLocalScopeIntoHybrid(dstHybridID, 2)
				}
			})
		} else if hasLocal {
			if m.Item("全部本机音乐").Chosen() {
				a.importLocalScopeIntoHybrid(dstHybridID, 1)
			}
		} else {
			if m.Item("全部云盘音乐").Chosen() {
				a.importLocalScopeIntoHybrid(dstHybridID, 2)
			}
		}
	}
	if len(a.mine) > 0 {
		if addedAny {
			m.Separator()
		}
		addedAny = true
		m.Submenu("我的歌单", func(m *ui.Menu) {
			for i := range a.mine {
				pl := &a.mine[i]
				if m.Item(pl.Name).Chosen() {
					a.importPlaylistIntoHybrid(pl.ID, dstHybridID)
				}
			}
		})
	}
	var savedLists []*spotify.Playlist
	for i := range a.saved {
		if !strings.HasPrefix(a.saved[i].ID, "spotify:show:") {
			savedLists = append(savedLists, &a.saved[i])
		}
	}
	if len(savedLists) > 0 {
		if addedAny {
			m.Separator()
		}
		addedAny = true
		m.Submenu("我的收藏", func(m *ui.Menu) {
			for _, pl := range savedLists {
				if m.Item(pl.Name).Chosen() {
					a.importPlaylistIntoHybrid(pl.ID, dstHybridID)
				}
			}
		})
	}
	var otherHybrids []*spotify.Playlist
	for i := range a.hybrids {
		if a.hybrids[i].ID != dstHybridID {
			otherHybrids = append(otherHybrids, &a.hybrids[i])
		}
	}
	if len(otherHybrids) > 0 {
		if addedAny {
			m.Separator()
		}
		addedAny = true
		m.Submenu("其他混合歌单", func(m *ui.Menu) {
			for _, pl := range otherHybrids {
				if m.Item(pl.Name).Chosen() {
					a.importPlaylistIntoHybrid(pl.ID, dstHybridID)
				}
			}
		})
	}
	if !addedAny {
		m.Item("暂无可导入的歌单或本地音乐").Disabled(true)
	}
}
