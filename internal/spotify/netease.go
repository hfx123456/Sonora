package spotify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"vinyl/internal/lyrics"
)

// neteaseURL is NetEase Cloud Music's; tests swap it.
var neteaseURL = "https://music.163.com"

var lrcTimed = regexp.MustCompile(`(?m)^\[\d+:\d+`)

// NetEaseLyrics looks t up on NetEase Cloud Music by its name and first
// artist and gives the lyrics, timed or plain, of the song of t's title
// whose length is nearest t's, within 2 seconds: NetEase has most Chinese
// songs, of the same recordings as Spotify's, their lengths the same to the
// millisecond. Only the name, the artist and the length leave; NetEase's
// text is in simplified characters.
func NetEaseLyrics(t Track) (synced, plain string, err error) {
	lyric, _, err := neteaseLyrics(t, false, nil, "")
	switch {
	case err != nil || lyric == "":
		return "", "", err
	case lrcTimed.MatchString(lyric):
		return lyric, "", nil
	}
	return "", lyric, nil
}

// NetEaseTranslation gives t's timed lyrics on NetEase with their
// translation into Chinese, timed as they are, when it has one: most songs
// in other languages have.
func NetEaseTranslation(t Track) (synced, translation string, err error) {
	return NetEaseTranslationMatching(t, nil)
}

// NetEaseTranslationMatching behaves like NetEaseTranslation, and when match is
// non-nil also checks artist- and duration-matched cross-script candidates whose
// album name differs (such as compilations), accepting the first candidate for
// which match(synced, translation) returns true.
func NetEaseTranslationMatching(t Track, match func(synced, translation string) bool) (synced, translation string, err error) {
	return neteaseTranslationMatching(t, match, "")
}

// NetEaseTranslationFor verifies translated candidates against the original
// lyrics. An original-language line can find tracks listed under another title.
func NetEaseTranslationFor(t Track, lines []lyrics.Line) (synced, translation string, err error) {
	if len(lines) == 0 || lines[0].Unsynced {
		return NetEaseTranslation(t)
	}
	var lyricQuery string
	if !t.Local() && !t.Unnamed() {
		for _, line := range lines {
			if lyrics.IsCredit(line.Text) || !lyrics.CrossScript(t.Name, line.Text) {
				continue
			}
			if phrase := []rune(strings.TrimSpace(line.Text)); len(phrase) >= 6 {
				lyricQuery = string(phrase[:min(len(phrase), 80)])
				break
			}
		}
	}
	return neteaseTranslationMatching(t, func(synced, translation string) bool {
		candidate := lyrics.Build(synced, translation, "")
		return lyrics.MatchingWords(lines, candidate) && slices.ContainsFunc(candidate, func(line lyrics.Line) bool {
			tr := strings.TrimSpace(line.Translation)
			return !lyrics.IsCredit(line.Text) && tr != "" && tr != "//"
		})
	}, lyricQuery)
}

func neteaseTranslationMatching(t Track, match func(synced, translation string) bool, lyricQuery string) (synced, translation string, err error) {
	lyric, tr, err := neteaseLyrics(t, true, match, lyricQuery)
	if err != nil || !lrcTimed.MatchString(lyric) || !lrcTimed.MatchString(tr) {
		return "", "", err
	}
	return lyric, tr, nil
}

type neteaseSong struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Alia    []string `json:"alia"`
	Tns     []string `json:"tns"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"ar"`
	Album struct {
		Name   string `json:"name"`
		PicURL string `json:"picUrl"`
	} `json:"al"`
	Duration int64 `json:"dt"`
}

type neteaseQuery struct {
	text    string
	byLyric bool
}

