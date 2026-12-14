package app

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"vinyl/internal/localmusic"
	"vinyl/internal/spotify"
)

// externalPlaybackCache shares fallback resolution state across external
// streaming providers (NetEase and QQ Music), including resolved source labels
// and Spotify 429 throttle cooldowns.
type externalPlaybackCache struct {
	mu                   sync.RWMutex
	spotifyFallback      map[string]string    // track ID -> resolved Spotify track URI
	spotifyMissedUntil   map[string]time.Time // track ID -> avoid re-searching Spotify after miss
	spotifyCooldownUntil time.Time            // global cooldown after Spotify returns HTTP 429
	resolvedSource       map[string]string    // track ID -> human-readable active playback source
}

var externalCacheInitMu sync.Mutex

func (a *app) configurePlaybackSources() {
	a.pl.ResolveNetEase = a.resolveNetEasePlayback
	a.pl.ResolveQQMusic = a.resolveQQPlayback
	a.pl.ResolveSpotifyFallback = a.resolveSpotifyThrottledFallback
	a.pl.OnSpotifyThrottle = a.externalCache().coolSpotifyUntil
}

// Imported tracks can also lead to Spotify. Respect the same deadline for
// their searches and cached URIs as for the player's licence requests.
func (c *externalPlaybackCache) coolSpotifyUntil(until time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if until.After(c.spotifyCooldownUntil) {
		c.spotifyCooldownUntil = until
	}
}

func (a *app) externalCache() *externalPlaybackCache {
	externalCacheInitMu.Lock()
	defer externalCacheInitMu.Unlock()
	if a.externalPlayback == nil {
		a.externalPlayback = &externalPlaybackCache{
			spotifyFallback:    map[string]string{},
			spotifyMissedUntil: map[string]time.Time{},
			resolvedSource:     map[string]string{},
		}
	}
	return a.externalPlayback
}

func (a *app) setExternalResolvedSource(trackID, source string) {
	if trackID == "" {
		return
	}
	c := a.externalCache()
	c.mu.Lock()
	if c.resolvedSource == nil {
		c.resolvedSource = map[string]string{}
	}
	c.resolvedSource[trackID] = source
	c.mu.Unlock()
}

func (a *app) trackSourceDisplay(tr *spotify.Track) string {
	if tr == nil {
		return ""
	}
	if a.pl != nil && a.pl.Current() != nil && a.pl.Current().ID == tr.ID {
		if source := a.pl.FallbackSource(); source != "" {
			return source
		}
	}
	c := a.externalCache()
	c.mu.RLock()
	src := c.resolvedSource[tr.ID]
	c.mu.RUnlock()
	if src != "" {
		return src
	}
	if tr.QQMusic() {
		return "QQ 音乐"
	}
	if tr.NetEase() {
		return "网易云"
	}
	label, cached := hybridTrackSourceLabel(tr)
	if cached {
		return label + "（已缓存）"
	}
	return label
}

func trackToExternalQuery(tr spotify.Track) spotify.ExternalTrackQuery {
	artists := make([]string, 0, len(tr.Artists))
	for _, ar := range tr.Artists {
		if name := strings.TrimSpace(ar.Name); name != "" {
			artists = append(artists, name)
		}
	}
	return spotify.ExternalTrackQuery{
		Name:     tr.Name,
		Artists:  artists,
		Album:    tr.Album.Name,
		Duration: tr.Duration,
	}
}

var probeExternalMedia = func(ctx context.Context, m *spotify.Media) error {
	if m == nil || m.LocalPath != "" || m.File == "" {
		return nil
	}
	return spotify.ProbeAudioStream(ctx, m.File, m.Headers)
}

