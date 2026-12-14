// Package spotify reaches Spotify as its web player does: with the identity
// the web player gets for itself (see CaptureJS), its GraphQL queries
// (Pathfinder) and the spclient endpoints for lyrics and media.
package spotify

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"
)

// pathfinderURL is where the GraphQL queries go; tests swap it.
var pathfinderURL = "https://api-partner.spotify.com/pathfinder/v2/query"

const (
	spclientURL = "https://spclient.wg.spotify.com"
	// UserAgent is the browser the requests say they come from, as the web
	// player's own do.
	UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36 Edg/141.0.0.0"
)

func sameSiteRedirectHost(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	if a == b {
		return a != ""
	}
	if net.ParseIP(a) != nil || net.ParseIP(b) != nil {
		return false
	}
	da, errA := publicsuffix.EffectiveTLDPlusOne(a)
	db, errB := publicsuffix.EffectiveTLDPlusOne(b)
	return errA == nil && errB == nil && da == db
}

// Client is the HTTP client of every request to Spotify and its CDNs.
var Client = &http.Client{
	Timeout:   30 * time.Second,
	Transport: &http.Transport{Proxy: Proxy, ForceAttemptHTTP2: true, MaxIdleConnsPerHost: 8, IdleConnTimeout: 90 * time.Second},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if len(via) > 0 && via[0].URL != nil && req.URL != nil {
			orig := via[0].URL
			sameScheme := strings.EqualFold(req.URL.Scheme, orig.Scheme)
			sameHost := strings.EqualFold(req.URL.Host, orig.Host)
			if !sameScheme || !sameHost {
				req.Header.Del("Authorization")
			}
			if !sameScheme || (!sameHost && !sameSiteRedirectHost(req.URL.Hostname(), orig.Hostname())) {
				req.Header.Del("Cookie")
			}
		}
		return nil
	},
}

// Reachable reports whether Spotify answers, whatever it says short of a
// server error: not with the network down, the proxy it goes through, or
// Spotify's own servers failing, as its 502s for every request a while.
func Reachable() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodHead, spclientURL, nil)
	res, err := Client.Do(req)
	if err != nil {
		Client.CloseIdleConnections()
		return false
	}
	res.Body.Close()
	return res.StatusCode < 500
}

// CaptureJS runs before open.spotify.com's own scripts and notes the
// identity the web player gets: see ParseIdentity.
//
//go:embed capture.js
var CaptureJS string

// WebPlayerURL is the page that signs the web player in, if it can.
const WebPlayerURL = "https://open.spotify.com/"

// LoginURL is where a listener signs in, coming back to the web player.
const LoginURL = "https://accounts.spotify.com/login?continue=https%3A%2F%2Fopen.spotify.com%2F"

// Identity is who the requests go as: the web player's access token and
// client token.
type Identity struct {
	Token       string
	ClientToken string
	Expires     time.Time
	Anonymous   bool
	Full        bool
}

// ParseIdentity reads what CaptureJS noted (window.__vinyl, as JSON). It
// returns false until the web player has a token.
func ParseIdentity(s string) (Identity, bool) {
	var v struct {
		Token *struct {
			AccessToken string `json:"accessToken"`
			Expires     int64  `json:"accessTokenExpirationTimestampMs"`
			Anonymous   bool   `json:"isAnonymous"`
		} `json:"token"`
		ClientToken string `json:"clientToken"`
		Bearer      string `json:"bearer"`
	}
	if json.Unmarshal([]byte(s), &v) != nil {
		return Identity{}, false
	}
	id := Identity{ClientToken: v.ClientToken, Full: true}
	switch {
	case v.Token != nil && v.Token.AccessToken != "":
		id.Token, id.Anonymous = v.Token.AccessToken, v.Token.Anonymous
		if v.Token.Expires > 0 {
			id.Expires = time.UnixMilli(v.Token.Expires)
		} else {
			id.Expires = time.Now().Add(45 * time.Minute)
		}
	case v.Bearer != "":
		// Seen on a request only: its lifetime unknown, an hour at most.
		id.Token, id.Expires = v.Bearer, time.Now().Add(45*time.Minute)
	default:
		return Identity{}, false
	}
	return id, true
}

// ErrSignedOut is what requests fail with while nobody is signed in.
var ErrSignedOut = errors.New("spotify: signed out")

// ErrNotFound is what a request for something Spotify doesn't have fails with.
var ErrNotFound = errors.New("spotify: not found")