// neteaseLyrics gives the lyrics of t on NetEase and their translation,
// "" for music without words.
func neteaseLyrics(t Track, wantTranslation bool, match func(synced, translation string) bool, lyricQuery string) (lyric, translation string, err error) {
	if t.Episode || t.Name == "" || t.Length() <= 0 {
		return "", "", nil
	}
	queries := []neteaseQuery{{text: t.Name}}
	if cleaned := cleanTitle(t.Name); cleaned != "" && cleaned != strings.TrimSpace(t.Name) {
		queries = append(queries, neteaseQuery{text: cleaned})
	}
	if lyricQuery != "" {
		queries = append(queries, neteaseQuery{text: lyricQuery, byLyric: true})
	}
	seen := map[int64]bool{}
	var plainFallback string
	for _, q := range queries {
		ids, err := searchNetEaseCandidates(q, t, match != nil)
		if err != nil {
			return "", "", err
		}
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			lrc, tr, pure, err := fetchNetEaseSongLyrics(id)
			if err != nil {
				return "", "", err
			}
			if pure {
				if !wantTranslation && match == nil {
					return "", "", nil
				}
				continue
			}
			if match == nil {
				if wantTranslation {
					if lrcTimed.MatchString(lrc) && lrcTimed.MatchString(tr) {
						return lrc, tr, nil
					}
					continue
				}
				if lrcTimed.MatchString(lrc) {
					return lrc, tr, nil
				}
				if lrc != "" && plainFallback == "" {
					plainFallback = lrc
				}
				continue
			}
			if lrcTimed.MatchString(lrc) && lrcTimed.MatchString(tr) && match(lrc, tr) {
				return lrc, tr, nil
			}
		}
	}
	if !wantTranslation && match == nil && plainFallback != "" {
		return plainFallback, "", nil
	}
	return "", "", nil
}

// NetEaseLyricsByID fetches lyrics and optional Chinese translation directly
// for a known NetEase song ID.
func NetEaseLyricsByID(id int64) (synced, translation, plain string, err error) {
	if id <= 0 {
		return "", "", "", nil
	}
	lrc, tr, pure, err := fetchNetEaseSongLyrics(id)
	if err != nil || pure || lrc == "" {
		return "", "", "", err
	}
	if lrcTimed.MatchString(lrc) {
		if !lrcTimed.MatchString(tr) {
			tr = ""
		}
		return lrc, tr, "", nil
	}
	return "", "", lrc, nil
}

func fetchNetEaseSongLyrics(id int64) (lyric, translation string, pureMusic bool, err error) {
	var res struct {
		Lrc struct {
			Lyric string `json:"lyric"`
		} `json:"lrc"`
		Tlyric struct {
			Lyric string `json:"lyric"`
		} `json:"tlyric"`
		PureMusic bool `json:"pureMusic"`
	}
	if err := netease("/api/song/lyric?id="+strconv.FormatInt(id, 10)+"&lv=1&tv=-1", &res); err != nil {
		return "", "", false, err
	}
	if res.PureMusic {
		return "", "", true, nil
	}
	return strings.TrimSpace(res.Lrc.Lyric), strings.TrimSpace(res.Tlyric.Lyric), false, nil
}

// SearchNetEaseSongIDs searches NetEase Cloud Music for strictly matching song
// IDs for t (requiring both title and artist match so covers or different
// artists with the same song title are never returned).
func SearchNetEaseSongIDs(t Track) []int64 {
	return SearchNetEaseSongIDsContext(context.Background(), t)
}