func (a *app) resolveExternalFallback(
	ctx context.Context,
	sourceName string,
	tr spotify.Track,
	primaryErr error,
	searchSpotify func(q string, limit int) ([]spotify.Track, error),
	resolveSpotify func(uri string) (*spotify.Media, error),
) (*spotify.Media, error) {
	want := trackToExternalQuery(tr)

	// 1. Fallback to local or cloud library if the user already has this song.
	if localSnap := spotify.LocalTracksSnapshot(); len(localSnap) > 0 {
		if hit, ok := spotify.MatchExternalCandidate(want, localSnap, false); ok {
			if m, err := resolveLocalOrCloudFallback(ctx, hit); err == nil && m != nil {
				src, _ := hybridTrackSourceLabel(&hit)
				a.setExternalResolvedSource(tr.ID, sourceName+"（已切换 "+src+"）")
				log.Printf("%s: %q (%s) unavailable (%v), playing local/cloud fallback %s", sourceName, tr.Name, tr.ID, primaryErr, hit.ID)
				return m, nil
			}
		}
	}

	// If the primary provider is rate-limiting us (HTTP 429), avoid cascading
	// into Spotify search bursts; let the player apply its throttle backoff.
	var primaryThr *spotify.Throttled
	if errors.As(primaryErr, &primaryThr) {
		return nil, &spotify.Throttled{Wait: primaryThr.Wait, Provider: sourceName}
	}

	// 2. Fallback to Spotify playback (using cached URI when available).
	cache := a.externalCache()
	now := time.Now()
	cache.mu.RLock()
	cachedURI := cache.spotifyFallback[tr.ID]
	cooldownUntil := cache.spotifyCooldownUntil
	missedUntil := cache.spotifyMissedUntil[tr.ID]
	cache.mu.RUnlock()

	recordThrottle := func(err error) bool {
		var thr *spotify.Throttled
		if !errors.As(err, &thr) {
			return false
		}
		wait := thr.Wait
		if wait < 30*time.Second {
			wait = 30 * time.Second
		}
		cache.coolSpotifyUntil(time.Now().Add(wait))
		return true
	}

	if now.Before(cooldownUntil) {
		// QQ already tries NetEase in resolveQQPlayback. For a NetEase
		// track try QQ directly while the Spotify route is unavailable.
		if tr.NetEase() {
			return a.resolveSpotifyThrottledFallback(ctx, tr)
		}
		return nil, primaryErr
	}

	if cachedURI != "" {
		m, err := resolveSpotify(cachedURI)
		if err == nil && m != nil {
			a.setExternalResolvedSource(tr.ID, sourceName+"（已切换 Spotify）")
			log.Printf("%s: %q (%s) unavailable (%v), playing cached Spotify fallback %s", sourceName, tr.Name, tr.ID, primaryErr, cachedURI)
			return m, nil
		}
		if recordThrottle(err) {
			return nil, err
		}
	}

	if !now.Before(missedUntil) {
		searchFailed := false
		for _, q := range spotify.ExternalSearchQueries(want) {
			if ctx.Err() != nil {
				break
			}
			results, err := searchSpotify(q, 12)
			if err != nil {
				if recordThrottle(err) {
					return nil, err
				}
				searchFailed = true
				continue
			}
			if hit, ok := spotify.MatchExternalCandidate(want, results, true); ok {
				uri := hit.URI()
				m, err := resolveSpotify(uri)
				if err == nil && m != nil {
					cache.mu.Lock()
					cache.spotifyFallback[tr.ID] = uri
					delete(cache.spotifyMissedUntil, tr.ID)
					cache.mu.Unlock()
					a.setExternalResolvedSource(tr.ID, sourceName+"（已切换 Spotify）")
					log.Printf("%s: %q (%s) unavailable (%v), playing Spotify fallback %s (%s)", sourceName, tr.Name, tr.ID, primaryErr, hit.Name, uri)
					return m, nil
				}
				if recordThrottle(err) {
					return nil, err
				}
				searchFailed = true
			}
		}
		if !searchFailed && ctx.Err() == nil {
			log.Printf("%s: %q (%s) Spotify fallback found no match", sourceName, tr.Name, tr.ID)
			cache.mu.Lock()
			if cache.spotifyMissedUntil == nil {
				cache.spotifyMissedUntil = map[string]time.Time{}
			}
			cache.spotifyMissedUntil[tr.ID] = time.Now().Add(10 * time.Minute)
			cache.mu.Unlock()
		}
	}

	return nil, primaryErr
}

