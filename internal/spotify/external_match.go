package spotify

import (
	"slices"
	"sort"
	"strings"
	"unicode"

	"vinyl/internal/lyrics"
)

// ExternalTrackQuery describes track metadata from an external music service
// (such as NetEase or QQ Music) for matching local/cloud or Spotify tracks.
type ExternalTrackQuery struct {
	Name     string
	Artists  []string
	Album    string
	Duration int64 // milliseconds
	Aliases  []string
	Trans    []string
}

// MatchExternalCandidate picks the best matching track from candidates
// (either local/cloud library tracks or Spotify search results), rejecting
// mismatched version tags (live/remix/instrumental).
func MatchExternalCandidate(want ExternalTrackQuery, candidates []Track, requirePlayable bool) (Track, bool) {
	if want.Name == "" || len(candidates) == 0 {
		return Track{}, false
	}
	type scored struct {
		track Track
		tier  int
		diff  int64
	}
	var hits []scored
	for _, cand := range candidates {
		if cand.Episode || cand.Name == "" {
			continue
		}
		if requirePlayable && !cand.Playable() {
			continue
		}
		if lyrics.HasExtraVersionTag(want.Name, want.Album, cand.Name) {
			continue
		}
		gotArtists := make([]string, 0, len(cand.Artists))
		for _, a := range cand.Artists {
			if name := strings.TrimSpace(a.Name); name != "" {
				gotArtists = append(gotArtists, name)
			}
		}
		artistOK := lyrics.ArtistsMatch(want.Artists, gotArtists)
		crossArtist := !artistOK && len(want.Artists) > 0 && len(gotArtists) > 0 &&
			(lyrics.CrossScript(strings.Join(want.Artists, " "), strings.Join(gotArtists, " ")) ||
				localizedCJKArtistsMatch(want.Artists, gotArtists))

		var diff int64
		if want.Duration > 0 && cand.Duration > 0 {
			diff = max(want.Duration-cand.Duration, cand.Duration-want.Duration)
		}
		if want.Duration > 0 && cand.Duration > 0 && diff > 25000 {
			continue
		}

		titleExact := sameTitle(cand.Name, want.Name)
		titleBilingual := func() bool {
			if ok, _ := lyrics.BilingualParenMatch(want.Name, cand.Name); ok {
				return true
			}
			ok, _ := lyrics.BilingualParenMatch(cand.Name, want.Name)
			return ok
		}()
		titleAlias := neteaseAliasMatches(cand.Name, want.Aliases, want.Trans)
		albumOK := want.Album != "" && lyrics.AlbumMatches(want.Album, cand.Album.Name)

		tier := -1
		switch {
		case titleExact && (artistOK || len(want.Artists) == 0 || len(gotArtists) == 0) && diff <= 6000:
			tier = 0
		case (titleBilingual || titleAlias) && artistOK && diff <= 8000:
			tier = 1
		case titleExact && albumOK && diff <= 12000:
			tier = 1
		case titleExact && crossArtist && (albumOK || diff <= 4000):
			tier = 1
		case titleExact && artistOK && diff <= 20000:
			tier = 2
		case (titleBilingual || titleAlias) && (artistOK || crossArtist) && diff <= 15000:
			tier = 2
		case lyrics.CrossScript(want.Name, cand.Name) && artistOK && (albumOK || (want.Duration > 0 && cand.Duration > 0 && diff <= 4000)):
			tier = 3
		case lyrics.CrossScript(want.Name, cand.Name) && crossArtist && albumOK && (want.Duration == 0 || cand.Duration == 0 || diff <= 6000):
			tier = 3
		}
		if tier >= 0 {
			hits = append(hits, scored{track: cand, tier: tier, diff: diff})
		}
	}
	if len(hits) == 0 {
		return Track{}, false
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].tier != hits[j].tier {
			return hits[i].tier < hits[j].tier
		}
		if hits[i].track.Playable() != hits[j].track.Playable() {
			return hits[i].track.Playable()
		}
		return hits[i].diff < hits[j].diff
	})
	return hits[0].track, true
}