// Throttled reports a rate limit. Provider is empty for Spotify.
type Throttled struct {
	Wait     time.Duration // zero when Retry-After is absent
	Provider string
}

func (e *Throttled) Error() string {
	provider := e.Provider
	if provider == "" {
		provider = "spotify"
	}
	return fmt.Sprintf("%s: too many requests, again in %v", provider, e.Wait)
}

// RetryAfter reads how long a response asks to wait before asking again:
// its Retry-After, in seconds or as a date. It is 0 if it does not say.
func RetryAfter(h http.Header) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if n, err := strconv.Atoi(v); err == nil {
		return max(time.Duration(n)*time.Second, 0)
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(time.Until(t), 0)
	}
	return 0
}

type renewCall struct {
	done chan struct{}
	full bool
	id   Identity
	err  error
}

var (
	idMu     sync.Mutex
	current  Identity
	idEpoch  uint64
	renewing *renewCall
	// Renew, set by the app, gets a fresh identity from the web player,
	// blocking until it has one.
	Renew func() (Identity, error)
	// RenewFull, set by the app, gets a full-scope identity through the
	// web player view when a cookie-only renewal lacks permissions (e.g.
	// fetchLibraryTracks).
	RenewFull func() (Identity, error)
	// held is a token a renewal handed back with no more than renewAhead
	// of it left. /api/token answers with the token it gave until that one
	// runs out, so asking again sooner gets the same one again: it is used
	// until just before it ends instead, where every request would renew it
	// (thirty renewals, ninety requests, in the last two minutes of one).
	held string

	// guest is the identity of nobody: what browsing goes as while nobody
	// is signed in. It is kept apart from current, so that signing in
	// replaces it rather than having to tell one anonymous token from
	// another.
	guest      Identity
	guestMu    sync.Mutex
	guestEpoch uint64
	guestGoing *renewCall
	// RenewGuest, set by the app if it wants browsing to work signed out,
	// gets an anonymous identity, blocking until it has one.
	RenewGuest func() (Identity, error)
)

// Guests says whether browsing works with nobody signed in: the app set
// RenewGuest.
func Guests() bool { return RenewGuest != nil }

// guestIdentity returns the identity of nobody, asking for one first if the
// one kept has run out.
func guestIdentity() (Identity, error) {
	guestMu.Lock()
	if g := guest; g.Token != "" && time.Until(g.Expires) > 2*time.Minute {
		guestMu.Unlock()
		return g, nil
	}
	if RenewGuest == nil {
		g := guest
		guestMu.Unlock()
		return g, ErrSignedOut
	}
	// One ask at a time; whoever else asks waits for it.
	call := guestGoing
	if call == nil {
		call = &renewCall{done: make(chan struct{})}
		guestGoing = call
		startEpoch := guestEpoch
		renewFn := RenewGuest
		go func() {
			next, err := renewFn()
			guestMu.Lock()
			if guestEpoch != startEpoch {
				call.id, call.err = Identity{}, ErrSignedOut
			} else {
				if err == nil {
					guest = next
				}
				call.id, call.err = next, err
			}
			if guestGoing == call {
				guestGoing = nil
			}
			guestMu.Unlock()
			close(call.done)
		}()
	}
	guestMu.Unlock()
	<-call.done
	if call.err != nil {
		return Identity{}, call.err
	}
	if call.id.Token == "" {
		return call.id, ErrSignedOut
	}
	return call.id, nil
}

// SignOut forgets who was signed in and what browsing went as.
func SignOut() {
	idMu.Lock()
	idEpoch++
	current, held = Identity{}, ""
	renewing = nil
	idMu.Unlock()
	guestMu.Lock()
	guestEpoch++
	guest = Identity{}
	guestMu.Unlock()
}

// SetIdentity makes id the one requests go as.
func SetIdentity(id Identity) {
	id = withClientToken(id)
	idMu.Lock()
	idEpoch++
	current, held = id, ""
	idMu.Unlock()
}

// CurrentIdentity returns the identity requests go as, renewed first if it
// is about to run out.
func CurrentIdentity() (Identity, error) { return identity(false) }

// CachedIdentity returns the latest in-memory signed-in identity without
// triggering a renewal, so shutdown/sign-out cleanup never blocks or deadlocks
// waiting on the UI thread.
func CachedIdentity() Identity {
	idMu.Lock()
	id := current
	idMu.Unlock()
	if id.Anonymous {
		return Identity{}
	}
	return id
}