func resolveLocalOrCloudFallback(ctx context.Context, hit spotify.Track) (*spotify.Media, error) {
	if hit.Cloud() {
		if cached := localmusic.CachedCloudAudio(hit.ID); cached != "" {
			return &spotify.Media{LocalPath: cached, Duration: hit.Length()}, nil
		}
		if hit.CloudURL == "" {
			return nil, errors.New("empty cloud url")
		}
		streamURL, headers, err := localmusic.ResolveCloudMedia(ctx, hit.CloudURL)
		if err != nil {
			return nil, err
		}
		localmusic.CacheCloudAudioAsync(hit, streamURL, headers)
		return &spotify.Media{File: streamURL, Headers: headers, Duration: hit.Length()}, nil
	}
	if hit.LocalPath != "" {
		if info, err := os.Stat(hit.LocalPath); err == nil && !info.IsDir() {
			return &spotify.Media{LocalPath: hit.LocalPath, Duration: hit.Length()}, nil
		}
	}
	return nil, errors.New("local fallback unreadable")
}

var (
	searchNetEaseForSpotify = spotify.SearchNetEaseSongIDsContext
	searchQQForSpotify      = spotify.SearchQQSongMIDs
)

// resolveSpotifyThrottledFallback finds an alternative playable stream (local /
// cloud library, NetEase Cloud Music, or QQ Music) when Spotify playback is
// rate-limited with HTTP 429.
func (a *app) resolveSpotifyThrottledFallback(ctx context.Context, tr spotify.Track) (*spotify.Media, error) {
	want := trackToExternalQuery(tr)
	baseLabel := "Spotify"
	if tr.NetEase() {
		baseLabel = "网易云"
	} else if tr.QQMusic() {
		baseLabel = "QQ 音乐"
	}

	// 1. Local or cloud library first (instant, no external rate limit).
	if localSnap := spotify.LocalTracksSnapshot(); len(localSnap) > 0 {
		if hit, ok := spotify.MatchExternalCandidate(want, localSnap, false); ok {
			if m, err := resolveLocalOrCloudFallback(ctx, hit); err == nil && m != nil {
				src, _ := hybridTrackSourceLabel(&hit)
				m.FallbackSource = baseLabel + "（限流已切换 " + src + "）"
				log.Printf("Spotify 限流: %q (%s) 已切换本地/云盘音源 %s", tr.Name, tr.ID, hit.ID)
				return m, nil
			}
		}
	}

	// 2. NetEase Cloud Music (skip if this track already originated from NetEase).
	if !tr.NetEase() && ctx.Err() == nil {
		if ids := searchNetEaseForSpotify(ctx, tr); len(ids) > 0 {
			neCookie := a.neteasePlaybackCookie()
			for i, id := range ids {
				if i >= 3 || ctx.Err() != nil {
					break
				}
				m, err := fetchNetEaseSongMedia(ctx, neCookie, id)
				var limited *spotify.Throttled
				if errors.As(err, &limited) {
					break
				}
				if err != nil || m == nil {
					continue
				}
				if probeExternalMedia(ctx, m) != nil {
					continue
				}
				if m.Duration <= 0 {
					m.Duration = tr.Length()
				}
				m.FallbackSource = baseLabel + "（限流已切换 网易云）"
				log.Printf("Spotify 限流: %q (%s) 已切换网易云音源 netease:%d", tr.Name, tr.ID, id)
				return m, nil
			}
		}
	}

	// 3. QQ Music (skip if this track already originated from QQ Music).
	if !tr.QQMusic() && ctx.Err() == nil {
		qqCookie := a.qqPlaybackCookie()
		if mids := searchQQForSpotify(ctx, qqCookie, tr); len(mids) > 0 {
			uin := spotify.ParseQQCookieUIN(qqCookie)
			for i, mid := range mids {
				if i >= 3 || ctx.Err() != nil {
					break
				}
				m, err := fetchQQSongMedia(ctx, qqCookie, uin, mid)
				var limited *spotify.Throttled
				if errors.As(err, &limited) {
					break
				}
				if err != nil || m == nil {
					continue
				}
				if probeExternalMedia(ctx, m) != nil {
					continue
				}
				if m.Duration <= 0 {
					m.Duration = tr.Length()
				}
				m.FallbackSource = baseLabel + "（限流已切换 QQ 音乐）"
				log.Printf("Spotify 限流: %q (%s) 已切换 QQ 音乐音源 qq:%s", tr.Name, tr.ID, mid)
				return m, nil
			}
		}
	}

	return nil, errors.New("no alternative audio source available")
}