// ExternalSearchQueries builds prioritized Spotify search queries for an external track.
func ExternalSearchQueries(t ExternalTrackQuery) []string {
	firstArtist := ""
	if len(t.Artists) > 0 {
		firstArtist = strings.TrimSpace(t.Artists[0])
	}
	addRaw := func(list []string, q string) []string {
		q = strings.TrimSpace(q)
		if q != "" && !slices.Contains(list, q) {
			list = append(list, q)
		}
		return list
	}
	add := func(list []string, title, artist string) []string {
		title = strings.TrimSpace(title)
		if title == "" {
			return list
		}
		if artist != "" {
			list = addRaw(list, title+" "+artist)
		} else {
			list = addRaw(list, title)
		}
		return list
	}
	var queries []string
	cleaned := cleanTitle(t.Name)
	if cleaned != "" {
		asciiTitle := lyrics.StripLatinDiacritics(cleaned)
		asciiArtist := lyrics.StripLatinDiacritics(firstArtist)
		// Put the diacritic-folded "title artist" query first so accented
		// tracks (e.g. "Sofía" / "Álvaro Soler") match in a single Spotify request.
		queries = add(queries, asciiTitle, asciiArtist)
		if asciiTitle != cleaned || asciiArtist != firstArtist {
			queries = add(queries, cleaned, firstArtist)
		}
	}
	if len(queries) == 0 {
		queries = add(queries, t.Name, firstArtist)
	}
	// If the title pairs a localized name with a cross-script alias in parens
	// (e.g. "一天一天 (Haru Haru)"), also query the inner alias so Spotify finds it.
	if alias := crossScriptParenAlias(t.Name, cleaned); alias != "" {
		queries = add(queries, lyrics.StripLatinDiacritics(alias), lyrics.StripLatinDiacritics(firstArtist))
	}
	// Title-only fallback helps when an external catalog lists a localized artist
	// name while Spotify lists the romanized or translated artist name.
	if firstArtist != "" && cleaned != "" && len(queries) < 3 {
		queries = addRaw(queries, lyrics.StripLatinDiacritics(cleaned))
	}
	if len(queries) > 3 {
		queries = queries[:3]
	}
	return queries
}

func crossScriptParenAlias(title, outer string) string {
	if outer == "" {
		return ""
	}
	var cur strings.Builder
	depth := 0
	for _, r := range title {
		switch {
		case strings.ContainsRune("([（【", r):
			if depth == 0 {
				cur.Reset()
			} else {
				cur.WriteRune(r)
			}
			depth++
		case strings.ContainsRune(")]）】", r):
			if depth > 0 {
				depth--
				if depth == 0 {
					if p := strings.TrimSpace(cur.String()); p != "" && lyrics.CrossScript(outer, p) && !lyrics.HasExtraVersionTag(outer, "", p) {
						return p
					}
					cur.Reset()
				} else {
					cur.WriteRune(r)
				}
			}
		case depth > 0:
			cur.WriteRune(r)
		}
	}
	return ""
}

// localizedCJKArtistsMatch reports whether a Japanese Kanji+Kana artist name
// (e.g. "川嶋あい", "宇多田ヒカル") matches its Chinese/Kanji localized name on
// Spotify (e.g. "川嶋愛", "宇多田光") by requiring at least 2 shared simplified
// Han characters (or a matching leading surname when one name has only 1 Han
// character) while differing in Kana presence.
func localizedCJKArtistsMatch(want, got []string) bool {
	hasKana := func(s string) bool {
		for _, r := range s {
			if unicode.In(r, unicode.Hiragana, unicode.Katakana) {
				return true
			}
		}
		return false
	}
	hanList := func(s string) []rune {
		var out []rune
		for _, r := range lyrics.FoldRaw(s) {
			if unicode.Is(unicode.Han, r) {
				out = append(out, r)
			}
		}
		return out
	}
	for _, w := range want {
		wk := hasKana(w)
		wh := hanList(w)
		if len(wh) == 0 {
			continue
		}
		wSet := make(map[rune]bool, len(wh))
		for _, r := range wh {
			wSet[r] = true
		}
		for _, g := range got {
			if wk == hasKana(g) {
				continue
			}
			gh := hanList(g)
			if len(gh) == 0 {
				continue
			}
			shared := 0
			seen := map[rune]bool{}
			for _, r := range gh {
				if wSet[r] && !seen[r] {
					seen[r] = true
					shared++
				}
			}
			if shared >= 2 || (shared == 1 && (len(wh) == 1 || len(gh) == 1) && wh[0] == gh[0]) {
				return true
			}
		}
	}
	return false
}
