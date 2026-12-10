package spotify

import (
	"bytes"
	"cmp"
	"compress/zlib"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"vinyl/internal/lyrics"
)

var (
	qqMusicCBase = "https://c.y.qq.com"
	qqMusicUBase = "https://u.y.qq.com"
)

// QQAccount is a signed-in QQ Music listener profile used to read their
// playlists and optionally resolve higher-quality streams.
type QQAccount struct {
	UIN       string `json:"uin"`
	Nickname  string `json:"nickname"`
	AvatarURL string `json:"avatarUrl"`
}

// QQPlaylistSummary describes one playlist belonging to or collected by a QQ Music account.
type QQPlaylistSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	CoverURL   string `json:"coverUrl"`
	TrackCount int    `json:"trackCount"`
	Subscribed bool   `json:"subscribed"`
	DirID      int64  `json:"dirId,omitempty"`
}

// QQPlaylistTrack holds the track metadata read from a QQ Music playlist.
type QQPlaylistTrack struct {
	ID       int64    `json:"id"`
	MID      string   `json:"mid"`
	Name     string   `json:"name"`
	Artists  []string `json:"artists"`
	Album    string   `json:"album"`
	AlbumMID string   `json:"albumMid,omitempty"`
	PicURL   string   `json:"picUrl"`
	Duration int64    `json:"duration"` // milliseconds
}

// QQPlaylistDetail is a fetched QQ Music playlist with its full track list.
type QQPlaylistDetail struct {
	ID         string
	Name       string
	CoverURL   string
	TrackCount int
	Tracks     []QQPlaylistTrack
}

// ToTrack converts a QQ Music playlist track into a directly playable Sonora
// track backed by QQ Music's playback API (with runtime fallback if unavailable).
func (t QQPlaylistTrack) ToTrack() Track {
	artists := make([]Artist, 0, len(t.Artists))
	for _, name := range t.Artists {
		if name = strings.TrimSpace(name); name != "" {
			artists = append(artists, Artist{Name: name})
		}
	}
	id := "qq:" + strings.TrimSpace(t.MID)
	if t.ID > 0 {
		id += ":" + strconv.FormatInt(t.ID, 10)
	}
	return Track{
		ID:       id,
		Name:     t.Name,
		Artists:  artists,
		Album:    Album{Name: t.Album, PicURL: t.PicURL},
		Duration: t.Duration,
	}
}

func (t QQPlaylistTrack) ToExternalQuery() ExternalTrackQuery {
	return ExternalTrackQuery{
		Name:     t.Name,
		Artists:  t.Artists,
		Album:    t.Album,
		Duration: t.Duration,
	}
}

// MatchCandidateForQQ picks the best matching track from candidates
// (either local/cloud library tracks or Spotify search results) for a QQ Music track.
func MatchCandidateForQQ(want QQPlaylistTrack, candidates []Track, requirePlayable bool) (Track, bool) {
	return MatchExternalCandidate(want.ToExternalQuery(), candidates, requirePlayable)
}

// QQSearchQueries builds prioritized Spotify search queries for a QQ Music track.
func QQSearchQueries(t QQPlaylistTrack) []string {
	return ExternalSearchQueries(t.ToExternalQuery())
}

var (
	reQQDigits       = regexp.MustCompile(`^\d{4,}$`)
	reQQPlaylistPath = regexp.MustCompile(`(?i)playlist/(\d+)`)
	reQQDisstidQuery = regexp.MustCompile(`(?i)(?:^|[?&#])(?:disstid|id)=(\d{4,})`)
	reQQShortURL     = regexp.MustCompile(`https?://(?:c6\.y\.qq\.com|i\.y\.qq\.com|y\.qq\.com)[^\s"']+`)
	reQQMetaID       = regexp.MustCompile(`(?i)(?:playlist/|(?:^|[?&#"'\s])(?:disstid|id)=)(\d{4,})`)
)

// ParseQQPlaylistID extracts a QQ Music playlist ID from a bare numeric ID,
// a y.qq.com URL, or a share snippet copied from the QQ Music app.
func ParseQQPlaylistID(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("请输入 QQ 音乐歌单链接或歌单 ID")
	}
	if reQQDigits.MatchString(s) {
		return s, nil
	}
	for _, re := range []*regexp.Regexp{reQQPlaylistPath, reQQDisstidQuery} {
		if m := re.FindStringSubmatch(s); len(m) == 2 {
			return m[1], nil
		}
	}
	return "", errors.New("无法识别 QQ 音乐歌单链接或 ID")
}

// ResolveQQPlaylistID parses raw directly or follows a y.qq.com / c6.y.qq.com
// short share link to recover the underlying playlist ID.
func ResolveQQPlaylistID(ctx context.Context, raw string) (string, error) {
	if id, err := ParseQQPlaylistID(raw); err == nil {
		return id, nil
	}
	short := reQQShortURL.FindString(raw)
	if short == "" {
		return "", errors.New("无法识别 QQ 音乐歌单链接或 ID")
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, short, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", "https://y.qq.com/")
	res, err := Client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.Request != nil && res.Request.URL != nil {
		if id, err := ParseQQPlaylistID(res.Request.URL.String()); err == nil {
			return id, nil
		}
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, 512<<10))
	if m := reQQMetaID.FindStringSubmatch(string(body)); len(m) == 2 {
		return m[1], nil
	}
	return "", errors.New("未能从短链接中解析出 QQ 音乐歌单 ID")
}

