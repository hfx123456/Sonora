package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// Switching between Spotify, NetEase, and QQ Music tabs on the Daily Recommendations page lazy-loads, caches, and refreshes each source.
func TestDailySourceTabsLazyLoadCacheAndRefresh(t *testing.T) {
	a := newTestApp()
	a.daily = []spotify.Track{{ID: "sp1", Name: "Spotify Daily Song", Duration: 200000}}
	a.route = route{page: pageDaily}

	prevNE := fetchNetEaseDaily
	prevQQ := fetchQQDaily
	prevPost := searchPost
	defer func() {
		fetchNetEaseDaily = prevNE
		fetchQQDaily = prevQQ
		searchPost = prevPost
	}()

	var (
		mu       sync.Mutex
		neCalls  int
		qqCalls  int
		queued   []func()
		postDone = make(chan struct{}, 8)
	)
	searchPost = func(_ *app, fn func()) {
		mu.Lock()
		queued = append(queued, fn)
		mu.Unlock()
		postDone <- struct{}{}
	}
	drain := func() {
		t.Helper()
		select {
		case <-postDone:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for daily recommend callback")
		}
		mu.Lock()
		fns := queued
		queued = nil
		mu.Unlock()
		for _, fn := range fns {
			fn()
		}
	}

	fetchNetEaseDaily = func(ctx context.Context, cookie string) ([]spotify.Track, error) {
		mu.Lock()
		neCalls++
		mu.Unlock()
		return []spotify.Track{{ID: "netease:100", Name: "NetEase Daily Hit", Duration: 210000}}, nil
	}
	fetchQQDaily = func(ctx context.Context, cookie string) ([]spotify.Track, error) {
		mu.Lock()
		qqCalls++
		n := qqCalls
		mu.Unlock()
		if n == 1 {
			return []spotify.Track{{ID: "qq:001", Name: "QQ Daily Hit", Duration: 220000}}, nil
		}
		return []spotify.Track{{ID: "qq:002", Name: "QQ Refreshed Hit", Duration: 230000}}, nil
	}

	tt := ui.NewTester(a.dailyPage, 1100, 800)
	tt.Frame()
	if _, ok := tt.Find("Spotify Daily Song"); !ok {
		t.Fatal("expected Spotify Daily Song on initial Spotify daily tab")
	}
	if neCalls != 0 || qqCalls != 0 {
		t.Fatalf("expected lazy load before switching tabs, got ne=%d qq=%d", neCalls, qqCalls)
	}

	// Switch to NetEase tab.
	if err := tt.Click("网易云"); err != nil {
		t.Fatalf("click 网易云 tab: %v", err)
	}
	drain()
	tt.Frame()
	if neCalls != 1 {
		t.Fatalf("expected 1 NetEase daily call, got %d", neCalls)
	}
	if _, ok := tt.Find("NetEase Daily Hit"); !ok {
		t.Fatal("expected NetEase Daily Hit after switching to NetEase tab")
	}

	// Switch to QQ Music tab.
	if err := tt.Click("QQ 音乐"); err != nil {
		t.Fatalf("click QQ 音乐 tab: %v", err)
	}
	drain()
	tt.Frame()
	if qqCalls != 1 {
		t.Fatalf("expected 1 QQ daily call, got %d", qqCalls)
	}
	if _, ok := tt.Find("QQ Daily Hit"); !ok {
		t.Fatal("expected QQ Daily Hit after switching to QQ tab")
	}

	// Clicking "换一批" refreshes QQ recommendations.
	if err := tt.Click("换一批"); err != nil {
		t.Fatalf("click 换一批: %v", err)
	}
	drain()
	tt.Frame()
	if qqCalls != 2 {
		t.Fatalf("expected 2 QQ daily calls after refresh, got %d", qqCalls)
	}
	if _, ok := tt.Find("QQ Refreshed Hit"); !ok {
		t.Fatal("expected QQ Refreshed Hit after clicking 换一批")
	}

	// Switching back to NetEase uses cached tracks without re-fetching.
	if err := tt.Click("网易云"); err != nil {
		t.Fatalf("click 网易云 tab again: %v", err)
	}
	tt.Frame()
	if neCalls != 1 {
		t.Fatalf("expected cached NetEase daily results, got %d calls", neCalls)
	}
}
