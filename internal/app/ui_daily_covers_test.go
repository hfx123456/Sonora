package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Consecutive calendar days advance through all daily cover variants without repeating across month or year boundaries.
func TestDailyCoverVariantRotatesDaily(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	start := time.Date(2026, 12, 29, 9, 30, 0, 0, loc)
	seen := make([]int, dailyCoverCount*2)
	for i := range seen {
		day := start.AddDate(0, 0, i)
		v := dailyCoverVariant(day)
		if v < 0 || v >= dailyCoverCount {
			t.Fatalf("day %v: variant %d out of range [0, %d)", day, v, dailyCoverCount)
		}
		seen[i] = v
		if i > 0 && seen[i] != (seen[i-1]+1)%dailyCoverCount {
			t.Fatalf("day %v: variant jumped from %d to %d, want %d", day, seen[i-1], seen[i], (seen[i-1]+1)%dailyCoverCount)
		}
	}
	// Same local calendar day at different hours keeps the same cover.
	morning := time.Date(2026, 12, 7, 0, 1, 0, 0, loc)
	night := time.Date(2026, 12, 7, 23, 59, 0, 0, loc)
	if dailyCoverVariant(morning) != dailyCoverVariant(night) {
		t.Fatalf("same local day changed variant: %d vs %d", dailyCoverVariant(morning), dailyCoverVariant(night))
	}
}

// With NM_FRAMES set, saves a contact sheet of all five rotating daily cover designs for visual inspection.
func TestDailyCoverFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	baseDay := time.Date(2026, 12, 7, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))
	for _, dark := range []bool{false, true} {
		bg := ui.Hex("#ffffff")
		name := "daily-covers-light.png"
		if dark {
			bg = ui.Hex("#141416")
			name = "daily-covers-dark.png"
		}
		tt := ui.NewTester(func(c *ui.Context) {
			c.Root().Background(bg)
			ui.Row(c).Fill().Center().Gap(24).Padding(28).Children(func() {
				for i := range dailyCoverCount {
					day := baseDay.AddDate(0, 0, i)
					variant := i
					const size float32 = 212
					radius := size * 0.07
					sources := []searchSource{searchSourceSpotify, searchSourceNetEase, searchSourceQQ, searchSourceSpotify, searchSourceNetEase}
					src := sources[i%len(sources)]
					ui.Box(c.Key(i)).Size(size, size).Radius(radius).
						Shadow(0, 18, 40, -10, ui.RGBA(0, 0, 0, 0.25)).
						Draw(func(p *ui.Painter, r ui.Rect) {
							drawDailyCover(p, r, radius, day, variant, src)
						})
				}
			})
		}, 1220, 290)
		tt.SetDark(dark)
		tt.SetScale(2)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}
}