// SearchNetEaseSongIDsContext stops searching if playback has moved on.
func SearchNetEaseSongIDsContext(ctx context.Context, t Track) []int64 {
	q := cleanTitle(t.Name)
	if q == "" {
		return nil
	}
	if simplified := lyrics.SimplifyText(q); simplified != "" {
		q = simplified
	}
	artists := make([]string, 0, len(t.Artists))
	for _, ar := range t.Artists {
		if name := strings.TrimSpace(ar.Name); name != "" {
			artists = append(artists, name)
		}
	}
	want := ExternalTrackQuery{
		Name:     t.Name,
		Artists:  artists,
		Album:    t.Album.Name,
		Duration: t.Duration,
	}
	queries := make([]string, 0, 2)
	if len(artists) > 0 {
		queries = append(queries, q+" "+lyrics.SimplifyText(artists[0]))
	}
	queries = append(queries, q)

	searchOnce := func(query string) []int64 {
		var found struct {
			Result struct {
				Songs []neteaseSong `json:"songs"`
			} `json:"result"`
		}
		if ctx.Err() != nil {
			return nil
		}
		attempt, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := neteaseWithContext(attempt, "/api/cloudsearch/pc?"+url.Values{"s": {query}, "type": {"1"}, "limit": {"10"}}.Encode(), &found); err != nil {
			return nil
		}
		candidates := make([]Track, 0, len(found.Result.Songs))
		idByTrackID := make(map[string]int64, len(found.Result.Songs))
		for _, s := range found.Result.Songs {
			if s.ID <= 0 {
				continue
			}
			ars := make([]Artist, 0, len(s.Artists))
			for _, a := range s.Artists {
				if name := strings.TrimSpace(a.Name); name != "" {
					ars = append(ars, Artist{Name: name})
				}
			}
			tid := "netease:" + strconv.FormatInt(s.ID, 10)
			candidates = append(candidates, Track{
				ID:       tid,
				Name:     s.Name,
				Artists:  ars,
				Album:    Album{Name: s.Album.Name},
				Duration: s.Duration,
			})
			idByTrackID[tid] = s.ID
		}
		var out []int64
		seen := map[int64]bool{}
		remaining := candidates
		for len(out) < 3 && len(remaining) > 0 {
			hit, ok := MatchExternalCandidate(want, remaining, true)
			if !ok {
				break
			}
			if id := idByTrackID[hit.ID]; id > 0 && !seen[id] {
				seen[id] = true
				out = append(out, id)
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
		if ids := searchOnce(query); len(ids) > 0 {
			return ids
		}
	}
	return nil
}

func searchNetEaseCandidates(query neteaseQuery, t Track, verifyWords bool) ([]int64, error) {
	q := query.text
	searchType := "1"
	if query.byLyric {
		searchType = "1006"
	} else if len(t.Artists) > 0 {
		q += " " + t.Artists[0].Name
	}
	var found struct {
		Result struct {
			Songs []neteaseSong `json:"songs"`
		} `json:"result"`
	}
	// Not search/get/web, which turns a fifth search in a few seconds
	// down for minutes.
	if err := netease("/api/cloudsearch/pc?"+url.Values{"s": {q}, "type": {searchType}, "limit": {"10"}}.Encode(), &found); err != nil {
		return nil, err
	}
	return rankNetEaseSongs(found.Result.Songs, t, verifyWords, query.byLyric), nil
}

func rankNetEaseSongs(songs []neteaseSong, t Track, verifyWords, lyricSearch bool) []int64 {
	var wantArtists []string
	for _, a := range t.Artists {
		if a.Name != "" {
			wantArtists = append(wantArtists, a.Name)
		}
	}
	type ranked struct {
		id   int64
		tier int
		diff int64
	}
	var cands []ranked
	for _, s := range songs {
		d := max(s.Duration-t.Duration, t.Duration-s.Duration)
		if d >= 2001 {
			continue
		}
		var gotArtists []string
		for _, a := range s.Artists {
			if a.Name != "" {
				gotArtists = append(gotArtists, a.Name)
			}
		}
		artistOK := lyrics.ArtistsMatch(wantArtists, gotArtists)
		if (lyricSearch && !artistOK) || lyrics.HasExtraVersionTag(t.Name, t.Album.Name, s.Name) {
			continue
		}
		crossArtist := !artistOK && len(wantArtists) > 0 && len(gotArtists) > 0 &&
			lyrics.CrossScript(strings.Join(wantArtists, " "), strings.Join(gotArtists, " "))

		tier := -1
		switch {
		case sameTitle(s.Name, t.Name) && (artistOK || len(wantArtists) == 0 || len(gotArtists) == 0 || (crossArtist && (lyrics.AlbumMatches(t.Album.Name, s.Album.Name) || t.Album.Name == "" || verifyWords))):
			tier = 0
		case artistOK && func() bool { ok, _ := lyrics.BilingualParenMatch(t.Name, s.Name); return ok }():
			tier = 1
		case artistOK && neteaseAliasMatches(t.Name, s.Alia, s.Tns):
			tier = 1
		case artistOK && lyrics.CrossScript(t.Name, s.Name):
			if lyrics.AlbumMatches(t.Album.Name, s.Album.Name) {
				tier = 2
			} else if verifyWords {
				tier = 3
			}
		case lyricSearch:
			tier = 3
		}
		if tier >= 0 {
			cands = append(cands, ranked{id: s.ID, tier: tier, diff: d})
		}
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].tier != cands[j].tier {
			return cands[i].tier < cands[j].tier
		}
		return cands[i].diff < cands[j].diff
	})
	var ids []int64
	const limit = 3
	for _, c := range cands {
		if !slices.Contains(ids, c.id) {
			ids = append(ids, c.id)
			if len(ids) >= limit {
				break
			}
		}
	}
	return ids
}