func qqHTTPS(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "http://") {
		return "https://" + strings.TrimPrefix(raw, "http://")
	}
	return raw
}

func qqCookieMap(cookie string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(cookie, ";") {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			out[k] = v
		}
	}
	return out
}

func normalizeQQUIN(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "o") || strings.HasPrefix(s, "O") {
		rest := s[1:]
		if rest != "" && isAllDigits(rest) {
			s = rest
		}
	}
	if !isAllDigits(s) {
		return ""
	}
	s = strings.TrimLeft(s, "0")
	return s
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ParseQQCookieUIN extracts the normalized QQ/WeChat numeric UIN from cookie.
func ParseQQCookieUIN(cookie string) string {
	kv := qqCookieMap(cookie)
	for _, key := range []string{"uin", "p_uin", "wxuin"} {
		if u := normalizeQQUIN(kv[key]); u != "" {
			return u
		}
	}
	return ""
}

func qqCookieAuthKey(cookie string) string {
	kv := qqCookieMap(cookie)
	for _, key := range []string{"qqmusic_key", "qm_keyst", "p_skey", "skey"} {
		if v := strings.TrimSpace(kv[key]); v != "" {
			return v
		}
	}
	return ""
}

// HasQQAuthCookie reports whether cookie carries both a UIN and an auth ticket.
func HasQQAuthCookie(cookie string) bool {
	return ParseQQCookieUIN(cookie) != "" && qqCookieAuthKey(cookie) != ""
}

func qqGTK(cookie string) int64 {
	key := qqCookieAuthKey(cookie)
	if key == "" {
		return 5381
	}
	hash := int64(5381)
	for i := 0; i < len(key); i++ {
		hash += (hash << 5) + int64(key[i])
	}
	return hash & 0x7fffffff
}

func decodeQQResponse(b []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 {
		return nil, errors.New("empty response")
	}
	if trimmed[0] == '{' || trimmed[0] == '[' {
		return trimmed, nil
	}
	// Some QQ Music fcgi endpoints (such as fcg_get_profile_order_asset.fcg)
	// return 5 zero bytes followed by a raw zlib stream.
	limit := min(len(b), 16)
	for i := 0; i+1 < limit; i++ {
		if b[i] == 0x78 && (b[i+1] == 0x01 || b[i+1] == 0x5e || b[i+1] == 0x9c || b[i+1] == 0xda) {
			if zr, err := zlib.NewReader(bytes.NewReader(b[i:])); err == nil {
				out, rerr := io.ReadAll(io.LimitReader(zr, 8<<20))
				zr.Close()
				if rerr == nil && len(bytes.TrimSpace(out)) > 0 {
					return decodeQQResponse(out)
				}
			}
		}
	}
	// Unwrap JSONP callback({...}).
	if open := bytes.IndexByte(trimmed, '('); open > 0 {
		if close := bytes.LastIndexByte(trimmed, ')'); close > open {
			inner := bytes.TrimSpace(trimmed[open+1 : close])
			if len(inner) > 0 && (inner[0] == '{' || inner[0] == '[') {
				return inner, nil
			}
		}
	}
	return trimmed, nil
}

