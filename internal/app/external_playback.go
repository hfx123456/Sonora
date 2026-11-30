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
	if tr.NetEase() || tr.QQMusic() {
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
		return nil, primaryErr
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
		cache.mu.Lock()
		if until := time.Now().Add(wait); until.After(cache.spotifyCooldownUntil) {
			cache.spotifyCooldownUntil = until
		}
		cache.mu.Unlock()
		return true
	}

	if cachedURI != "" && !now.Before(cooldownUntil) {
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

	if !now.Before(cooldownUntil) && !now.Before(missedUntil) {
		throttled := false
		searchFailed := false
		for _, q := range spotify.ExternalSearchQueries(want) {
			if ctx.Err() != nil {
				break
			}
			results, err := searchSpotify(q, 12)
			if err != nil {
				if recordThrottle(err) {
					throttled = true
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
		if !throttled && !searchFailed && ctx.Err() == nil {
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