// RenewedIdentity renews the identity now, as the service turned the
// current one down, and returns it.
func RenewedIdentity() (Identity, error) { return identity(true) }

// renewAhead is how long before its end an identity is renewed; heldUntil
// how long before it a token renewal handed back again is (see held).
const (
	renewAhead = 2 * time.Minute
	heldUntil  = 5 * time.Second
)

// identity returns a usable identity: the current one, unless it runs out
// within renewAhead or stale says the service turned it down.
func identity(stale bool) (Identity, error) {
	idMu.Lock()
	id := current
	left := time.Until(id.Expires)
	fresh := id.Token != "" && !id.Anonymous && (left > renewAhead || id.Token == held && left > heldUntil)
	if fresh && !stale {
		idMu.Unlock()
		return id, nil
	}
	return renewIdentityWith(Renew, false)
}

// renewFullIdentity obtains a full-scope identity via RenewFull (e.g. the
// hidden web player view) when the current token lacks permissions.
func renewFullIdentity() (Identity, error) {
	idMu.Lock()
	id := current
	left := time.Until(id.Expires)
	if id.Full && id.Token != "" && !id.Anonymous && left > renewAhead {
		idMu.Unlock()
		return id, nil
	}
	return renewIdentityWith(RenewFull, true)
}

// renewIdentityWith runs renewFn under idMu (already held), coalescing
// concurrent calls.
func renewIdentityWith(renewFn func() (Identity, error), markFull bool) (Identity, error) {
	for markFull && renewing != nil && !renewing.full {
		wait := renewing.done
		idMu.Unlock()
		<-wait
		idMu.Lock()
		if id := current; id.Full && id.Token != "" && !id.Anonymous && time.Until(id.Expires) > renewAhead {
			idMu.Unlock()
			return id, nil
		}
	}
	id := current
	if renewFn == nil {
		idMu.Unlock()
		if id.Token == "" || id.Anonymous {
			return id, ErrSignedOut
		}
		return id, nil
	}
	// One renewal at a time; whoever else asks waits for it.
	call := renewing
	if call == nil {
		call = &renewCall{done: make(chan struct{}), full: markFull}
		renewing = call
		startEpoch := idEpoch
		go func() {
			next, err := renewFn()
			next = withClientToken(next)
			if err == nil && markFull {
				next.Full = true
			}
			idMu.Lock()
			if idEpoch != startEpoch {
				// SignOut or SetIdentity ran while renewal was in flight:
				// never overwrite the newer state with a stale token.
				if current.Token == "" || current.Anonymous {
					call.id, call.err = Identity{}, ErrSignedOut
				} else {
					call.id, call.err = current, nil
				}
			} else {
				if err == nil {
					current = next
					if time.Until(next.Expires) <= renewAhead {
						held = next.Token
					}
				}
				call.id, call.err = next, err
			}
			if renewing == call {
				renewing = nil
			}
			idMu.Unlock()
			close(call.done)
		}()
	}
	idMu.Unlock()
	<-call.done
	if call.err != nil {
		return Identity{}, call.err
	}
	if call.id.Anonymous || call.id.Token == "" {
		return call.id, ErrSignedOut
	}
	return call.id, nil
}

// do sends the request build makes as the web player, renewing the
// identity once if the service turns it down, and returns the body of a 200.
func do(build func() (*http.Request, error)) ([]byte, error) {
	retryGuest := false
	for attempt := 0; ; attempt++ {
		var id Identity
		var err error
		asGuest := retryGuest
		if retryGuest {
			id, err = guestIdentity()
		} else {
			id, err = identity(attempt > 0)
			if errors.Is(err, ErrSignedOut) {
				// Nobody is signed in: browse as nobody, which is what the web
				// player shows a visitor who has not signed in either. Only the
				// pages that want a listener's own things are left out.
				id, err = guestIdentity()
				asGuest = true
			}
		}
		if err != nil {
			return nil, err
		}
		req, err := build()
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+id.Token)
		if id.ClientToken != "" {
			req.Header.Set("client-token", id.ClientToken)
		}
		req.Header.Set("app-platform", "WebPlayer")
		req.Header.Set("User-Agent", UserAgent)
		req.Header.Set("Accept-Language", "zh-CN")
		res, err := Client.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
		res.Body.Close()
		if err != nil {
			return nil, err
		}
		switch {
		case res.StatusCode == http.StatusOK:
			return body, nil
		case res.StatusCode == http.StatusUnauthorized && attempt == 0:
			if asGuest {
				// The guest ask itself was turned down: forget only this token
				// (not a newer one refreshed concurrently) and retry as guest.
				guestMu.Lock()
				if guest.Token == id.Token {
					guest = Identity{}
				}
				guestMu.Unlock()
				retryGuest = true
			}
			continue
		case res.StatusCode == http.StatusNotFound:
			return nil, ErrNotFound
		case res.StatusCode == http.StatusTooManyRequests:
			return nil, &Throttled{Wait: RetryAfter(res.Header)}
		case res.StatusCode == http.StatusPreconditionFailed:
			// "Invalid query hash": the web player was updated.
			return nil, fmt.Errorf("%w: %s", errStaleQuery, snippet(body))
		}
		return nil, fmt.Errorf("spotify: %s %s: %s", req.URL.Host, res.Status, snippet(body))
	}
}