func qqDo(ctx context.Context, method, fullURL, cookie string, body []byte, out any) error {
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(reqCtx, method, fullURL, r)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", "https://y.qq.com/")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	res, err := Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return &Throttled{Wait: RetryAfter(res.Header)}
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("qqmusic: HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return err
	}
	decoded, err := decodeQQResponse(raw)
	if err != nil {
		return err
	}
	var status struct {
		Code    int    `json:"code"`
		Subcode int    `json:"subcode"`
		Msg     string `json:"msg"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(decoded, &status); err != nil {
		return err
	}
	if status.Code != 0 {
		msg := cmp.Or(strings.TrimSpace(status.Msg), strings.TrimSpace(status.Message))
		if msg != "" {
			return fmt.Errorf("qqmusic: code %d (%s)", status.Code, msg)
		}
		return fmt.Errorf("qqmusic: code %d", status.Code)
	}
	return json.Unmarshal(decoded, out)
}

// QQAccountInfo returns the signed-in QQ Music user for cookie, or an error
// if the cookie is not authenticated.
func QQAccountInfo(ctx context.Context, cookie string) (*QQAccount, error) {
	uin := ParseQQCookieUIN(cookie)
	if uin == "" || qqCookieAuthKey(cookie) == "" {
		return nil, errors.New("未登录 QQ 音乐")
	}
	gtk := strconv.FormatInt(qqGTK(cookie), 10)

	// Verify cookie authenticity via collected-playlist asset endpoint, which
	// rejects unauthenticated requests with code 4000 ("privacy").
	var authCheck struct {
		Code int `json:"code"`
	}
	qCheck := url.Values{
		"format":     {"json"},
		"inCharset":  {"utf8"},
		"outCharset": {"utf-8"},
		"cid":        {"205360956"},
		"userid":     {uin},
		"reqtype":    {"3"},
		"sin":        {"0"},
		"ein":        {"1"},
		"g_tk":       {gtk},
	}
	if err := qqDo(ctx, http.MethodGet, qqMusicCBase+"/fav/fcgi-bin/fcg_get_profile_order_asset.fcg?"+qCheck.Encode(), cookie, nil, &authCheck); err != nil {
		return nil, errors.New("QQ 音乐登录状态无效或尚未完成登录")
	}

	var dissRes struct {
		Data struct {
			Hostname string `json:"hostname"`
		} `json:"data"`
	}
	qDiss := url.Values{
		"hostuin":    {uin},
		"sin":        {"0"},
		"size":       {"1"},
		"format":     {"json"},
		"inCharset":  {"utf8"},
		"outCharset": {"utf-8"},
		"g_tk":       {gtk},
	}
	_ = qqDo(ctx, http.MethodGet, qqMusicCBase+"/rsc/fcgi-bin/fcg_user_created_diss?"+qDiss.Encode(), cookie, nil, &dissRes)

	nick := strings.TrimSpace(dissRes.Data.Hostname)
	if nick == "" {
		nick = "QQ音乐用户"
	}
	avatar := ""
	if len(uin) <= 12 {
		avatar = "https://q1.qlogo.cn/g?b=qq&nk=" + uin + "&s=100"
	}
	return &QQAccount{
		UIN:       uin,
		Nickname:  nick,
		AvatarURL: avatar,
	}, nil
}

// QQUserPlaylists lists created (including "我喜欢") and collected playlists for uin.
func QQUserPlaylists(ctx context.Context, cookie, uin string) ([]QQPlaylistSummary, error) {
	uin = normalizeQQUIN(uin)
	if uin == "" {
		uin = ParseQQCookieUIN(cookie)
	}
	if uin == "" {
		return nil, errors.New("无效的 QQ 音乐账号")
	}
	gtk := strconv.FormatInt(qqGTK(cookie), 10)
	var out []QQPlaylistSummary
	seen := map[string]bool{}

	const pageSize = 100
	for sin := 0; sin < 500; sin += pageSize {
		var res struct {
			Data struct {
				Total    int `json:"totoal"` // QQ API typo
				DissList []struct {
					DissName  string `json:"diss_name"`
					DissCover string `json:"diss_cover"`
					SongCnt   int    `json:"song_cnt"`
					DirID     int64  `json:"dirid"`
					TID       int64  `json:"tid"`
					DirShow   int    `json:"dir_show"`
				} `json:"disslist"`
			} `json:"data"`
		}
		q := url.Values{
			"hostuin":    {uin},
			"sin":        {strconv.Itoa(sin)},
			"size":       {strconv.Itoa(pageSize)},
			"format":     {"json"},
			"inCharset":  {"utf8"},
			"outCharset": {"utf-8"},
			"g_tk":       {gtk},
		}
		if err := qqDo(ctx, http.MethodGet, qqMusicCBase+"/rsc/fcgi-bin/fcg_user_created_diss?"+q.Encode(), cookie, nil, &res); err != nil {
			if len(out) > 0 {
				break
			}
			return nil, err
		}
		for _, d := range res.Data.DissList {
			if d.DirID == 205 && d.TID == 0 {
				// QZone background music placeholder.
				continue
			}
			if d.TID <= 0 {
				continue
			}
			id := strconv.FormatInt(d.TID, 10)
			if seen[id] {
				continue
			}
			seen[id] = true
			name := strings.TrimSpace(d.DissName)
			if d.DirID == 201 && (name == "" || name == "我喜欢") {
				name = "我喜欢"
			}
			out = append(out, QQPlaylistSummary{
				ID:         id,
				Name:       name,
				CoverURL:   qqHTTPS(d.DissCover),
				TrackCount: d.SongCnt,
				Subscribed: false,
				DirID:      d.DirID,
			})
		}
		if len(res.Data.DissList) < pageSize || (res.Data.Total > 0 && sin+len(res.Data.DissList) >= res.Data.Total) {
			break
		}
	}

	// Collected playlists.
	for sin := 0; sin < 500; sin += pageSize {
		var res struct {
			Data struct {
				TotalDiss int `json:"totaldiss"`
				CDList    []struct {
					DissID   json.RawMessage `json:"dissid"`
					DissName string          `json:"dissname"`
					Logo     string          `json:"logo"`
					SongNum  int             `json:"songnum"`
				} `json:"cdlist"`
			} `json:"data"`
		}
		q := url.Values{
			"format":     {"json"},
			"inCharset":  {"utf8"},
			"outCharset": {"utf-8"},
			"cid":        {"205360956"},
			"userid":     {uin},
			"reqtype":    {"3"},
			"sin":        {strconv.Itoa(sin)},
			"ein":        {strconv.Itoa(sin + pageSize - 1)},
			"g_tk":       {gtk},
		}
		if err := qqDo(ctx, http.MethodGet, qqMusicCBase+"/fav/fcgi-bin/fcg_get_profile_order_asset.fcg?"+q.Encode(), cookie, nil, &res); err != nil {
			break
		}
		for _, d := range res.Data.CDList {
			id := parseRawJSONID(d.DissID)
			if id == "" || id == "0" || seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, QQPlaylistSummary{
				ID:         id,
				Name:       strings.TrimSpace(d.DissName),
				CoverURL:   qqHTTPS(d.Logo),
				TrackCount: d.SongNum,
				Subscribed: true,
			})
		}
		if len(res.Data.CDList) < pageSize || (res.Data.TotalDiss > 0 && sin+len(res.Data.CDList) >= res.Data.TotalDiss) {
			break
		}
	}
	return out, nil
}

func parseRawJSONID(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	s = strings.Trim(s, `"`)
	return strings.TrimSpace(s)
}

type qqRawSong struct {
	ID       int64  `json:"id"`
	MID      string `json:"mid"`
	Name     string `json:"name"`
	Title    string `json:"title"`
	Interval int64  `json:"interval"` // seconds
	Singer   []struct {
		Name  string `json:"name"`
		Title string `json:"title"`
	} `json:"singer"`
	Album struct {
		Name  string `json:"name"`
		Title string `json:"title"`
		MID   string `json:"mid"`
	} `json:"album"`
}

func (r qqRawSong) toPlaylistTrack() QQPlaylistTrack {
	artists := make([]string, 0, len(r.Singer))
	for _, s := range r.Singer {
		if name := cmp.Or(strings.TrimSpace(s.Name), strings.TrimSpace(s.Title)); name != "" {
			artists = append(artists, name)
		}
	}
	albumName := cmp.Or(strings.TrimSpace(r.Album.Name), strings.TrimSpace(r.Album.Title))
	albumMID := strings.TrimSpace(r.Album.MID)
	pic := ""
	if albumMID != "" {
		pic = "https://y.gtimg.cn/music/photo_new/T002R300x300M000" + albumMID + ".jpg"
	}
	return QQPlaylistTrack{
		ID:       r.ID,
		MID:      strings.TrimSpace(r.MID),
		Name:     cmp.Or(strings.TrimSpace(r.Name), strings.TrimSpace(r.Title)),
		Artists:  artists,
		Album:    albumName,
		AlbumMID: albumMID,
		PicURL:   pic,
		Duration: r.Interval * 1000,
	}
}

// QQPlaylist fetches the playlist metadata and all tracks for disstid.
func QQPlaylist(ctx context.Context, cookie, id string) (*QQPlaylistDetail, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("无效的 QQ 音乐歌单 ID")
	}
	gtk := strconv.FormatInt(qqGTK(cookie), 10)
	const pageSize = 500
	var detail *QQPlaylistDetail
	seenMID := map[string]bool{}

	for begin := 0; begin < 5000; begin += pageSize {
		var res struct {
			CDList []struct {
				DissID       json.RawMessage `json:"disstid"`
				DissName     string          `json:"dissname"`
				Logo         string          `json:"logo"`
				SongNum      int             `json:"songnum"`
				TotalSongNum int             `json:"total_song_num"`
				SongList     []qqRawSong     `json:"songlist"`
			} `json:"cdlist"`
		}
		q := url.Values{
			"type":       {"1"},
			"json":       {"1"},
			"utf8":       {"1"},
			"onlysong":   {"0"},
			"new_format": {"1"},
			"disstid":    {id},
			"format":     {"json"},
			"inCharset":  {"utf8"},
			"outCharset": {"utf-8"},
			"song_begin": {strconv.Itoa(begin)},
			"song_num":   {strconv.Itoa(pageSize)},
			"g_tk":       {gtk},
		}
		if err := qqDo(ctx, http.MethodGet, qqMusicCBase+"/qzone/fcg-bin/fcg_ucc_getcdinfo_byids_cp.fcg?"+q.Encode(), cookie, nil, &res); err != nil {
			if detail != nil && len(detail.Tracks) > 0 {
				break
			}
			return nil, err
		}
		if len(res.CDList) == 0 {
			if detail != nil {
				break
			}
			return nil, errors.New("未找到该 QQ 音乐歌单，可能已被删除或设为私密")
		}
		cd := res.CDList[0]
		total := max(cd.TotalSongNum, cd.SongNum)
		if detail == nil {
			resolvedID := cmp.Or(parseRawJSONID(cd.DissID), id)
			detail = &QQPlaylistDetail{
				ID:         resolvedID,
				Name:       strings.TrimSpace(cd.DissName),
				CoverURL:   qqHTTPS(cd.Logo),
				TrackCount: total,
			}
		}
		for _, raw := range cd.SongList {
			tr := raw.toPlaylistTrack()
			if tr.MID == "" || tr.Name == "" || seenMID[tr.MID] {
				continue
			}
			seenMID[tr.MID] = true
			detail.Tracks = append(detail.Tracks, tr)
		}
		if len(cd.SongList) < pageSize || (total > 0 && begin+len(cd.SongList) >= total) {
			break
		}
	}
	if detail == nil {
		return nil, errors.New("未找到该 QQ 音乐歌单")
	}
	detail.TrackCount = max(detail.TrackCount, len(detail.Tracks))
	return detail, nil
}

