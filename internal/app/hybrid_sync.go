package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"vinyl/internal/spotify"
)

const (
	hybridGistFilename    = "sonora-hybrid-playlists.json"
	hybridGistDescription = "Sonora Hybrid Playlists Sync"
)

var (
	gistAPIBase      = "https://api.github.com"
	gistSyncDebounce = 3 * time.Second
	gistHTTPClientFn = defaultGistHTTPClient
	hybridSyncPost   = func(a *app, fn func()) { a.post(fn) }
)

type hybridGistSyncState struct {
	tokenInput string
	syncing    bool
	dirty      bool
	status     string
	err        string
	timer      *time.Timer
	gen        uint64
}

func defaultGistHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			Proxy: spotify.Proxy,
		},
	}
}

func mapsCloneInt64(src map[string]int64) map[string]int64 {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]int64, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func normalizeHybridFile(f hybridPlaylistFile) hybridPlaylistFile {
	out := hybridPlaylistFile{
		Version: 1,
	}
	if len(f.DeletedPlaylists) > 0 {
		del := make(map[string]int64, len(f.DeletedPlaylists))
		for id, ts := range f.DeletedPlaylists {
			if spotify.IsHybridPlaylistID(id) && ts > 0 {
				del[id] = ts
			}
		}
		if len(del) > 0 {
			out.DeletedPlaylists = del
		}
	}
	for _, entry := range f.Playlists {
		if !spotify.IsHybridPlaylistID(entry.ID) || strings.TrimSpace(entry.Name) == "" {
			continue
		}
		cp := entry
		cp.Tracks = slices.Clone(entry.Tracks)
		for i := range cp.Tracks {
			if cp.Tracks[i].UID == "" {
				cp.Tracks[i].UID = "h-" + randomHexID(6)
			}
			cp.Tracks[i].Track.UID = cp.Tracks[i].UID
		}
		cp.DeletedTracks = mapsCloneInt64(entry.DeletedTracks)
		out.Playlists = append(out.Playlists, cp)
	}
	return out
}

func trackDeletedAt(del map[string]int64, rec hybridTrackRecord) int64 {
	if len(del) == 0 {
		return 0
	}
	best := del[rec.UID]
	if rec.Track.ID != "" && del[rec.Track.ID] > best {
		best = del[rec.Track.ID]
	}
	if dk := hybridTrackDedupKey(rec.Track); dk != "" && del[dk] > best {
		best = del[dk]
	}
	return best
}

func mergeHybridPlaylistEntry(loc, rem hybridPlaylistEntry) hybridPlaylistEntry {
	merged := hybridPlaylistEntry{
		ID: loc.ID,
	}
	if rem.UpdatedAt > loc.UpdatedAt {
		merged.Name = rem.Name
		merged.Description = rem.Description
		merged.UpdatedAt = rem.UpdatedAt
	} else {
		merged.Name = loc.Name
		merged.Description = loc.Description
		merged.UpdatedAt = loc.UpdatedAt
	}
	switch {
	case loc.CreatedAt > 0 && rem.CreatedAt > 0:
		merged.CreatedAt = min(loc.CreatedAt, rem.CreatedAt)
	case loc.CreatedAt > 0:
		merged.CreatedAt = loc.CreatedAt
	default:
		merged.CreatedAt = rem.CreatedAt
	}

	delTracks := map[string]int64{}
	for k, v := range loc.DeletedTracks {
		if v > delTracks[k] {
			delTracks[k] = v
		}
	}
	for k, v := range rem.DeletedTracks {
		if v > delTracks[k] {
			delTracks[k] = v
		}
	}
	if len(delTracks) > 0 {
		merged.DeletedTracks = delTracks
	}

	primary, secondary := loc.Tracks, rem.Tracks
	if rem.UpdatedAt > loc.UpdatedAt {
		primary, secondary = rem.Tracks, loc.Tracks
	}

	seenUID := map[string]int{}
	seenID := map[string]int{}
	seenDK := map[string]int{}
	out := make([]hybridTrackRecord, 0, len(primary)+len(secondary))

	addOrUpgrade := func(rec hybridTrackRecord) {
		if delAt := trackDeletedAt(delTracks, rec); delAt > 0 && delAt >= rec.AddedAt {
			return
		}
		dk := hybridTrackDedupKey(rec.Track)
		existingIdx := -1
		if rec.UID != "" {
			if idx, ok := seenUID[rec.UID]; ok {
				existingIdx = idx
			}
		}
		if existingIdx < 0 && rec.Track.ID != "" {
			if idx, ok := seenID[rec.Track.ID]; ok {
				existingIdx = idx
			}
		}
		if existingIdx < 0 && dk != "" {
			if idx, ok := seenDK[dk]; ok {
				existingIdx = idx
			}
		}
		if existingIdx >= 0 {
			cur := out[existingIdx]
			if rec.Track.SourcePriority() > cur.Track.SourcePriority() {
				upgraded := rec.Track
				upgraded.UID = cur.UID
				if cur.Track.ID != "" {
					delete(seenID, cur.Track.ID)
				}
				out[existingIdx].Track = upgraded
				if upgraded.ID != "" {
					seenID[upgraded.ID] = existingIdx
				}
			}
			return
		}
		idx := len(out)
		cp := rec
		if cp.UID == "" {
			cp.UID = "h-" + randomHexID(6)
		}
		cp.Track.UID = cp.UID
		out = append(out, cp)
		seenUID[cp.UID] = idx
		if cp.Track.ID != "" {
			seenID[cp.Track.ID] = idx
		}
		if dk != "" {
			seenDK[dk] = idx
		}
	}

	for _, rec := range primary {
		addOrUpgrade(rec)
	}
	for _, rec := range secondary {
		addOrUpgrade(rec)
	}
	merged.Tracks = out
	return merged
}

