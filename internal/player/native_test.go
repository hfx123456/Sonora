package player

import (
	"context"
	"testing"
	"time"

	"vinyl/internal/spotify"
)

// A plain track following protected playback releases the browser, while a rejected file keeps the web fallback.
func TestNativeRouting(t *testing.T) {
	old := openNative
	defer func() { openNative = old }()
	ch := make(chan func(), 4)
	p := New(func(fn func()) { ch <- fn })
	p.TryNative = true
	p.Cue([]spotify.Track{{ID: "song", Duration: 60000}})
	p.media = &spotify.Media{File: "https://example.invalid/song"}
	defer p.CloseWeb()
	released := false
	web := &Web{cmds: make(chan string, 64), vol: make(chan float64, 1), outs: map[int]*webOut{}, stopBrowser: func() { released = true }}
	p.Web = web
	openNative = func(context.Context, *spotify.Media) Output { return nil }
	p.pending = 3 * time.Second
	p.open(p.gen, p.media, nil)
	next(t, ch)
	if !p.Ready() || p.Web != web || released || p.Position() != 3*time.Second {
		t.Fatal("web fallback lost the page or resume position")
	}
	p.stop()
	out := &connectTestOutput{closed: make(chan struct{})}
	openNative = func(context.Context, *spotify.Media) Output { return out }
	p.open(p.gen, p.media, nil)
	next(t, ch)
	if p.out != out || p.Web != nil || !released || p.loading {
		t.Fatal("native playback retained web resources")
	}
}

// A late decoder from a cancelled load must close without replacing the next track.
func TestLateNativeLoad(t *testing.T) {
	old := openNative
	defer func() { openNative = old }()
	ch := make(chan func(), 1)
	p := New(func(fn func()) { ch <- fn })
	p.TryNative = true
	p.media = &spotify.Media{LocalPath: "song.wav"}
	out := &connectTestOutput{closed: make(chan struct{})}
	openNative = func(context.Context, *spotify.Media) Output { return out }
	p.open(p.gen, p.media, nil)
	p.stop()
	next(t, ch)
	if p.out != nil {
		t.Fatal("stale output attached")
	}
	select {
	case <-out.closed:
	default:
		t.Fatal("stale decoder leaked")
	}
}