var (
	// ErrQQUnavailable indicates QQ Music returned no playable audio URL for a song.
	ErrQQUnavailable = errors.New("QQ 音乐该歌曲暂无可用音频")
	// ErrQQTrialOnly indicates QQ Music only returned a short VIP trial preview.
	ErrQQTrialOnly = errors.New("QQ 音乐该歌曲仅支持试听")
)

// QQSongMedia resolves a direct unencrypted audio stream URL for songMID using
// QQ Music's CgiGetVkey endpoint. If only a trial preview or no URL is returned,
// it returns ErrQQTrialOnly or ErrQQUnavailable so the caller can fall back to
// local/cloud or Spotify playback.
func QQSongMedia(ctx context.Context, cookie, uin, songMID string) (*Media, error) {
	songMID = strings.TrimSpace(songMID)
	if songMID == "" {
		return nil, ErrQQUnavailable
	}
	if uin == "" {
		uin = ParseQQCookieUIN(cookie)
	}
	if uin == "" {
		uin = "0"
	}
	uinNum, _ := strconv.ParseInt(uin, 10, 64)
	filenames := []string{
		"M800" + songMID + ".mp3",
		"M500" + songMID + ".mp3",
		"C400" + songMID + ".m4a",
	}
	payload := map[string]any{
		"req_0": map[string]any{
			"module": "vkey.GetVkeyServer",
			"method": "CgiGetVkey",
			"param": map[string]any{
				"guid":      "1429839143",
				"songmid":   []string{songMID, songMID, songMID},
				"songtype":  []int{0, 0, 0},
				"filename":  filenames,
				"uin":       uin,
				"loginflag": 1,
				"platform":  "20",
			},
		},
		"comm": map[string]any{
			"uin":    uinNum,
			"format": "json",
			"ct":     24,
			"cv":     0,
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	var res struct {
		Req0 struct {
			Code int `json:"code"`
			Data struct {
				SIP         []string `json:"sip"`
				MidURLInfo  []struct {
					SongMID  string `json:"songmid"`
					Filename string `json:"filename"`
					PURL     string `json:"purl"`
					Result   int    `json:"result"`
				} `json:"midurlinfo"`
			} `json:"data"`
		} `json:"req_0"`
	}
	if err := qqDo(ctx, http.MethodPost, qqMusicUBase+"/cgi-bin/musicu.fcg", cookie, body, &res); err != nil {
		return nil, err
	}
	if res.Req0.Code != 0 {
		return nil, ErrQQUnavailable
	}
	collectSIPs := func(raw []string, fallback []string) []string {
		var httpsList, httpList []string
		seen := map[string]bool{}
		for _, s := range raw {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			if !strings.HasSuffix(s, "/") {
				s += "/"
			}
			if seen[s] {
				continue
			}
			seen[s] = true
			if strings.HasPrefix(s, "https://") {
				httpsList = append(httpsList, s)
			} else {
				httpList = append(httpList, s)
			}
		}
		out := append(httpsList, httpList...)
		if len(out) > 0 {
			return out
		}
		if len(fallback) > 0 {
			return fallback
		}
		return []string{"https://isure.stream.qqmusic.qq.com/"}
	}
	sips := collectSIPs(res.Req0.Data.SIP, nil)

	sawTrial := false
	tryInfos := func(infos []struct {
		SongMID  string `json:"songmid"`
		Filename string `json:"filename"`
		PURL     string `json:"purl"`
		Result   int    `json:"result"`
	}, hosts []string) *Media {
		headers := map[string]string{
			"Referer":    "https://y.qq.com/",
			"User-Agent": UserAgent,
		}
		for _, info := range infos {
			purl := strings.TrimSpace(info.PURL)
			if purl == "" {
				continue
			}
			if strings.HasPrefix(purl, "RS02") || strings.HasPrefix(purl, "O4M") {
				sawTrial = true
				continue
			}
			rel := strings.TrimPrefix(purl, "/")
			for _, sip := range hosts {
				streamURL := sip + rel
				if err := probeQQStream(ctx, streamURL, headers); err != nil {
					continue
				}
				return &Media{
					File:    streamURL,
					Headers: headers,
				}
			}
		}
		return nil
	}
	if m := tryInfos(res.Req0.Data.MidURLInfo, sips); m != nil {
		return m, nil
	}
	// Fallback: omit explicit filename so QQ Music resolves tracks whose
	// media_mid differs from songmid.
	autoPayload := map[string]any{
		"req_0": map[string]any{
			"module": "vkey.GetVkeyServer",
			"method": "CgiGetVkey",
			"param": map[string]any{
				"guid":      "1429839143",
				"songmid":   []string{songMID},
				"songtype":  []int{0},
				"uin":       uin,
				"loginflag": 1,
				"platform":  "20",
			},
		},
		"comm": map[string]any{
			"uin":    uinNum,
			"format": "json",
			"ct":     24,
			"cv":     0,
		},
	}
	if autoBody, err := json.Marshal(autoPayload); err == nil {
		var autoRes struct {
			Req0 struct {
				Code int `json:"code"`
				Data struct {
					SIP        []string `json:"sip"`
					MidURLInfo []struct {
						SongMID  string `json:"songmid"`
						Filename string `json:"filename"`
						PURL     string `json:"purl"`
						Result   int    `json:"result"`
					} `json:"midurlinfo"`
				} `json:"data"`
			} `json:"req_0"`
		}
		if qqDo(ctx, http.MethodPost, qqMusicUBase+"/cgi-bin/musicu.fcg", cookie, autoBody, &autoRes) == nil && autoRes.Req0.Code == 0 {
			autoSIPs := collectSIPs(autoRes.Req0.Data.SIP, sips)
			if m := tryInfos(autoRes.Req0.Data.MidURLInfo, autoSIPs); m != nil {
				return m, nil
			}
		}
	}
	if sawTrial {
		return nil, ErrQQTrialOnly
	}
	return nil, ErrQQUnavailable
}

// probeQQStream verifies a direct audio URL actually serves audio bytes rather
// than a 403/404 or HTML error page that would trigger MEDIA_ELEMENT_ERROR in
// WebView2 and skip fallback.
var probeQQStream = ProbeAudioStream

// ProbeAudioStream sends a minimal 2-byte Range GET to verify that rawURL
// serves playable audio rather than a 403/404, HTML page, or empty response.
func ProbeAudioStream(ctx context.Context, rawURL string, headers map[string]string) error {
	probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Range", "bytes=0-1")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("audio stream HTTP %d", res.StatusCode)
	}
	ct := strings.ToLower(strings.TrimSpace(res.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "text/") || strings.Contains(ct, "json") || strings.Contains(ct, "html") || strings.Contains(ct, "xml") {
		return fmt.Errorf("audio stream non-audio content-type %q", ct)
	}
	var buf [1]byte
	if n, err := res.Body.Read(buf[:]); n == 0 && err != nil {
		return fmt.Errorf("audio stream empty body: %w", err)
	}
	return nil
}

// QQMusicLyricsByMID fetches timed/plain lyrics and optional Chinese translation
// directly for a known QQ Music songmid.
func QQMusicLyricsByMID(mid string) (synced, translation, plain string, err error) {
	mid = strings.TrimSpace(mid)
	if mid == "" {
		return "", "", "", nil
	}
	var res struct {
		Lyric string `json:"lyric"`
		Trans string `json:"trans"`
	}
	q := url.Values{
		"songmid":  {mid},
		"format":   {"json"},
		"nobase64": {"1"},
	}
	if err := qqDo(context.Background(), http.MethodGet, qqMusicCBase+"/lyric/fcgi-bin/fcg_query_lyric_new.fcg?"+q.Encode(), "", nil, &res); err != nil {
		return "", "", "", err
	}
	lrc := strings.TrimSpace(res.Lyric)
	tr := strings.TrimSpace(res.Trans)
	if lrc == "" {
		return "", "", "", nil
	}
	if lrcTimed.MatchString(lrc) {
		if !lrcTimed.MatchString(tr) {
			tr = ""
		}
		return lrc, tr, "", nil
	}
	return "", "", lrc, nil
}

// qqMusicSign computes the zzc request signature expected by musics.fcg.
func qqMusicSign(payload []byte) string {
	h := sha1.Sum(payload)
	hexStr := strings.ToUpper(hex.EncodeToString(h[:]))
	p1 := [...]int{23, 14, 6, 36, 16, 40, 7, 19}
	p2 := [...]int{16, 1, 32, 12, 19, 27, 8, 5}
	scramble := [...]byte{89, 39, 179, 150, 218, 82, 58, 252, 177, 52, 186, 123, 120, 64, 242, 133, 143, 161, 121, 179}
	var head, tail strings.Builder
	for _, i := range p1 {
		if i < len(hexStr) {
			head.WriteByte(hexStr[i])
		}
	}
	for _, i := range p2 {
		if i < len(hexStr) {
			tail.WriteByte(hexStr[i])
		}
	}
	var mid [20]byte
	for i := range mid {
		mid[i] = h[i] ^ scramble[i]
	}
	b64 := base64.StdEncoding.EncodeToString(mid[:])
	b64 = strings.NewReplacer("+", "", "/", "", "=", "").Replace(b64)
	return strings.ToLower("zzc" + head.String() + b64 + tail.String())
}

func qqSearchSongsMobile(ctx context.Context, query string, limit int) ([]qqRawSong, int, error) {
	payload := map[string]any{
		"comm": map[string]string{
			"ct":             "11",
			"v":              "20080508",
			"tmeLoginType":   "0",
			"tmeLoginMethod": "0",
		},
		"req": map[string]any{
			"module": "music.search.SearchCgiService",
			"method": "DoSearchForQQMusicMobile",
			"param": map[string]any{
				"query":        query,
				"highlight":    0,
				"searchid":     "",
				"sub_searchid": 0,
				"search_type":  0,
				"nqc_flag":     0,
				"sin":          0,
				"ein":          limit,
				"page_num":     1,
				"num_per_page": limit,
				"cat":          2,
				"grp":          1,
				"remoteplace":  "",
				"from":         "",
				"multi_zhida":  1,
				"sem":          0,
				"related_data": "",
				"ambi_data":    "",
			},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	var res struct {
		Req struct {
			Code int `json:"code"`
			Data struct {
				Body struct {
					ItemSong []qqRawSong `json:"item_song"`
				} `json:"body"`
			} `json:"data"`
		} `json:"req"`
	}
	// DoSearchForQQMusicMobile avoids desktop anti-bot code 2001 rejections
	// and does not require a user cookie.
	if err := qqDo(ctx, http.MethodPost, qqMusicUBase+"/cgi-bin/musicu.fcg", "", body, &res); err != nil {
		return nil, 0, err
	}
	return res.Req.Data.Body.ItemSong, res.Req.Code, nil
}

func qqSearchSongsDesktop(ctx context.Context, cookie, query string, limit int) ([]qqRawSong, int, error) {
	var uin int64
	if rawUIN := ParseQQCookieUIN(cookie); rawUIN != "" {
		uin, _ = strconv.ParseInt(rawUIN, 10, 64)
	}
	payload := map[string]any{
		"comm": map[string]any{
			"ct":  19,
			"cv":  1859,
			"uin": uin,
		},
		"req": map[string]any{
			"module": "music.search.SearchCgiService",
			"method": "DoSearchForQQMusicDesktop",
			"param": map[string]any{
				"grp":          1,
				"query":        query,
				"page_num":     1,
				"num_per_page": limit,
				"search_type":  0,
			},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	var res struct {
		Req struct {
			Code int `json:"code"`
			Data struct {
				Body struct {
					Song struct {
						List []qqRawSong `json:"list"`
					} `json:"song"`
				} `json:"body"`
			} `json:"data"`
		} `json:"req"`
	}
	endpoint := qqMusicUBase + "/cgi-bin/musics.fcg?sign=" + qqMusicSign(body)
	if err := qqDo(ctx, http.MethodPost, endpoint, cookie, body, &res); err != nil {
		return nil, 0, err
	}
	return res.Req.Data.Body.Song.List, res.Req.Code, nil
}

func qqSearchSongs(ctx context.Context, cookie, query string, limit int) ([]qqRawSong, error) {
	// Prefer DoSearchForQQMusicMobile: DoSearchForQQMusicDesktop frequently
	// triggers anti-bot code 2001 even when signed.
	if list, code, err := qqSearchSongsMobile(ctx, query, limit); err == nil && code == 0 && len(list) > 0 {
		return list, nil
	}
	// Fallback to signed desktop search (anonymous first to avoid stale cookie 2001).
	list, code, err := qqSearchSongsDesktop(ctx, "", query, limit)
	if err == nil && code == 0 {
		return list, nil
	}
	if strings.TrimSpace(cookie) != "" {
		if list2, code2, err2 := qqSearchSongsDesktop(ctx, cookie, query, limit); err2 == nil && code2 == 0 {
			return list2, nil
		}
	}
	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("QQ 音乐搜索失败 (%d)", code)
}

// SearchQQTracks searches QQ Music for songs matching query and returns Track
// values compatible with Sonora's track rows and direct QQ Music playback.
func SearchQQTracks(ctx context.Context, cookie, query string, limit int) ([]Track, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 30
	}
	if limit > 60 {
		limit = 60
	}
	if ctx == nil {
		ctx = context.Background()
	}
	list, err := qqSearchSongs(ctx, cookie, q, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Track, 0, len(list))
	seen := make(map[string]bool, len(list))
	for _, raw := range list {
		mid := strings.TrimSpace(raw.MID)
		if mid == "" || seen[mid] {
			continue
		}
		seen[mid] = true
		out = append(out, raw.toPlaylistTrack().ToTrack())
	}
	return out, nil
}

// SearchQQSongMIDs searches QQ Music for matching song MIDs for t, ordered by
// match quality so callers can try them in sequence when Spotify is throttled.
func SearchQQSongMIDs(ctx context.Context, cookie string, t Track) []string {
	title := strings.TrimSpace(t.Name)
	if title == "" {
		return nil
	}
	artists := make([]string, 0, len(t.Artists))
	for _, ar := range t.Artists {
		if name := strings.TrimSpace(ar.Name); name != "" {
			artists = append(artists, name)
		}
	}
	want := ExternalTrackQuery{
		Name:     title,
		Artists:  artists,
		Album:    strings.TrimSpace(t.Album.Name),
		Duration: t.Duration,
	}
	simplifiedTitle := lyrics.SimplifyText(title)
	if simplifiedTitle == "" {
		simplifiedTitle = title
	}
	queries := make([]string, 0, 2)
	if len(artists) > 0 {
		queries = append(queries, simplifiedTitle+" "+lyrics.SimplifyText(artists[0]))
	}
	queries = append(queries, simplifiedTitle)

	searchOnce := func(query string) []string {
		list, err := qqSearchSongs(ctx, cookie, query, 10)
		if err != nil || len(list) == 0 {
			return nil
		}
		candidates := make([]Track, 0, len(list))
		midByID := make(map[string]string, len(list))
		for _, raw := range list {
			mid := strings.TrimSpace(raw.MID)
			if mid == "" {
				continue
			}
			qt := raw.toPlaylistTrack()
			tr := qt.ToTrack()
			candidates = append(candidates, tr)
			midByID[tr.ID] = mid
		}
		var out []string
		seen := map[string]bool{}
		remaining := candidates
		for len(out) < 3 && len(remaining) > 0 {
			hit, ok := MatchExternalCandidate(want, remaining, true)
			if !ok {
				break
			}
			if mid := midByID[hit.ID]; mid != "" && !seen[mid] {
				seen[mid] = true
				out = append(out, mid)
			}
			next := remaining[:0]
			for _, c := range remaining {
				if c.ID != hit.ID {
					next = append(next, c)
				}
			}
			remaining = next
		}
		return out
	}

	for _, query := range queries {
		if ctx.Err() != nil {
			break
		}
		if out := searchOnce(query); len(out) > 0 {
			return out
		}
	}
	return nil
}

// QQDailyRecommend fetches QQ Music's daily recommended songs ("猜你喜欢",
// radio id 99 via pf.radiosvr / GetRadiosonglist; personalized when cookie is
// authenticated, public daily picks otherwise).
func QQDailyRecommend(ctx context.Context, cookie string) ([]Track, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	uin := cmp.Or(ParseQQCookieUIN(cookie), "0")
	payload := map[string]any{
		"comm": map[string]any{
			"ct":  "19",
			"cv":  "1859",
			"uin": uin,
		},
		"req": map[string]any{
			"module": "pf.radiosvr",
			"method": "GetRadiosonglist",
			"param": map[string]any{
				"id":        99,
				"firstplay": 1,
				"num":       30,
			},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	var res struct {
		Req struct {
			Code int `json:"code"`
			Data struct {
				TrackList []qqRawSong `json:"track_list"`
			} `json:"data"`
		} `json:"req"`
	}
	if err := qqDo(ctx, http.MethodPost, qqMusicUBase+"/cgi-bin/musicu.fcg", cookie, body, &res); err != nil {
		return nil, err
	}
	if res.Req.Code != 0 {
		return nil, fmt.Errorf("qq daily recommend: code %d", res.Req.Code)
	}
	out := make([]Track, 0, len(res.Req.Data.TrackList))
	seen := map[string]bool{}
	for _, raw := range res.Req.Data.TrackList {
		mid := strings.TrimSpace(raw.MID)
		if mid == "" || seen[mid] {
			continue
		}
		seen[mid] = true
		out = append(out, raw.toPlaylistTrack().ToTrack())
	}
	return out, nil
}

// QQPlaylistAddTrack adds songMID to a user-owned QQ Music playlist identified by dirID.
func QQPlaylistAddTrack(ctx context.Context, cookie string, dirID int64, songMID string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	songMID = strings.TrimSpace(songMID)
	if !HasQQAuthCookie(cookie) {
		return errors.New("请先登录 QQ 音乐账号")
	}
	if dirID <= 0 || songMID == "" {
		return errors.New("无效的 QQ 音乐歌单或歌曲信息")
	}
	uin := ParseQQCookieUIN(cookie)
	gtk := strconv.FormatInt(qqGTK(cookie), 10)
	form := url.Values{
		"loginUin":    {uin},
		"hostUin":     {"0"},
		"format":      {"json"},
		"inCharset":   {"utf8"},
		"outCharset":  {"utf-8"},
		"notice":      {"0"},
		"platform":    {"yqq.post"},
		"needNewCode": {"0"},
		"uin":         {uin},
		"midlist":     {songMID},
		"typelist":    {"13"},
		"dirid":       {strconv.FormatInt(dirID, 10)},
		"addtype":     {""},
		"formsender":  {"4"},
		"source":      {"153"},
		"r2":          {"0"},
		"r3":          {"1"},
		"utf8":        {"1"},
		"g_tk":        {gtk},
	}
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	fullURL := qqMusicCBase + "/splcloud/fcgi-bin/fcg_music_add2songdir.fcg?g_tk=" + url.QueryEscape(gtk)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, fullURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", "https://y.qq.com/")
	req.Header.Set("Origin", "https://y.qq.com")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", cookie)
	res, err := Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return &Throttled{Wait: RetryAfter(res.Header)}
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("qqmusic: HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return err
	}
	decoded, err := decodeQQResponse(raw)
	if err != nil {
		return err
	}
	var status struct {
		Code    int    `json:"code"`
		Msg     string `json:"msg"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(decoded, &status); err != nil {
		return err
	}
	if status.Code != 0 {
		msg := cmp.Or(strings.TrimSpace(status.Msg), strings.TrimSpace(status.Message))
		if msg != "" {
			return fmt.Errorf("qqmusic: code %d (%s)", status.Code, msg)
		}
		return fmt.Errorf("qqmusic: code %d", status.Code)
	}
	return nil
}