func snippet(b []byte) string {
	s := strings.Join(strings.Fields(string(b)), " ")
	if len(s) > 160 {
		s = s[:160] + "…"
	}
	return s
}

// ops are the web player's persisted GraphQL queries, by name: the hash
// stands for the query, which Spotify's servers hold.
//
// They are those of web-player.f954508a.js (2026-10-26): when the service
// no longer knows one, refreshOps reads the web player's scripts again.
var ops = map[string]string{
	"profileAttributes":                  "08ffb4730af3746e04a8301396f20875dbbce10c75243803091a9274eacc8ac0",
	"home":                               "5fb7da7a03ee2776c0670856609cb85a189a3cecc36cc160b91cde79063b9cf1",
	"homeSection":                        "5fb7da7a03ee2776c0670856609cb85a189a3cecc36cc160b91cde79063b9cf1",
	"browsePage":                         "f5c4e6d668f5716464a231c1cc8b22c1cbf6ad68b09929fd7de813a30581298b",
	"fetchPlaylist":                      "21ea11a6ac75a5f3e01fd365d29c18e0a4a8b7dc09f89bbb5d73910190c6acaf",
	"getAlbum":                           "0b6ce3511e1b02e4a40fa95440f992acbe85080eb308af9194322d708fc1914f",
	"searchTracks":                       "b02683192a98dde7966b5e6655a79eeb62713eab703eda9902c932818dd52751",
	"libraryV3":                          "390c78e5b951029bad359785e69b07b536a509c581cbcd0aded5e5067f187455",
	"fetchLibraryTracks":                 "087278b20b743578a6262c2b0b4bcd20d879c503cc359a2285baf083ef944240",
	"addToLibrary":                       "896ebcb47815681340860d121cb5d494e157e2a78d3950385cd54e0393c67148",
	"removeFromLibrary":                  "896ebcb47815681340860d121cb5d494e157e2a78d3950385cd54e0393c67148",
	"queryArtistOverview":                "1ac33ddab5d39a3a9c27802774e6d78b9405cc188c6f75aed007df2a32737c72",
	"queryArtistDiscographyAlbums":       "5e07d323febb57b4a56a42abbf781490e58764aa45feb6e3dc0591564fc56599",
	"queryArtistDiscographySingles":      "5e07d323febb57b4a56a42abbf781490e58764aa45feb6e3dc0591564fc56599",
	"queryArtistDiscographyCompilations": "5e07d323febb57b4a56a42abbf781490e58764aa45feb6e3dc0591564fc56599",
	"searchArtists":                      "7bf95d754fdbe32c8b161fbbe54d1ae50974900df4dce4c8f1afcbcad153224d",
	"addToPlaylist":                      "b907ad6b088d5bf7680fa81198996d58398c2d55dfcdf59fcc959e0be98a418a",
	"removeFromPlaylist":                 "b907ad6b088d5bf7680fa81198996d58398c2d55dfcdf59fcc959e0be98a418a",
	"fetchEntitiesForRecentlyPlayed":     "cf5d2e94ffd82788470788ae1f6090cc3e9e774fb8fd383580634c6e6f50f7be",
	"searchAlbums":                       "202cb3305e31e5a0767ba7925f28bd728cf8f8b0217e6da43909056071cd70e9",
	"searchPlaylists":                    "d520014e748f9ea44f7707d8df1819867ac1205e8b7f3e28f22fe5fc858921b1",
	"getTrack":                           "fe16b8083eec2305854db612ca75589bcb71e009dc7a4d014f29bd534a4c01f5",
	"decorateContextTracks":              "383de00240775c39a6afe0b1055dc562b2a3930894201f9762f3fc32a74971c7",
	"internalLinkRecommenderTrack":       "642923b2e705fceb9984697c1620fecd42615fd8b116b8a9faf2786b389d3e4a",
	"queryTrackCreditsGroupedModal":      "f135fb9be58a72d041ab5d214d817021a272405d883860468e2627afb01a3ca9",
	"browseAll":                          "dbd8b55e09a58afc52eab438bc228ba28fd72ac2f2148c6c26354980e4579001",
	"queryShowMetadataV2":                "b475447846f37cc426add800b995a7859c169c53c72b62de6338c0c40a5dacea",
	"queryPodcastEpisodes":               "3539d746cf882f3909660de40b4ef472b3f5893a0761d617c282541de5d412c5",
	"searchPodcasts":                     "0195d9f61b43606d490bca64c3456e3593528cea6cc05c7e822c7c42beed0f4e",
}

