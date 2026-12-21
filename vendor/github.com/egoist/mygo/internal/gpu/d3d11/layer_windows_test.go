package d3d11

import (
	"image"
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

// Idle blur passes kept their largest targets and stale sizes could skip reallocation on wake.
func TestReleaseBlurTargets(t *testing.T) {
	size := texture{w: 1920, h: 1080}
	r := Renderer{grab: size, backdrop: [2]texture{size, size}, blurTmp: [2]texture{size, size},
		blurred: []texture{size}, used: 1}
	if !r.releaseBlurTargets() || r.releaseBlurTargets() {
		t.Fatal("expected just one release")
	}
	for _, target := range []texture{r.grab, r.backdrop[0], r.backdrop[1], r.blurTmp[0], r.blurTmp[1], *r.nextBlurred(1920, 1080)} {
		if target.w != 0 || target.h != 0 {
			t.Fatal("a released target still appears to fit")
		}
	}
}

// A same-size backdrop must get usable D3D views again after an idle trim.
func TestBackdropAfterIdle(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hwnd, err := newHiddenWindow(320, 240)
	if err != nil {
		t.Skip(err)
	}
	defer destroyWindow(hwnd)
	r, err := New(hwnd)
	if err != nil {
		t.Skip(err)
	}
	defer r.Release()
	r.b.Backdrops = []scene.Backdrop{{Area: image.Rect(0, 0, 320, 240), Down: 2}}
	for range 2 {
		if err := r.fitBackdrop(&r.b); err != nil {
			t.Fatal(err)
		}
		if r.grab.srv == 0 || r.backdrop[0].rtv == 0 || r.backdrop[1].rtv == 0 {
			t.Fatal("missing backdrop views")
		}
		r.TrimIdleImages()
		if r.grab.tex != 0 || r.backdrop[0].tex != 0 || r.backdrop[1].tex != 0 {
			t.Fatal("idle renderer retained backdrop textures")
		}
	}
}

// Continuous playback should retire old backdrop buffers without dropping a recent image blur.
func TestSweepScratch(t *testing.T) {
	r := Renderer{frame: 300, grab: texture{w: 1024, lastFrame: 50}}
	r.blurTmp[0] = texture{w: 128, lastFrame: 299}
	r.sweep()
	if r.grab.w != 0 || r.blurTmp[0].w != 128 {
		t.Fatal("sweep did not respect each target's last use")
	}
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