func hybridFilesEqual(a, b hybridPlaylistFile) bool {
	ba, err1 := json.Marshal(normalizeHybridFile(a))
	bb, err2 := json.Marshal(normalizeHybridFile(b))
	if err1 != nil || err2 != nil {
		return false
	}
	return bytes.Equal(ba, bb)
}

func mergeHybridPlaylistFiles(local, remote hybridPlaylistFile) (merged hybridPlaylistFile, localChanged, remoteChanged bool) {
	loc := normalizeHybridFile(local)
	rem := normalizeHybridFile(remote)

	delPl := map[string]int64{}
	for id, ts := range loc.DeletedPlaylists {
		if ts > delPl[id] {
			delPl[id] = ts
		}
	}
	for id, ts := range rem.DeletedPlaylists {
		if ts > delPl[id] {
			delPl[id] = ts
		}
	}

	locByID := make(map[string]hybridPlaylistEntry, len(loc.Playlists))
	for _, e := range loc.Playlists {
		locByID[e.ID] = e
	}
	remByID := make(map[string]hybridPlaylistEntry, len(rem.Playlists))
	for _, e := range rem.Playlists {
		remByID[e.ID] = e
	}

	order := make([]string, 0, len(loc.Playlists)+len(rem.Playlists))
	seen := make(map[string]bool, len(loc.Playlists)+len(rem.Playlists))
	for _, e := range loc.Playlists {
		if !seen[e.ID] {
			seen[e.ID] = true
			order = append(order, e.ID)
		}
	}
	var remOnly []hybridPlaylistEntry
	for _, e := range rem.Playlists {
		if !seen[e.ID] {
			seen[e.ID] = true
			remOnly = append(remOnly, e)
		}
	}
	slices.SortStableFunc(remOnly, func(a, b hybridPlaylistEntry) int {
		return cmp.Compare(b.UpdatedAt, a.UpdatedAt)
	})
	for _, e := range remOnly {
		order = append(order, e.ID)
	}

	merged = hybridPlaylistFile{Version: 1}
	for _, id := range order {
		le, hasL := locByID[id]
		re, hasR := remByID[id]
		delAt := delPl[id]
		maxUpd := int64(0)
		if hasL && le.UpdatedAt > maxUpd {
			maxUpd = le.UpdatedAt
		}
		if hasR && re.UpdatedAt > maxUpd {
			maxUpd = re.UpdatedAt
		}
		if delAt > 0 && delAt >= maxUpd {
			continue
		}
		if delAt > 0 && maxUpd > delAt {
			delete(delPl, id)
		}
		switch {
		case hasL && hasR:
			merged.Playlists = append(merged.Playlists, mergeHybridPlaylistEntry(le, re))
		case hasL:
			merged.Playlists = append(merged.Playlists, le)
		case hasR:
			merged.Playlists = append(merged.Playlists, re)
		}
	}
	if len(delPl) > 0 {
		merged.DeletedPlaylists = delPl
	}
	localChanged = !hybridFilesEqual(merged, loc)
	remoteChanged = !hybridFilesEqual(merged, rem)
	return merged, localChanged, remoteChanged
}

