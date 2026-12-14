package d3d11

import (
	"runtime"
	"testing"
	"weak"

	"github.com/egoist/mygo/internal/scene"
)

// Offscreen transient layers used to accumulate until the next image sweep.
func TestReclaimHiddenLayers(t *testing.T) {
	hidden, kept := scene.NewCanvas(320, 96), scene.NewCanvas(32, 32)
	hidden.Transient = true
	r := Renderer{frame: 2, canvases: map[uint64]*canvasTexture{
		hidden.ID(): {canvas: weak.Make(hidden)},
		kept.ID():   {canvas: weak.Make(kept)},
	}}
	if err := r.drawCanvases(&scene.Scene{}); err != nil {
		t.Fatal(err)
	}
	if r.canvases[hidden.ID()] != nil || r.canvases[kept.ID()] == nil {
		t.Fatal("only the hidden transient layer should have been released")
	}
	runtime.KeepAlive(hidden)
	runtime.KeepAlive(kept)
}

// Reordering blurred rows must reuse fitting textures without overwriting a current frame input.
func TestBlurTargetsFollowSize(t *testing.T) {
	r := Renderer{blurred: []texture{{w: 32, h: 8, gen: 1}, {w: 64, h: 16, gen: 2}, {w: 64, h: 16, gen: 3}}}
	for i, want := range []uint64{2, 3} {
		if got := r.nextBlurred(64, 16).gen; got != want {
			t.Fatalf("row %d used target %d, want %d", i, got, want)
		}
	}
	r.trimBlurred(r.used)
	if len(r.blurred) != 2 || r.blurred[0].gen != 2 || r.blurred[1].gen != 3 {
		t.Fatal("trimming the hidden row lost a visible blur target")
	}
}
