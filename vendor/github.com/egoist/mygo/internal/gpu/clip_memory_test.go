package gpu

import (
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// Old lyric masks cannot crowd out the active and alternating masks needed during a transition.
func TestClipMaskRetention(t *testing.T) {
	mask := func(frame uint64) clipMaskSlot {
		return clipMaskSlot{frame: frame, image: scene.NewImageRGBA(512, 1024, make([]byte, 512*1024*4))}
	}
	b := Builder{frame: 12, maskSlots: []clipMaskSlot{mask(2), mask(12), mask(10)}}
	b.dropIdleMasks(idleMaskBytes)
	if len(b.maskSlots) != 2 || b.maskSlots[0].frame != 12 || b.maskSlots[1].frame != 10 {
		t.Fatal("didn't keep just the two recent masks")
	}
	b.TrimIdleMasks()
	if len(b.maskSlots) != 1 || b.maskSlots[0].frame != 12 {
		t.Fatal("idle trim should keep only the active mask")
	}
}

// Gaps between lyric transitions used to accumulate a new mask for the same slot each time.
func TestClipReuseAcrossIdleFrames(t *testing.T) {
	b := Builder{frame: 1, stack: []clip{{scissor: Scissor{Right: 80, Bottom: 40}}}}
	b.imageTexture = func(img *scene.Image) uintptr { return uintptr(img.ID()) }
	mask := func(x float32) uintptr {
		c := clip{scissor: Scissor{Right: 64, Bottom: 32}}
		return b.clipTexture(&c, []scene.ClipShape{{Rect: scene.Rect{X: x, W: 60, H: 32}}})
	}
	first := mask(1)
	b.frame += 10
	if next := mask(2); next != first {
		t.Fatal("a gap left the previous mask allocated")
	}
	if next := mask(3); next == first {
		t.Fatal("reused a mask still needed by a batch in this frame")
	}
}
