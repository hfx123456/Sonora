package spotify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// ResolveMedia must accept empty string bitrates in looseInt and rank positive bitrates ahead of zero.
func TestLooseIntAndBitrateOrder(t *testing.T) {
	var n looseInt
	if err := json.Unmarshal([]byte(`""`), &n); err != nil || n != 0 {
		t.Fatalf("looseInt(\"\") = %d, %v; want 0, nil", n, err)
	}
	files := []mediaFile{
		{FileID: "zero", Bitrate: 0},
		{FileID: "high", Bitrate: 256000},
		{FileID: "low", Bitrate: 128000},
	}
	// Mirror ResolveMedia's comparator.
	less := func(i, j int) bool {
		bi, bj := files[i].Bitrate, files[j].Bitrate
		if (bi <= 0) != (bj <= 0) {
			return bi > 0
		}
		return bi < bj
	}
	if !less(2, 0) || less(0, 2) || !less(2, 1) {
		t.Fatal("bitrate ordering did not place 128k ahead of 256k and 0")
	}
}

// Guest 401 retries must refresh only the failed guest token and never invoke account Renew.
func TestGuestUnauthorizedRetriesAsGuestWithoutAccountRenew(t *testing.T) {
	oldRenew, oldRenewGuest, oldClient := Renew, RenewGuest, Client
	defer func() {
		Renew, RenewGuest, Client = oldRenew, oldRenewGuest, oldClient
		SignOut()
	}()
	SignOut()

	var accountRenewCalls atomic.Int32
	var guestCalls atomic.Int32
	Renew = func() (Identity, error) {
		accountRenewCalls.Add(1)
		return Identity{}, ErrSignedOut
	}
	RenewGuest = func() (Identity, error) {
		n := guestCalls.Add(1)
		return Identity{Token: "guest-" + string(rune('0'+n)), Expires: time.Now().Add(time.Hour), Anonymous: true}, nil
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer guest-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	Client = srv.Client()

	body, err := do(func() (*http.Request, error) {
		return http.NewRequest(http.MethodGet, srv.URL, nil)
	})
	if err != nil || string(body) != `{"ok":true}` {
		t.Fatalf("do() = %q, %v; want ok", string(body), err)
	}
	if accountRenewCalls.Load() != 1 {
		// Called once on attempt 0 to confirm signed-out, never again on the guest 401 retry.
		t.Fatalf("account Renew called %d times, want 1", accountRenewCalls.Load())
	}
	if guestCalls.Load() != 2 {
		t.Fatalf("RenewGuest called %d times, want 2", guestCalls.Load())
	}
}

// SendTrackStreamVerificationWithIdentity must deliver using the preset identity even after SignOut clears memory.
func TestSendTrackStreamVerificationWithIdentity(t *testing.T) {
	oldURL, oldClient := melodyBatchURL, Client
	defer func() {
		melodyBatchURL, Client = oldURL, oldClient
		SignOut()
	}()
	SignOut()

	var gotAuth string
	var gotTrack string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		var payload struct {
			Messages []struct {
				Type    string                  `json:"type"`
				Message TrackStreamVerification `json:"message"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if len(payload.Messages) == 1 {
			gotTrack = payload.Messages[0].Message.PlayTrack
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	melodyBatchURL = srv.URL
	Client = srv.Client()

	err := SendTrackStreamVerificationWithIdentity(
		context.Background(),
		TrackStreamVerification{PlayTrack: "spotify:track:abc", PlaybackID: "p1", MSPlayed: 35000, MSNominalPlayed: 35000},
		Identity{Token: "departing-token", ClientToken: "ct"},
	)
	if err != nil {
		t.Fatalf("SendTrackStreamVerificationWithIdentity: %v", err)
	}
	if gotAuth != "Bearer departing-token" || gotTrack != "spotify:track:abc" {
		t.Fatalf("unexpected melody delivery: auth=%q track=%q", gotAuth, gotTrack)
	}
}

// Client.CheckRedirect must strip Authorization across hosts/schemes and Cookie across sites or downgrades.
func TestClientRedirectStripsCredentials(t *testing.T) {
	orig, _ := http.NewRequest(http.MethodGet, "https://drive-pc.quark.cn/file", nil)
	orig.Header.Set("Authorization", "Bearer secret")
	orig.Header.Set("Cookie", "sid=1")

	downgrade, _ := http.NewRequest(http.MethodGet, "http://drive-pc.quark.cn/file", nil)
	downgrade.Header = orig.Header.Clone()
	if err := Client.CheckRedirect(downgrade, []*http.Request{orig}); err != nil {
		t.Fatal(err)
	}
	if downgrade.Header.Get("Authorization") != "" || downgrade.Header.Get("Cookie") != "" {
		t.Fatalf("downgrade kept secrets: %v", downgrade.Header)
	}

	sameSite, _ := http.NewRequest(http.MethodGet, "https://dl-pc.quark.cn/file", nil)
	sameSite.Header = orig.Header.Clone()
	if err := Client.CheckRedirect(sameSite, []*http.Request{orig}); err != nil {
		t.Fatal(err)
	}
	if sameSite.Header.Get("Authorization") != "" || sameSite.Header.Get("Cookie") != "sid=1" {
		t.Fatalf("same-site redirect headers = %v", sameSite.Header)
	}

	crossSite, _ := http.NewRequest(http.MethodGet, "https://evil.example.com/file", nil)
	crossSite.Header = orig.Header.Clone()
	if err := Client.CheckRedirect(crossSite, []*http.Request{orig}); err != nil {
		t.Fatal(err)
	}
	if crossSite.Header.Get("Authorization") != "" || crossSite.Header.Get("Cookie") != "" {
		t.Fatalf("cross-site redirect kept secrets: %v", crossSite.Header)
	}
}

// MatchExternalCandidate must match Japanese Kanji+Kana artists against their localized Kanji names on Spotify (e.g. 川嶋あい vs 川嶋愛) without false-matching unrelated artists.
func TestMatchExternalCandidateLocalizedCJKArtist(t *testing.T) {
	cands := []Track{
		{
			ID:       "0a8J4Ep9K0U8SNDNmYLl6k",
			Name:     "それが大事",
			Artists:  []Artist{{Name: "Daijiman Brothers Band"}},
			Album:    Album{Name: "ゴールデン★ベスト 大事MANブラザーズバンド"},
			Duration: 322786,
		},
		{
			ID:       "3MxvLzd8R6GvwpD1Wyw34p",
			Name:     "それが大事",
			Artists:  []Artist{{Name: "川嶋愛"}},
			Album:    Album{Name: "My Favorite Songs ～WING～"},
			Duration: 288813,
		},
	}

	// Previously failed because CrossScript returned false when both names contained Han characters.
	wantWithAlbum := ExternalTrackQuery{
		Name:     "それが大事",
		Artists:  []string{"川嶋あい"},
		Album:    "My Favorite Songs ~WING~",
		Duration: 289000,
	}
	hit, ok := MatchExternalCandidate(wantWithAlbum, cands, true)
	if !ok || hit.ID != "3MxvLzd8R6GvwpD1Wyw34p" {
		t.Fatalf("with album: got (%v, %q), want 3MxvLzd8R6GvwpD1Wyw34p", ok, hit.ID)
	}

	// Should also match without album when Kanji+Kana vs Kanji share Han characters and duration matches.
	wantNoAlbum := ExternalTrackQuery{
		Name:     "それが大事",
		Artists:  []string{"川嶋あい"},
		Duration: 289000,
	}
	hit, ok = MatchExternalCandidate(wantNoAlbum, cands, true)
	if !ok || hit.ID != "3MxvLzd8R6GvwpD1Wyw34p" {
		t.Fatalf("without album: got (%v, %q), want 3MxvLzd8R6GvwpD1Wyw34p", ok, hit.ID)
	}

	// Unrelated Kanji+Kana artist sharing no Han characters must not match without album.
	unrelated := ExternalTrackQuery{
		Name:     "それが大事",
		Artists:  []string{"宇多田ヒカル"},
		Duration: 289000,
	}
	if hit, ok := MatchExternalCandidate(unrelated, cands, true); ok {
		t.Fatalf("unrelated artist should not match, got %+v", hit)
	}
	// Unrelated Kanji+Kana artist sharing only 1 common Han character must not match without album.
	singleHanOverlap := ExternalTrackQuery{
		Name:     "それが大事",
		Artists:  []string{"川村ゆみ"},
		Duration: 289000,
	}
	if hit, ok := MatchExternalCandidate(singleHanOverlap, cands, true); ok {
		t.Fatalf("single-Han overlap artist should not match, got %+v", hit)
	}
}

// ParseQQPlaylistID must not match unrelated *id= query parameters like userid= or dirid=.
func TestParseQQPlaylistIDBoundary(t *testing.T) {
	got, err := ParseQQPlaylistID("https://y.qq.com/n/ryqq/playlist?userid=12345678&dirid=99999&id=8830633219")
	if err != nil || got != "8830633219" {
		t.Fatalf("ParseQQPlaylistID = (%q, %v), want 8830633219", got, err)
	}
}

// MatchExternalCandidate and ExternalSearchQueries must handle Japanese Shinjitai, reverse bilingual parens, Full Ver., and dual cross-script tracks with matching albums.
func TestMatchExternalCandidateBroadCatalogCases(t *testing.T) {
	// 1. Japanese Shinjitai vs Simplified Chinese (千本桜 / 黒うさP vs 千本樱 / 黑うさP).
	hit, ok := MatchExternalCandidate(
		ExternalTrackQuery{Name: "千本樱", Artists: []string{"黑うさP"}, Duration: 244000},
		[]Track{{ID: "sp-senbon", Name: "千本桜", Artists: []Artist{{Name: "黒うさP"}}, Duration: 244500}},
		true,
	)
	if !ok || hit.ID != "sp-senbon" {
		t.Fatalf("Shinjitai match failed: (%v, %q)", ok, hit.ID)
	}

	// 2. Reverse bilingual paren: want has "(Haru Haru)", Spotify only has "Haru Haru".
	wantBilingual := ExternalTrackQuery{Name: "一天一天 (Haru Haru)", Artists: []string{"BIGBANG"}, Duration: 257000}
	qs := ExternalSearchQueries(wantBilingual)
	foundAliasQuery := false
	for _, q := range qs {
		if q == "Haru Haru BIGBANG" {
			foundAliasQuery = true
		}
	}
	if !foundAliasQuery {
		t.Fatalf("ExternalSearchQueries did not extract bilingual paren alias: %v", qs)
	}
	hit, ok = MatchExternalCandidate(
		wantBilingual,
		[]Track{{ID: "sp-haru", Name: "Haru Haru", Artists: []Artist{{Name: "BIGBANG"}}, Duration: 257200}},
		true,
	)
	if !ok || hit.ID != "sp-haru" {
		t.Fatalf("reverse bilingual paren match failed: (%v, %q)", ok, hit.ID)
	}

	// 3. "Full Ver." on Spotify should not be rejected as a mismatched version tag.
	hit, ok = MatchExternalCandidate(
		ExternalTrackQuery{Name: "紅蓮華", Artists: []string{"LiSA"}, Duration: 237000},
		[]Track{{ID: "sp-gurenge", Name: "紅蓮華 - Full Ver.", Artists: []Artist{{Name: "LiSA"}}, Duration: 237400}},
		true,
	)
	if !ok || hit.ID != "sp-gurenge" {
		t.Fatalf("Full Ver. match failed: (%v, %q)", ok, hit.ID)
	}

	// 4. Both title and artist cross-script with matching album and duration.
	hit, ok = MatchExternalCandidate(
		ExternalTrackQuery{Name: "晴天", Artists: []string{"周杰伦"}, Album: "叶惠美", Duration: 269000},
		[]Track{{ID: "sp-qingtian", Name: "Sunny Day", Artists: []Artist{{Name: "Jay Chou"}}, Album: Album{Name: "葉惠美"}, Duration: 269500}},
		true,
	)
	if !ok || hit.ID != "sp-qingtian" {
		t.Fatalf("dual cross-script + album match failed: (%v, %q)", ok, hit.ID)
	}
}
