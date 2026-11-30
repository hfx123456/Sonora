package player

import (
	"slices"
	"testing"
	"time"

	"vinyl/internal/spotify"
)

// played returns the IDs of p's queue in the order it plays them.
func played(p *Player) []string {
	order, _ := p.PlayOrder()
	ids := make([]string, len(order))
	for i, k := range order {
		ids[i] = p.Queue()[k].ID
	}
	return ids
}

// A song to play next goes right after the one playing, a queued one moved
// there; the one playing stays where it is.
func TestPlayNext(t *testing.T) {
	p := New(func(func()) {})
	p.Cue([]spotify.Track{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"}})
	p.at, p.track = 1, &p.queue[1]
	p.PlayNext(spotify.Track{ID: "9"})
	if got := played(p); !slices.Equal(got, []string{"1", "2", "9", "3", "4"}) {
		t.Fatalf("after a new song: %v", got)
	}
	p.PlayNext(spotify.Track{ID: "1"})
	if got := played(p); !slices.Equal(got, []string{"2", "1", "9", "3", "4"}) || p.Current().ID != "2" {
		t.Fatalf("after one played before: %v, playing %s", got, p.Current().ID)
	}
	p.PlayNext(spotify.Track{ID: "4"})
	p.PlayNext(spotify.Track{ID: "2"})
	if got := played(p); !slices.Equal(got, []string{"2", "4", "1", "9", "3"}) || len(p.Queue()) != 5 {
		t.Fatalf("after one later and the one playing: %v, queue of %d", got, len(p.Queue()))
	}
}

// A song added to the queue plays last, and only once.
func TestAddToQueue(t *testing.T) {
	p := New(func(func()) {})
	p.Cue([]spotify.Track{{ID: "1"}, {ID: "2"}})
	if !p.AddToQueue(spotify.Track{ID: "9"}) || p.AddToQueue(spotify.Track{ID: "2"}) {
		t.Fatal("added a queued song, or not a new one")
	}
	if got := played(p); !slices.Equal(got, []string{"1", "2", "9"}) {
		t.Fatalf("queue %v", got)
	}
}

// An episode's audio is asked for by its own URI, not a track's.
func TestEpisodeResolvesByItsURI(t *testing.T) {
	got := make(chan string, 1)
	real := resolve
	resolve = func(uri string) (*spotify.Media, error) { got <- uri; return nil, spotify.ErrNotFound }
	defer func() { resolve = real }()
	p := New(func(func()) {})
	p.PlayQueue([]spotify.Track{{ID: "e1", Episode: true}}, 0)
	select {
	case uri := <-got:
		if uri != "spotify:episode:e1" {
			t.Errorf("asked for %s", uri)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not asked")
	}
}

// Smart Shuffle interleaves recommended songs ahead of playback and removes unplayed ones when turned off.
func TestSmartShuffleInterleavesAndRemovesRecommendations(t *testing.T) {
	p := New(func(fn func()) { fn() })
	p.SmartFeed = func(seed spotify.Track, got func([]spotify.Track)) {
		got([]spotify.Track{{ID: "rec1", Name: "Rec 1", Duration: 180000}, {ID: "rec2", Name: "Rec 2", Duration: 180000}})
	}
	p.Cue([]spotify.Track{
		{ID: "1", Name: "One", Duration: 180000},
		{ID: "2", Name: "Two", Duration: 180000},
		{ID: "3", Name: "Three", Duration: 180000},
	})
	p.at, p.track = 0, &p.queue[0]

	if mode := p.CycleShuffle(); mode != ShuffleOn || !p.Shuffle() || p.SmartShuffle() {
		t.Fatalf("first cycle: mode=%v shuffle=%v smart=%v", mode, p.Shuffle(), p.SmartShuffle())
	}
	if mode := p.CycleShuffle(); mode != ShuffleSmart || !p.Shuffle() || !p.SmartShuffle() {
		t.Fatalf("second cycle: mode=%v shuffle=%v smart=%v", mode, p.Shuffle(), p.SmartShuffle())
	}
	if !p.IsSmartTrack("rec1") || !p.IsSmartTrack("rec2") {
		t.Fatalf("smart recommendations were not injected: %v", played(p))
	}
	if len(p.Queue()) != 5 {
		t.Fatalf("expected 5 tracks with recommendations, got %d", len(p.Queue()))
	}

	if mode := p.CycleShuffle(); mode != ShuffleOff || p.Shuffle() || p.SmartShuffle() {
		t.Fatalf("third cycle: mode=%v shuffle=%v smart=%v", mode, p.Shuffle(), p.SmartShuffle())
	}
	if got := played(p); !slices.Equal(got, []string{"1", "2", "3"}) {
		t.Fatalf("turning off smart shuffle did not clean up recommendations: %v", got)
	}
}

func TestShuffleSkipsDuplicateSongsAcrossSources(t *testing.T) {
	p := New(func(fn func()) { fn() })
	p.Cue([]spotify.Track{
		{ID: "sp-start", Name: "开场曲", Artists: []spotify.Artist{{Name: "歌手A"}}},
		{ID: "netease:100", Name: "说好不哭", Artists: []spotify.Artist{{Name: "周杰伦"}}},
		{ID: "local:100", Name: "说好不哭", Artists: []spotify.Artist{{Name: "周杰伦"}}, LocalPath: "a.flac"},
		{ID: "sp-cry", Name: "說好不哭", Artists: []spotify.Artist{{Name: "周杰倫"}}},
		{ID: "netease:200", Name: "稻香", Artists: []spotify.Artist{{Name: "周杰伦"}}},
		{ID: "local:200", Name: "稻香", Artists: []spotify.Artist{{Name: "周杰伦"}}, LocalPath: "b.flac"},
	})
	p.at, p.track = 0, &p.queue[0]

	p.ToggleShuffle()
	got := played(p)
	if len(got) != 3 {
		t.Fatalf("shuffled queue should skip duplicates, got %v", got)
	}
	// Spotify wins over local & NetEase; local wins over NetEase.
	if !slices.Contains(got, "sp-cry") || !slices.Contains(got, "local:200") {
		t.Fatalf("priority wrong (want sp-cry & local:200), got %v", got)
	}
	// Turning shuffle off restores the full sequential order safely.
	p.ToggleShuffle()
	if got := played(p); len(got) != 6 {
		t.Fatalf("unshuffled queue should restore all tracks, got %v", got)
	}
}

// PlayNext must not panic when shuffle deduplicated a track's queue index out of p.order.
func TestPlayNextAfterShuffleDedup(t *testing.T) {
	p := New(func(fn func()) { fn() })
	dup := spotify.Track{ID: "netease:100", Name: "说好不哭", Artists: []spotify.Artist{{Name: "周杰伦"}}}
	p.Cue([]spotify.Track{
		{ID: "sp-start", Name: "开场曲", Artists: []spotify.Artist{{Name: "歌手A"}}},
		dup,
		{ID: "sp-cry", Name: "說好不哭", Artists: []spotify.Artist{{Name: "周杰倫"}}},
	})
	p.at, p.track = 0, &p.queue[0]
	p.ToggleShuffle()
	// netease:100 was deduplicated out of p.order in favor of sp-cry; PlayNext previously panicked with slices.Delete(p.order, -1, 0).
	p.PlayNext(dup)
	if got := played(p); len(got) < 2 || got[1] != dup.ID {
		t.Fatalf("PlayNext did not place deduplicated track next: %v", got)
	}
}

// AddToQueue must accept a track whose queue index was deduplicated out of p.order by shuffleOrder.
func TestAddToQueueAfterShuffleDedup(t *testing.T) {
	p := New(func(fn func()) { fn() })
	dup := spotify.Track{ID: "netease:100", Name: "说好不哭", Artists: []spotify.Artist{{Name: "周杰伦"}}}
	p.Cue([]spotify.Track{
		{ID: "sp-start", Name: "开场曲", Artists: []spotify.Artist{{Name: "歌手A"}}},
		dup,
		{ID: "sp-cry", Name: "說好不哭", Artists: []spotify.Artist{{Name: "周杰倫"}}},
	})
	p.at, p.track = 0, &p.queue[0]
	p.ToggleShuffle()
	if !p.AddToQueue(dup) {
		t.Fatal("AddToQueue wrongly rejected track deduplicated out of p.order")
	}
	if got := played(p); got[len(got)-1] != dup.ID {
		t.Fatalf("AddToQueue did not append deduplicated track: %v", got)
	}
}

// Turning shuffle off via SetShuffleMode or ConnectOptions after dedup must restore the full queue without leaving p.at out of bounds.
func TestDisableShuffleAfterDedupRestoresFullQueue(t *testing.T) {
	for _, viaConnect := range []bool{false, true} {
		p := New(func(fn func()) { fn() })
		p.Cue([]spotify.Track{
			{ID: "netease:1", Name: "Song A", Artists: []spotify.Artist{{Name: "Art"}}},
			{ID: "netease:2", Name: "Song B", Artists: []spotify.Artist{{Name: "Art"}}},
			{ID: "sp-1", Name: "Song A", Artists: []spotify.Artist{{Name: "Art"}}},
			{ID: "sp-2", Name: "Song B", Artists: []spotify.Artist{{Name: "Art"}}},
			{ID: "sp-3", Name: "Song C", Artists: []spotify.Artist{{Name: "Art"}}},
		})
		p.at, p.track = 4, &p.queue[4]
		p.ToggleShuffle()
		// p.order is now deduplicated to length 3, with cur = 4 at index 0.
		if len(p.order) != 3 {
			t.Fatalf("expected deduplicated order len 3, got %d", len(p.order))
		}
		if viaConnect {
			off := false
			p.ConnectOptions(spotify.ConnectOptions{Shuffle: &off})
		} else {
			p.SetShuffleMode(ShuffleOff)
		}
		if len(p.order) != 5 {
			t.Fatalf("viaConnect=%v: unshuffled order truncated to %d, want 5", viaConnect, len(p.order))
		}
		if p.at != 4 || p.order[p.at] != 4 {
			t.Fatalf("viaConnect=%v: p.at=%d out of sync with current track index 4", viaConnect, p.at)
		}
	}
}

// Restore must accept a saved shuffled session whose deduplicated Order is shorter than Queue.
func TestRestoreDeduplicatedShuffledSession(t *testing.T) {
	p := New(func(fn func()) { fn() })
	p.Cue([]spotify.Track{
		{ID: "sp-start", Name: "开场曲", Artists: []spotify.Artist{{Name: "歌手A"}}},
		{ID: "netease:100", Name: "说好不哭", Artists: []spotify.Artist{{Name: "周杰伦"}}},
		{ID: "sp-cry", Name: "說好不哭", Artists: []spotify.Artist{{Name: "周杰倫"}}},
	})
	p.at, p.track = 0, &p.queue[0]
	p.ToggleShuffle()
	sess, ok := p.Session()
	if !ok {
		t.Fatal("Session() returned false")
	}
	p2 := New(func(fn func()) { fn() })
	p2.Restore(sess)
	if cur := p2.Current(); cur == nil || cur.ID != "sp-start" {
		t.Fatalf("Restore discarded deduplicated shuffled session, got %+v", cur)
	}
	if len(p2.order) != len(sess.Order) {
		t.Fatalf("restored order len=%d, want %d", len(p2.order), len(sess.Order))
	}
	if len(p2.Queue()) != 3 {
		t.Fatalf("restored queue len=%d, want 3", len(p2.Queue()))
	}
}
