package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
)

// A fade interrupted by a cached blur used to retain the large animated scene for every previous row.
func TestFadeToBlurDropsOldScene(t *testing.T) {
	animated := true
	tt := NewTesterWith(func(c *Context) {
		row := Box(c).Size(140, 32).Opacity(.6)
		count := 96
		if !animated {
			row.Blur(1).Cache()
			count = 1
		}
		row.Children(func() {
			for i := range count {
				Box(c.Key(i)).Absolute().Top(0).Left(0).Size(36, 18).Background(RGB(80, 100, 120))
			}
		})
	}, 240, 100, TesterOptions{Now: time.Unix(1, 0)})
	capacity := func() int {
		n := 0
		tt.rt.scene.EachCanvas(func(img *scene.Image) {
			n += cap(img.Scene.Ops)
		})
		return n
	}
	tt.Frame()
	if capacity() < 96 {
		t.Fatal("missing the overlapping fade layer")
	}
	animated = false
	for range 3 {
		tt.Frame()
		if n := capacity(); n == 0 || n >= 96 {
			t.Fatalf("one blurred shape retained capacity for %d operations", n)
		}
	}
}

// Moving a blurred row used to stretch its cache across the distance scrolled.
func TestMovingBlurLayer(t *testing.T) {
	y := float32(20)
	tt := NewTesterWith(func(c *Context) {
		Box(c).Absolute().Top(y).Left(20).Size(140, 32).Background(RGB(80, 100, 120)).Blur(1).Cache()
	}, 240, 640, TesterOptions{Now: time.Unix(1, 0)})
	height := func() int {
		t.Helper()
		h := 0
		tt.rt.scene.EachCanvas(func(img *scene.Image) {
			if !img.Transient {
				t.Error("an offscreen row would retain its texture")
			}
			h = max(h, img.H)
		})
		if h == 0 {
			t.Fatal("blur layer missing")
		}
		return h
	}
	initial := height()
	y += 512
	tt.Frame()
	if h := height(); h > initial+effectLayerStep {
		t.Fatalf("moving a row grew its layer from %d to %d pixels", initial, h)
	}
}