func neteaseAliasMatches(want string, alia, tns []string) bool {
	for _, list := range [][]string{alia, tns} {
		for _, item := range list {
			if sameTitle(item, want) {
				return true
			}
		}
	}
	return false
}

// SearchNetEaseTracks searches NetEase Cloud Music for playable track entries
// matching query, returning Track values compatible with Sonora's track rows
// and direct NetEase playback resolver.
func SearchNetEaseTracks(ctx context.Context, query string, limit int) ([]Track, error) {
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
	path := "/api/cloudsearch/pc?" + url.Values{
		"s":     {q},
		"type":  {"1"},
		"limit": {strconv.Itoa(limit)},
	}.Encode()
	var found struct {
		Result struct {
			Songs []neteaseSong `json:"songs"`
		} `json:"result"`
	}
	if err := neteaseWithContext(ctx, path, &found); err != nil {
		return nil, err
	}
	out := make([]Track, 0, len(found.Result.Songs))
	seen := make(map[int64]bool, len(found.Result.Songs))
	for _, s := range found.Result.Songs {
		if s.ID <= 0 || seen[s.ID] {
			continue
		}
		seen[s.ID] = true
		artists := make([]Artist, 0, len(s.Artists))
		for _, ar := range s.Artists {
			if name := strings.TrimSpace(ar.Name); name != "" {
				artists = append(artists, Artist{Name: name})
			}
		}
		pic := strings.TrimSpace(s.Album.PicURL)
		if strings.HasPrefix(pic, "http://") {
			pic = "https://" + strings.TrimPrefix(pic, "http://")
		}
		out = append(out, Track{
			ID:       "netease:" + strconv.FormatInt(s.ID, 10),
			Name:     strings.TrimSpace(s.Name),
			Artists:  artists,
			Album:    Album{Name: strings.TrimSpace(s.Album.Name), PicURL: pic},
			Duration: s.Duration,
		})
	}
	return out, nil
}

// netease gets path from NetEase into out, as its web page does, without
// signing in.
func netease(path string, out any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return neteaseWithContext(ctx, path, out)
}

func neteaseWithContext(ctx context.Context, path string, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, neteaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", "https://music.163.com/")
	res, err := Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return &LyricsError{"netease", res.StatusCode}
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return err
	}
	// It turns some requests down with 200 and a code of its own.
	var status struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(b, &status); err != nil {
		return err
	}
	if status.Code != http.StatusOK {
		return &LyricsError{"netease", status.Code}
	}
	return json.Unmarshal(b, out)
}

// sameTitle reports whether two titles name the same song after stripping
// bracketed or dashed suffixes and folding traditional/simplified Han.
func sameTitle(a, b string) bool {
	a, b = foldTitle(a), foldTitle(b)
	return a != "" && a == b
}

func cleanTitle(s string) string { return lyrics.CleanTitle(s) }
func foldTitle(s string) string  { return lyrics.FoldTitle(s) }