var errNotAuthorized = errors.New("spotify: user is not authorized")

// query runs the web player's GraphQL operation op with vars, decoding its
// data into out: again, once, if the service no longer knew the query, and
// the web player's scripts say another hash.
func query(op string, vars map[string]any, out any) error {
	h := opHash(op)
	err := queryAs(op, h, vars, out)
	if errors.Is(err, errStaleQuery) && refreshOps(op, h) {
		err = queryAs(op, opHash(op), vars, out)
	}
	if op == "fetchLibraryTracks" && errors.Is(err, errNotAuthorized) && RenewFull != nil {
		idMu.Lock()
		alreadyFull := current.Full
		idMu.Unlock()
		if !alreadyFull {
			if _, rerr := renewFullIdentity(); rerr == nil {
				err = queryAs(op, opHash(op), vars, out)
			}
		}
	}
	return err
}

// queryAs runs op, its hash h.
func queryAs(op, h string, vars map[string]any, out any) error {
	body, err := json.Marshal(map[string]any{
		"variables":     vars,
		"operationName": op,
		"extensions":    map[string]any{"persistedQuery": map[string]any{"version": 1, "sha256Hash": h}},
	})
	if err != nil {
		return err
	}
	raw, err := do(func() (*http.Request, error) {
		req, err := http.NewRequest(http.MethodPost, pathfinderURL, bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json;charset=UTF-8")
			req.Header.Set("Accept", "application/json")
		}
		return req, err
	})
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	var res struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	if len(res.Errors) > 0 {
		for _, e := range res.Errors {
			if strings.Contains(e.Message, "PersistedQueryNotFound") {
				return fmt.Errorf("%s: %w", op, errStaleQuery)
			}
		}
		if len(res.Data) == 0 || string(res.Data) == "null" {
			if op == "fetchLibraryTracks" {
				for _, e := range res.Errors {
					if strings.Contains(strings.ToLower(e.Message), "not authorized") {
						return fmt.Errorf("%s: %w", op, errNotAuthorized)
					}
				}
			}
			return fmt.Errorf("%s: %s", op, res.Errors[0].Message)
		}
	}
	if err := json.Unmarshal(res.Data, out); err != nil {
		return err
	}
	if op == "fetchLibraryTracks" && len(res.Errors) > 0 {
		log.Printf("spotify: %s errors (data=%s): %s", op, snippet(res.Data), res.Errors[0].Message)
		for _, e := range res.Errors {
			if strings.Contains(strings.ToLower(e.Message), "not authorized") {
				return fmt.Errorf("%s: %w", op, errNotAuthorized)
			}
		}
	}
	return nil
}

// spGet gets path from spclient, as the web player does.
func spGet(path, accept string) ([]byte, error) {
	return do(func() (*http.Request, error) {
		req, err := http.NewRequest(http.MethodGet, spclientURL+path, nil)
		if err == nil && accept != "" {
			req.Header.Set("Accept", accept)
		}
		return req, err
	})
}

// Fetch returns what is at url, as a cover the image CDN serves.
func Fetch(url string) ([]byte, error) {
	if strings.HasPrefix(url, "file:") {
		return ReadLocalURL(url)
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	res, err := Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 20<<20))
}