type githubGistFile struct {
	Filename  string `json:"filename,omitempty"`
	Content   string `json:"content,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	RawURL    string `json:"raw_url,omitempty"`
}

type githubGistPayload struct {
	ID          string                    `json:"id,omitempty"`
	Description string                    `json:"description,omitempty"`
	Public      bool                      `json:"public"`
	Files       map[string]githubGistFile `json:"files"`
}

func gistAPIError(status int, body []byte) error {
	switch status {
	case http.StatusUnauthorized:
		return errors.New("GitHub Token 无效或已过期")
	case http.StatusForbidden:
		return errors.New("GitHub Token 缺少 gist 权限或触发限流")
	case http.StatusNotFound:
		return errors.New("未找到对应的同步 Gist")
	default:
		msg := strings.TrimSpace(string(body))
		if len(msg) > 120 {
			msg = msg[:120]
		}
		if msg != "" {
			return fmt.Errorf("GitHub Gist 请求失败 (%d): %s", status, msg)
		}
		return fmt.Errorf("GitHub Gist 请求失败 (%d)", status)
	}
}

func doGistRequest(ctx context.Context, client *http.Client, method, url, token string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "Sonora-Hybrid-Sync")
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	return client.Do(req)
}

func fetchHybridGist(ctx context.Context, client *http.Client, token, gistID string) (content string, found bool, err error) {
	resp, err := doGistRequest(ctx, client, http.MethodGet, strings.TrimRight(gistAPIBase, "/")+"/gists/"+gistID, token, nil)
	if err != nil {
		return "", false, fmt.Errorf("连接 GitHub 失败：%v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode == http.StatusNotFound {
		return "", false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", false, gistAPIError(resp.StatusCode, raw)
	}
	var g githubGistPayload
	if err := json.Unmarshal(raw, &g); err != nil {
		return "", false, fmt.Errorf("解析 Gist 响应失败：%v", err)
	}
	f, ok := g.Files[hybridGistFilename]
	if !ok {
		return "", true, nil
	}
	if f.Truncated && f.RawURL != "" {
		rawResp, err := doGistRequest(ctx, client, http.MethodGet, f.RawURL, token, nil)
		if err != nil {
			return "", true, fmt.Errorf("下载完整 Gist 内容失败：%v", err)
		}
		defer rawResp.Body.Close()
		full, _ := io.ReadAll(io.LimitReader(rawResp.Body, 32<<20))
		if rawResp.StatusCode < 200 || rawResp.StatusCode >= 300 {
			return "", true, gistAPIError(rawResp.StatusCode, full)
		}
		return string(full), true, nil
	}
	return f.Content, true, nil
}

func findHybridGist(ctx context.Context, client *http.Client, token string) (gistID, content string, found bool, err error) {
	base := strings.TrimRight(gistAPIBase, "/")
	for page := 1; page <= 3; page++ {
		url := fmt.Sprintf("%s/gists?per_page=100&page=%d", base, page)
		resp, err := doGistRequest(ctx, client, http.MethodGet, url, token, nil)
		if err != nil {
			return "", "", false, fmt.Errorf("连接 GitHub 失败：%v", err)
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", "", false, gistAPIError(resp.StatusCode, raw)
		}
		var list []githubGistPayload
		if err := json.Unmarshal(raw, &list); err != nil {
			return "", "", false, fmt.Errorf("解析 Gist 列表失败：%v", err)
		}
		for _, g := range list {
			if _, ok := g.Files[hybridGistFilename]; ok && g.ID != "" {
				c, ok2, err := fetchHybridGist(ctx, client, token, g.ID)
				if err != nil {
					return "", "", false, err
				}
				if ok2 {
					return g.ID, c, true, nil
				}
			}
		}
		if len(list) < 100 {
			break
		}
	}
	return "", "", false, nil
}

func createHybridGist(ctx context.Context, client *http.Client, token, content string) (string, error) {
	payload := githubGistPayload{
		Description: hybridGistDescription,
		Public:      false,
		Files: map[string]githubGistFile{
			hybridGistFilename: {Content: content},
		},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	resp, err := doGistRequest(ctx, client, http.MethodPost, strings.TrimRight(gistAPIBase, "/")+"/gists", token, bytes.NewReader(b))
	if err != nil {
		return "", fmt.Errorf("创建 GitHub Gist 失败：%v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", gistAPIError(resp.StatusCode, raw)
	}
	var created githubGistPayload
	if err := json.Unmarshal(raw, &created); err != nil || created.ID == "" {
		return "", errors.New("创建 Gist 成功但未返回 ID")
	}
	return created.ID, nil
}

func updateHybridGist(ctx context.Context, client *http.Client, token, gistID, content string) error {
	payload := struct {
		Description string                    `json:"description,omitempty"`
		Files       map[string]githubGistFile `json:"files"`
	}{
		Description: hybridGistDescription,
		Files: map[string]githubGistFile{
			hybridGistFilename: {Content: content},
		},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	resp, err := doGistRequest(ctx, client, http.MethodPatch, strings.TrimRight(gistAPIBase, "/")+"/gists/"+gistID, token, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("更新 GitHub Gist 失败：%v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return gistAPIError(resp.StatusCode, raw)
	}
	return nil
}

type hybridGistSyncOutcome struct {
	gistID      string
	remoteFile  hybridPlaylistFile
	hasRemote   bool
	merged      hybridPlaylistFile
	pushed      bool
	err         error
}

func runHybridGistSync(ctx context.Context, client *http.Client, token, gistID string, local hybridPlaylistFile) hybridGistSyncOutcome {
	var out hybridGistSyncOutcome
	var content string
	var found bool
	var err error

	if gistID != "" {
		content, found, err = fetchHybridGist(ctx, client, token, gistID)
		if err != nil {
			out.err = err
			return out
		}
		if found {
			out.gistID = gistID
		}
	}
	if !found {
		id, c, ok, err := findHybridGist(ctx, client, token)
		if err != nil {
			out.err = err
			return out
		}
		if ok {
			out.gistID = id
			content = c
			found = true
		}
	}

	if found && strings.TrimSpace(content) != "" {
		var parsed hybridPlaylistFile
		if err := json.Unmarshal([]byte(content), &parsed); err == nil && parsed.Version == 1 {
			out.remoteFile = normalizeHybridFile(parsed)
			out.hasRemote = true
		}
	}

	var merged hybridPlaylistFile
	var remoteChanged bool
	if out.hasRemote {
		merged, _, remoteChanged = mergeHybridPlaylistFiles(local, out.remoteFile)
	} else {
		merged = normalizeHybridFile(local)
		remoteChanged = true
	}
	out.merged = merged

	encoded, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		out.err = err
		return out
	}

	if out.gistID == "" {
		newID, err := createHybridGist(ctx, client, token, string(encoded))
		if err != nil {
			out.err = err
			return out
		}
		out.gistID = newID
		out.pushed = true
	} else if remoteChanged {
		if err := updateHybridGist(ctx, client, token, out.gistID, string(encoded)); err != nil {
			out.err = err
			return out
		}
		out.pushed = true
	}
	return out
}

func (a *app) initHybridGistSync() {
	tok := strings.TrimSpace(a.settings.gistSyncToken())
	a.gistSync.tokenInput = tok
	if tok != "" {
		a.syncHybridPlaylists(false)
	}
}

func (a *app) saveHybridGistToken() {
	tok := strings.TrimSpace(a.gistSync.tokenInput)
	prev := strings.TrimSpace(a.settings.gistSyncToken())
	if tok == "" {
		a.clearHybridGistSync()
		return
	}
	if tok != prev {
		a.settings.setGistSyncToken(tok)
		a.settings.GistSyncID = ""
		a.settings.GistSyncLastAt = 0
		a.gistSync.gen++
		a.settings.save()
	}
	a.gistSync.err = ""
	a.syncHybridPlaylists(true)
}

func (a *app) clearHybridGistSync() {
	if a.gistSync.timer != nil {
		a.gistSync.timer.Stop()
		a.gistSync.timer = nil
	}
	a.gistSync.gen++
	a.gistSync.tokenInput = ""
	a.gistSync.syncing = false
	a.gistSync.dirty = false
	a.gistSync.status = ""
	a.gistSync.err = ""
	a.settings.setGistSyncToken("")
	a.settings.GistSyncID = ""
	a.settings.GistSyncLastAt = 0
	a.settings.save()
	a.toast = "已关闭混合歌单云同步"
	a.redraw()
}

func (a *app) scheduleHybridGistSync() {
	if strings.TrimSpace(a.settings.gistSyncToken()) == "" || a.quitting {
		return
	}
	if a.gistSync.syncing {
		a.gistSync.dirty = true
		return
	}
	if a.gistSync.timer != nil {
		a.gistSync.timer.Stop()
	}
	delay := gistSyncDebounce
	if delay <= 0 {
		a.syncHybridPlaylists(false)
		return
	}
	a.gistSync.timer = time.AfterFunc(delay, func() {
		hybridSyncPost(a, func() {
			a.gistSync.timer = nil
			a.syncHybridPlaylists(false)
		})
	})
}

func (a *app) syncHybridPlaylists(manual bool) {
	token := strings.TrimSpace(a.settings.gistSyncToken())
	if token == "" || a.quitting {
		return
	}
	if a.gistSync.syncing {
		if manual {
			a.gistSync.dirty = true
		}
		return
	}
	if a.gistSync.timer != nil {
		a.gistSync.timer.Stop()
		a.gistSync.timer = nil
	}
	a.gistSync.syncing = true
	a.gistSync.dirty = false
	a.gistSync.err = ""
	a.gistSync.status = "正在同步混合歌单…"
	gen := a.gistSync.gen
	gistID := strings.TrimSpace(a.settings.GistSyncID)
	localSnap := a.hybridStore.snapshot()
	client := gistHTTPClientFn()
	a.redraw()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res := runHybridGistSync(ctx, client, token, gistID, localSnap)
		hybridSyncPost(a, func() {
			if a.quitting || a.gistSync.gen != gen {
				return
			}
			a.gistSync.syncing = false
			if res.err != nil {
				log.Printf("hybrid gist sync: %v", res.err)
				a.gistSync.err = res.err.Error()
				a.gistSync.status = ""
				if manual {
					a.toast = "混合歌单同步失败：" + res.err.Error()
				}
				a.redraw()
				return
			}

			// Re-merge with the live local store in case the user edited a playlist while syncing.
			curLocal := a.hybridStore.snapshot()
			finalMerged, localChanged, needFollowUpPush := mergeHybridPlaylistFiles(curLocal, res.merged)
			if localChanged {
				prevEntries := cloneHybridEntries(a.hybridStore.entries)
				prevDel := mapsCloneInt64(a.hybridStore.deletedPlaylists)
				a.hybridStore.entries = finalMerged.Playlists
				a.hybridStore.deletedPlaylists = finalMerged.DeletedPlaylists
				if err := a.hybridStore.save(); err != nil {
					log.Printf("hybrid gist sync save: %v", err)
					a.hybridStore.entries = prevEntries
					a.hybridStore.deletedPlaylists = prevDel
					a.gistSync.err = "保存同步后的混合歌单失败"
					a.redraw()
					return
				}
				a.refreshHybridPlaylists()
			}

			now := time.Now().Unix()
			settingsChanged := false
			if res.gistID != "" && a.settings.GistSyncID != res.gistID {
				a.settings.GistSyncID = res.gistID
				settingsChanged = true
			}
			a.settings.GistSyncLastAt = now
			settingsChanged = true
			if settingsChanged {
				a.settings.save()
			}

			a.gistSync.err = ""
			a.gistSync.status = fmt.Sprintf("上次同步：%s", time.Unix(now, 0).Format("15:04:05"))
			if manual {
				a.toast = fmt.Sprintf("混合歌单已同步（共 %d 个）", len(a.hybridStore.entries))
			}
			a.redraw()

			if a.gistSync.dirty || needFollowUpPush {
				a.gistSync.dirty = false
				a.scheduleHybridGistSync()
			}
		})
	}()
}

func (a *app) hybridGistSyncSummary() string {
	if a.gistSync.err != "" {
		return "同步失败：" + a.gistSync.err
	}
	if a.gistSync.syncing {
		return "正在通过 GitHub Gist 同步混合歌单…"
	}
	if a.settings.GistSyncLastAt > 0 {
		t := time.Unix(a.settings.GistSyncLastAt, 0).Format("2006-01-02 15:04")
		if id := a.settings.GistSyncID; id != "" {
			shortID := id
			if len(shortID) > 8 {
				shortID = shortID[:8]
			}
			return fmt.Sprintf("已连接 Gist (%s…) · 上次同步 %s · 共 %d 个混合歌单", shortID, t, len(a.hybridStore.entries))
		}
		return fmt.Sprintf("上次同步 %s · 共 %d 个混合歌单", t, len(a.hybridStore.entries))
	}
	return "使用私密 GitHub Gist 跨设备自动同步混合歌单（启动时自动合并，改动后自动上传）"
}
