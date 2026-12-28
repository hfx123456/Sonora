package app

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

const fusionFont = "Segoe UI Variable, Segoe UI, Microsoft YaHei UI, Yu Gothic UI"

const fusionDefaultFontLabel = "默认字体"
const fusionFollowFontLabel = "跟随歌词字体"

var fusionFontFamilies = ui.FontFamilies

func (a *app) fusionFont() string {
	if a.settings.FusionFont == "" {
		return fusionFont
	}
	return a.settings.FusionFont + ", " + fusionFont
}

func (a *app) fusionFontForText(text string) string {
	if a.settings.FusionChineseFont != "" && lyrics.Chinese([]lyrics.Line{{Text: text}}) {
		return a.settings.FusionChineseFont + ", Microsoft YaHei UI, Microsoft YaHei, " + fusionFont
	}
	return a.fusionFont()
}

func fusionChineseFontChoices(selected string) []string {
	choices := []string{fusionFollowFontLabel}
	families := fusionFontChoices(selected)[1:]
	preferred := []string{"Microsoft YaHei UI", "Microsoft YaHei", "MiSans", "DengXian", "SimSun", "SimHei", "KaiTi", "FangSong", "微软雅黑", "等线", "宋体", "黑体", "楷体", "仿宋"}
	added := map[string]bool{}
	for _, name := range preferred {
		for _, family := range families {
			if family == name && !added[family] {
				choices = append(choices, family)
				added[family] = true
			}
		}
	}
	for _, family := range families {
		if !added[family] {
			choices = append(choices, family)
			added[family] = true
		}
	}
	return choices
}

func fusionFontChoices(selected string) []string {
	choices := []string{fusionDefaultFontLabel}
	found := selected == ""
	for _, family := range fusionFontFamilies() {
		if family.Name == "" || family.Name == fusionDefaultFontLabel {
			continue
		}
		choices = append(choices, family.Name)
		if family.Name == selected {
			found = true
		}
	}
	if !found {
		choices = append(choices, selected)
	}
	return choices
}

var iconFusion = strokeIcon("<path d=\"M3 9v6M7 5v14M11 3v18M15 6v12M19 9v6M23 11v2\"/><path d=\"M11 14V8l5-1v6\"/>")
var iconFusionLock = strokeIcon("<rect x=\"5\" y=\"10\" width=\"14\" height=\"11\" rx=\"2\"/><path d=\"M8 10V6a4 4 0 0 1 8 0v4M12 14v3\"/>")

func (a *app) fusionButton(c *ui.Context) {
	color := a.pal.muted
	if a.settings.FusionPanel || a.settings.FusionMode != "" {
		color = ui.RGB(0, 174, 211)
	}
	b := iconButton(c.Key("fusion"), iconFusion, 18, color, "Fusion 双语歌词")
	a.attachMenuAbove(c, b, a.fusionMenu)
}

func (a *app) buildFusionMenuItems() []floatingMenuItem {
	items := []floatingMenuItem{
		{label: "内部双语歌词面板", checkable: true, checked: a.settings.FusionPanel, onClick: a.toggleFusionPanel},
		{label: "透明桌面双行歌词", checkable: true, checked: a.settings.FusionMode == "desktop", onClick: func() {
			if a.settings.FusionMode == "desktop" {
				a.setFusionMode("")
			} else {
				a.setFusionMode("desktop")
			}
		}},
		{label: "顶部胶囊双语歌词", checkable: true, checked: a.settings.FusionMode == "capsule", onClick: func() {
			if a.settings.FusionMode == "capsule" {
				a.setFusionMode("")
			} else {
				a.setFusionMode("capsule")
			}
		}},
		{label: "关闭桌面歌词", onClick: func() { a.setFusionMode("") }},
		{separator: true},
		{label: "歌词动态效果", checkable: true, checked: !a.settings.FusionStatic, onClick: func() {
			a.settings.FusionStatic = !a.settings.FusionStatic
			a.settings.save()
			a.redraw()
		}},
		{label: "鼠标移入词岛自动避让", checkable: true, checked: !a.settings.FusionNoAvoid, onClick: func() {
			a.settings.FusionNoAvoid = !a.settings.FusionNoAvoid
			a.settings.save()
			a.updateFusionHover()
		}},
		{label: "词岛贴顶居中", onClick: a.centerFusionIsland},
	}
	if a.win != nil && len(fusionDisplays()) > 1 {
		items = append(items, floatingMenuItem{label: "词岛移至下一屏幕", onClick: a.moveFusionIslandToNextDisplay})
	}
	items = append(items,
		floatingMenuItem{label: "显示中文译文", checkable: true, checked: !a.settings.FusionHideTranslation, onClick: func() {
			a.settings.FusionHideTranslation = !a.settings.FusionHideTranslation
			a.settings.save()
			a.resizeFusion()
			a.redraw()
		}},
		floatingMenuItem{label: "词岛悬浮胶囊形状", checkable: true, checked: a.settings.FusionFloatingIsland, onClick: func() {
			a.settings.FusionFloatingIsland = !a.settings.FusionFloatingIsland
			a.settings.save()
			a.pinFusionIsland()
			a.redraw()
		}},
		floatingMenuItem{label: "锁定桌面歌词（点击穿透）", checkable: true, checked: a.settings.FusionLocked, onClick: a.toggleFusionLock},
		floatingMenuItem{label: "歌词字体设置…", onClick: a.openSettings},
		floatingMenuItem{label: "歌词字号放大", onClick: func() { a.changeFusionScale(10) }},
		floatingMenuItem{label: "歌词字号缩小", onClick: func() { a.changeFusionScale(-10) }},
		floatingMenuItem{label: "词岛加宽", onClick: func() { a.changeFusionIslandWidth(40) }},
		floatingMenuItem{label: "词岛缩窄", onClick: func() { a.changeFusionIslandWidth(-40) }},
		floatingMenuItem{label: "重置词岛大小", onClick: func() {
			a.settings.FusionIslandWidth, a.settings.FusionScale = 0, 100
			a.settings.save()
			a.resizeFusion()
			a.redraw()
		}},
		floatingMenuItem{separator: true},
	)
	canCalibrate := a.pl.Current() != nil && !a.pl.Current().Episode
	curOffset := a.currentLyricsOffsetMs()
	idle := a.pl.Current() == nil
	items = append(items,
		floatingMenuItem{label: "本曲歌词提前 0.2 秒", disabled: !canCalibrate, onClick: func() { a.nudgeFusion(lyricsOffsetStepMs) }},
		floatingMenuItem{label: "本曲歌词延后 0.2 秒", disabled: !canCalibrate, onClick: func() { a.nudgeFusion(-lyricsOffsetStepMs) }},
		floatingMenuItem{label: "本曲歌词提前 0.5 秒", disabled: !canCalibrate, onClick: func() { a.nudgeFusion(lyricsOffsetBigStepMs) }},
		floatingMenuItem{label: "本曲歌词延后 0.5 秒", disabled: !canCalibrate, onClick: func() { a.nudgeFusion(-lyricsOffsetBigStepMs) }},
		floatingMenuItem{label: "重置本曲歌词时间", disabled: !canCalibrate || curOffset == 0, onClick: a.resetCurrentLyricsOffset},
		floatingMenuItem{separator: true},
		floatingMenuItem{label: "重新查找双语歌词", disabled: idle, onClick: func() { a.ensureFusion(true) }},
		floatingMenuItem{label: "载入本地双语歌词…", disabled: idle, onClick: a.importFusion},
	)
	return items
}

func (a *app) fusionMenu(menu *ui.Menu) {
	populateUIMenu(menu, a.buildFusionMenuItems())
}

func (a *app) fusionPanel(c *ui.Context) {
	a.fusionTick(c, false)
	width, _ := c.Size()
	width = min(float32(420), width-sidebarWidth-80)
	var art *artwork
	if track := a.pl.Current(); track != nil {
		art = a.art.get(spotify.Sized(track.Album.PicURL, 600), true)
	}
	tint := ui.RGB(58, 66, 86)
	if art != nil && !art.failed {
		tint = art.tint.Mix(ui.RGB(30, 32, 40), 0.5)
	}
	ui.Box(c.Key("fusion-panel")).Absolute().Top(44).Right(0).Bottom(playerBarHeight).Width(width).Clip().Background(tint).TextColor(white).Font(a.fusionFont()).Children(func() {
		a.fusionBackdrop(c, art, tint)
		ui.Box(c).Absolute().Fill().Gradient(ui.RGBA(10, 12, 18, 0.20), ui.RGBA(10, 12, 18, 0.74), 180)
		ui.Column(c).Absolute().Fill().Children(func() {
			ui.Row(c).Padding(20, 20, 18, 24).Gap(12).AlignItems(ui.Center).Children(func() {
				if track := a.pl.Current(); track != nil {
					a.fusionCover(c, track.Album.PicURL, 44, 8)
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						ui.Text(c, track.Name).FontSize(14).FontWeight(600).SingleLine()
						ui.Text(c, track.ArtistNames()).FontSize(12).TextColor(white.Alpha(0.55)).SingleLine()
					})
				} else {
					ui.Text(c, "歌词").FontSize(16).Grow(1)
				}
				opts := iconButton(c.Key("options"), iconMore, 18, white.Alpha(0.65), "歌词选项")
				a.attachMenuAt(c, opts, ui.AnchorBottomEnd, ui.AnchorTopEnd, a.fusionMenu)
				if iconButton(c.Key("close"), iconX, 15, white.Alpha(0.65), "关闭双语歌词面板").Clicked() {
					a.toggleFusionPanel()
				}
			})
			if len(a.fusion.lines) == 0 || a.fusion.describeText().instrumental {
				caption := a.fusionCurrent()
				ui.Column(c).Grow(1).Center().Padding(30).Gap(14).Children(func() {
					ui.Icon(c, iconFusion).Size(32, 32).TextColor(white.Alpha(0.35))
					if caption.line.Text == fusionWaitingNotes {
						a.fusionWaitingAnimation(c, 23, a.fusionPosition(), a.settings.FusionStatic || c.Preferences().ReduceMotion)
					} else {
						ui.Text(c, caption.line.Text).FontSize(23).FontWeight(500).TextAlign(ui.Center)
					}
					if caption.detail != "" {
						ui.Text(c, caption.detail).FontSize(13).TextColor(white.Alpha(0.5)).TextAlign(ui.Center)
					}
				})
			} else {
				a.fusionLines(c)
			}
			ui.Row(c).Padding(12, 18, 14, 24).Gap(5).AlignItems(ui.Center).Children(func() {
				source, _, _ := strings.Cut(a.fusion.source, " · ")
				ui.Text(c, source).Grow(1).FontSize(10.5).TextColor(white.Alpha(0.4)).SingleLine()
				canCalibrate := a.pl.Current() != nil && !a.pl.Current().Episode
				offsetMs := a.currentLyricsOffsetMs()
				earlier := iconButton(c.Key("earlier"), iconBack, 13, white.Alpha(0.55), "本曲歌词提前 0.2 秒").Disabled(!canCalibrate)
				if earlier.Clicked() {
					a.nudgeFusion(lyricsOffsetStepMs)
				}
				offsetColor := white.Alpha(0.55)
				if offsetMs != 0 {
					offsetColor = white.Alpha(0.92)
				}
				resetBtn := ui.ButtonBase(c.Key("reset-offset")).Padding(3, 6).Radius(6).FocusRing(false).
					Label("重置本曲歌词时间").Tooltip("点击重置本曲歌词时间").Disabled(!canCalibrate || offsetMs == 0)
				if offsetMs != 0 && resetBtn.Hovered() {
					resetBtn.Background(white.Alpha(0.12))
				}
				resetBtn.Children(func() {
					ui.Text(c, formatLyricsOffset(offsetMs)).FontSize(10.5).FontFeatures("tnum").TextColor(offsetColor)
				})
				if resetBtn.Clicked() {
					a.resetCurrentLyricsOffset()
				}
				later := iconButton(c.Key("later"), iconForward, 13, white.Alpha(0.55), "本曲歌词延后 0.2 秒").Disabled(!canCalibrate)
				if later.Clicked() {
					a.nudgeFusion(-lyricsOffsetStepMs)
				}
			})
		})
	})
}

func (a *app) fusionLines(c *ui.Context) {
	position := a.fusionPosition()
	current := lyrics.Index(a.fusion.lines, position)
	state := &a.fusion
	chinese := state.describeText().chinese
	var active ui.Element
	scroll := ui.Scroll(c.Key("fusion-lines")).Grow(1).TrackScroll(&state.scroll)
	scroll.MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: ui.Transparent, At: 0}, {Color: white, At: 0.07}, {Color: white, At: 0.84}, {Color: ui.Transparent, At: 1}}})
	scroll.Children(func() {
		ui.Column(c).Padding(42, 24, 220, 24).Gap(27).Children(func() {
			for index, line := range state.lines {
				button := ui.ButtonBase(c.Key(index)).Column().AlignItems(ui.Start).Padding(0, 2).Gap(10).FocusRing(false).Label("跳转歌词：" + line.Text)
				color := white.Alpha(0.32)
				if index == current {
					color = white
					active = button
				} else if button.Hovered() {
					color = white.Alpha(0.6)
				}
				if !a.settings.FusionStatic && !c.Preferences().ReduceMotion {
					scale := float32(.96)
					if index == current {
						scale = 1.025
					}
					button.TransformOrigin(0, .5).AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 430 * time.Millisecond, Bounce: .12}})
				}
				button.Children(func() {
					if index == current && len(line.Words) > 0 {
						a.fusionWords(c, line, 28, 600, white.Alpha(0.4), white, !a.settings.FusionStatic)
					} else {
						ui.Text(c, line.Text).Font(a.fusionFontForText(line.Text)).FontSize(28).FontWeight(600).LineHeight(1.3).TextColor(color)
					}
					if translation := visibleFusionTranslation(line, chinese, a.settings.FusionHideTranslation); translation != "" {
						translationColor := white.Alpha(0.24)
						if index == current {
							translationColor = white.Alpha(0.62)
						}
						if index == current && !line.Unsynced {
							a.fusionWords(c, state.translation.line(line, translation), 16, 400, white.Alpha(.30), white.Alpha(.86), !a.settings.FusionStatic)
						} else {
							ui.Text(c, translation).Font(a.fusionFontForText(translation)).FontSize(16).FontWeight(400).LineHeight(1.4).TextColor(translationColor)
						}
					}
				})
				if button.Clicked() && !line.Unsynced {
					a.pl.Seek(max(0, line.At-a.currentLyricsOffset()+a.pl.VideoLead()))
					a.redraw()
				}
			}
		})
	})
	if current != state.at && active.Valid() {
		bounds, lineBounds := scroll.Bounds(), active.LayoutBounds()
		if bounds.H > 0 && lineBounds.H > 0 {
			state.at = current
			target := max(0, lineBounds.Y-bounds.Y+state.scroll.Y-bounds.H*0.32)
			state.scroll.ScrollTo(0, min(target, state.scroll.MaxY), ui.Animation{Duration: 420 * time.Millisecond})
		}
	}
}

func (a *app) fusionWords(c *ui.Context, line lyrics.Line, size float32, weight int, dim, lit ui.Color, animate bool) ui.Element {
	return karaokeText(c, line, ui.Font{Family: a.fusionFontForText(line.Text), Size: size, Weight: weight, LineHeight: 1.35},
		dim, lit, a.fusionPosition, a.pl.Playing, !animate || c.Preferences().ReduceMotion)
}

func (a *app) fusionCover(c *ui.Context, url string, size, radius float32) {
	ui.Box(c).Size(size, size).Shrink(0).Radius(radius).Clip().Background(white.Alpha(0.1)).Center().Children(func() {
		if art := a.art.get(spotify.Sized(url, 160), false); bitmap(art) != nil {
			artImage(c, bitmap(art), radius, 1)
		} else {
			ui.Icon(c, iconNote).Size(size*0.4, size*0.4).TextColor(white.Alpha(0.35))
		}
	})
}

func (a *app) keepFusionPosition() {
	if a.fusion.win == nil || a.fusion.mode == "" {
		return
	}
	if a.settings.FusionPositions == nil {
		a.settings.FusionPositions = map[string][2]int{}
	}
	bounds := a.fusion.win.Bounds()
	a.settings.FusionPositions[a.fusion.mode] = [2]int{bounds.X, bounds.Y}
}

func (a *app) fusionWindowSize() (int, int) {
	scale := a.fusionScale()
	width, height := float32(1040), float32(156)
	if a.settings.FusionMode == "capsule" {
		width, height = float32(a.fusionIslandWidth()), 84
		secondRow := a.fusionCurrent().detail != ""
		if !secondRow && !a.settings.FusionHideTranslation && !a.fusion.describeText().chinese {
			for _, line := range a.fusion.lines {
				if visibleFusionTranslation(line, false, false) != "" {
					secondRow = true
					break
				}
			}
		}
		if !secondRow {
			height = 50
		}
	}
	return int(width * scale), int(height * scale)
}

func (a *app) resizeFusion() {
	if a.fusion.win == nil || a.settings.FusionMode == "" {
		return
	}
	width, height := a.fusionWindowSize()
	bounds := a.fusion.win.Bounds()
	display := fusionDisplayForBounds(bounds, fusionDisplays())
	avail := display.WorkArea.Width
	if a.settings.FusionMode == "capsule" {
		avail = display.Bounds.Width
	}
	if avail > 32 {
		width = min(width, avail-32)
	} else if avail > 0 {
		width = min(width, avail)
	}
	if bounds.Width == width && bounds.Height == height {
		return
	}
	bounds.X += (bounds.Width - width) / 2
	if display.Bounds.Width > 0 {
		bounds.X = max(display.Bounds.X, min(display.Bounds.X+display.Bounds.Width-width, bounds.X))
	}
	bounds.Width, bounds.Height = width, height
	a.fusion.placing = true
	a.fusion.win.SetBounds(bounds)
	a.fusion.placing = false
}

func (a *app) ensureFusionWindow(mode string) {
	if a.win == nil || mode == "" {
		return
	}
	displays := fusionDisplays()
	display := mygo.Screen.PrimaryDisplay()
	if len(displays) > 0 {
		display = displays[0]
		for _, d := range displays {
			if d.Primary {
				display = d
				break
			}
		}
	}
	width, height := a.fusionWindowSize()
	if display.WorkArea.Width > 32 {
		width = min(width, display.WorkArea.Width-32)
	} else if display.Bounds.Width > 32 {
		width = min(width, display.Bounds.Width-32)
	}
	x, y := display.WorkArea.X+(display.WorkArea.Width-width)/2, display.WorkArea.Y+display.WorkArea.Height-height-42
	if mode == "capsule" {
		x, y = display.Bounds.X+(display.Bounds.Width-width)/2, display.Bounds.Y
	}
	if saved, ok := a.settings.FusionPositions[mode]; ok {
		if restored, ok := fusionRestoreBounds(saved, width, height, mode, a.settings.FusionFloatingIsland, displays); ok {
			x, y, width, height = restored.X, restored.Y, restored.Width, restored.Height
		}
	}
	a.fusion.mode = mode
	if a.fusion.win == nil {
		w := mygo.NewWindow(mygo.WindowOptions{Title: appName + " 歌词", Hidden: true, Frameless: true, Transparent: true, DisableShadow: true, DisableResize: true, AlwaysOnTop: true, SkipTaskbar: true, Width: width, Height: height, X: x, Y: y, Content: ui.View(a.fusionOverlay)})
		a.fusion.win = w
		w.OnClose(func(event *mygo.CloseEvent) {
			if !a.quitting && a.fusion.win == w {
				event.PreventDefault()
				a.setFusionMode("")
			}
		})
		w.OnMove(a.onFusionMove)
		if !a.fusion.displaysWatched {
			a.fusion.displaysWatched = true
			mygo.Screen.OnDisplaysChanged(func() { a.resizeFusion() })
		}
	}
	a.fusion.placing = true
	a.fusion.win.SetBounds(mygo.Rectangle{X: x, Y: y, Width: width, Height: height})
	a.fusion.placing = false
	a.fusion.win.SetOpacity(1)
	a.fusion.win.SetIgnoreMouseEvents(a.settings.FusionLocked)
}

func (a *app) closeFusionWindow() {
	if w := a.fusion.win; w != nil {
		a.closeFloatingMenuFor(w)
		a.keepFusionPosition()
		a.fusion.win = nil
		w.Close()
	}
	a.fusion.background.release()
}

func (a *app) setFusionMode(mode string) {
	if mode != "desktop" && mode != "capsule" {
		mode = ""
	}
	a.keepFusionPosition()
	a.fusion.hoverGeneration++
	a.settings.FusionMode = mode
	if a.win != nil {
		if mode == "" {
			a.closeFusionWindow()
		} else {
			a.fusion.pauseHidden = false
			a.fusion.manualShow = !a.pl.Playing()
			a.ensureFusionWindow(mode)
			if !a.fusion.captureOnly && a.fusion.win != nil {
				a.fusion.win.ShowInactive()
			}
		}
	}
	if mode == "" {
		a.fusion.mode = ""
		a.fusion.pauseHidden = false
		a.fusion.manualShow = false
	}
	a.settings.save()
	a.ensureFusion(false)
	a.syncFusionVisibility()
	if mode != "" && !a.fusion.pauseHidden {
		a.startFusionHover()
	}
	a.redraw()
}

func (a *app) fusionOverlay(c *ui.Context) {
	theme := *c.Theme()
	theme.Font = a.fusionFont()
	c.SetTheme(&theme)
	c.Root().Background(ui.Transparent)
	capsule := a.settings.FusionMode == "capsule"
	if a.fusion.win != nil && capsule && a.fusion.hover.opacity < .01 {
		return
	}
	a.fusionTick(c, true)
	caption := a.fusionCurrent()
	a.fusion.caption.update(fusionTrackKey(a.pl.Current())+a.settings.FusionMode, caption, c.Now())
	if capsule {
		a.resizeFusion()
	}
	scale := a.fusionScale()
	root := ui.Box(c.Key("floating-lyrics")).Fill().Font(a.fusionFont())
	if !capsule {
		root.DragWindow()
		if a.fusion.win != nil {
			a.bindFloatingContextMenu(c, root, &a.fusion.overlayHandle, a.fusion.win, true, a.buildFusionMenuItems, nil, nil)
		} else {
			root.ContextMenu(a.fusionMenu)
		}
	}
	root.Children(func() {
		if capsule {
			a.fusionIsland(c, caption, scale)
			return
		}
		if !a.settings.FusionLocked && root.Hovered() {
			root.Background(ui.RGBA(16, 16, 18, 0.36)).Radius(12)
		}
		ui.Column(c).Fill().Center().Padding(24*scale, 28*scale, 8*scale, 28*scale).Children(func() { a.fusionAnimatedCaption(c, 38*scale, 23*scale, true, 0) })
		if a.settings.FusionLocked && a.fusion.lockRevealed {
			winW, winH := c.Size()
			rect := fusionUnlockRect(mygo.Rectangle{Width: int(winW), Height: int(winH)}, "desktop", 0, 0, scale)
			a.fusionUnlockButton(c, rect, scale)
		} else if root.Hovered() {
			a.fusionOverlayControls(c, false)
		}
	})
}

func (a *app) fusionUnlockButton(c *ui.Context, rect mygo.Rectangle, scale float32) {
	b := ui.ButtonBase(c.Key("unlock-fusion")).Absolute().
		Left(float32(rect.X)).Top(float32(rect.Y)).
		Width(float32(rect.Width)).Height(float32(rect.Height)).
		Radius(float32(rect.Height)/2).
		Background(ui.RGBA(22, 24, 30, 0.90)).
		Border(1, white.Alpha(0.22)).
		Gap(5 * scale).Center().FocusRing(false).Label("解锁桌面歌词")
	if b.Hovered() {
		b.Background(ui.RGBA(40, 44, 54, 0.95))
	}
	b.Children(func() {
		ui.Icon(c, iconFusionLock).Size(12*scale, 12*scale).TextColor(white)
		ui.Text(c, "解锁").FontSize(12 * scale).FontWeight(600).TextColor(white)
	})
	if b.Clicked() {
		a.toggleFusionLock()
	}
}

type fusionLineMeasure struct {
	text, translation   string
	fontOrig, fontTrans string
	origSize, transSize float32
	width               float32
}

func (a *app) fusionMeasureWidth(line lyrics.Line, translation string, origSize, transSize float32) float32 {
	if line.Text == fusionWaitingNotes && translation == "" {
		return 96 * (origSize / 23)
	}
	fontOrig := a.fusionFontForText(line.Text)
	fontTrans := ""
	if translation != "" {
		fontTrans = a.fusionFontForText(translation)
	}
	m := &a.fusion.measure
	if m.text == line.Text && m.translation == translation && m.fontOrig == fontOrig && m.fontTrans == fontTrans && m.origSize == origSize && m.transSize == transSize && m.width > 0 {
		return m.width
	}
	w, _ := ui.ShapeText(line.Text, ui.Font{Family: fontOrig, Size: origSize, Weight: 400}, 0).Size()
	if translation != "" {
		tw, _ := ui.ShapeText(translation, ui.Font{Family: fontTrans, Size: transSize, Weight: 400}, 0).Size()
		w = max(w, tw)
	}
	*m = fusionLineMeasure{
		text:        line.Text,
		translation: translation,
		fontOrig:    fontOrig,
		fontTrans:   fontTrans,
		origSize:    origSize,
		transSize:   transSize,
		width:       w,
	}
	return w
}

const (
	fusionIslandOrigSize  float32 = 23
	fusionIslandTransSize float32 = 17
)

func (a *app) fusionIslandSizing(line lyrics.Line, translation string, scale, coverMaxH, targetCapW float32) (targetPillW, minPillW, fitTextW float32) {
	// Horizontal chrome inside the pill: 16*scale padding each side, emblem, and cover art.
	chromeW := 32*scale + 26*scale + 12*scale
	if a.pl.Current() != nil {
		coverSize := min(32*scale, coverMaxH)
		chromeW += 12*scale + coverSize
	}
	minPillW = min(targetCapW, chromeW+84*scale)
	textW := a.fusionMeasureWidth(line, translation, fusionIslandOrigSize*scale, fusionIslandTransSize*scale)
	targetPillW = min(targetCapW, max(minPillW, chromeW+textW+22*scale))
	fitTextW = max(1, targetCapW-chromeW-10*scale)
	return targetPillW, minPillW, fitTextW
}

func (a *app) fusionIsland(c *ui.Context, caption fusionCaption, scale float32) {
	winW, winH := c.Size()
	inset := 20 * scale
	maxPillClampW := max(160*scale, winW-inset*2)
	targetCapW := max(160*scale, maxPillClampW-18*scale)
	maxPillH := max(40*scale, winH-2*scale)
	targetPillH := min(maxPillH, 46*scale)
	if caption.detail != "" {
		targetPillH = min(maxPillH, 78*scale)
	}
	coverMaxH := max(24*scale, targetPillH-18*scale)
	targetPillW, minPillW, fitTextW := a.fusionIslandSizing(caption.line, caption.detail, scale, coverMaxH, targetCapW)

	still := a.settings.FusionStatic || c.Preferences().ReduceMotion
	pulse := a.fusion.caption.pulse(c.Now(), still)

	stage := ui.Box(c.Key("island-stage")).Absolute().Fill()
	var pillW, pillH float32
	if still {
		pillW = stage.Jump("pill-w", targetPillW)
		pillH = stage.Jump("pill-h", targetPillH)
	} else {
		spring := ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.40}}
		pillW = stage.AnimateTo("pill-w", targetPillW, spring) + 10*scale*pulse
		pillH = stage.AnimateTo("pill-h", targetPillH, spring) + 2.5*scale*pulse
		pillW = max(max(120*scale, minPillW-24*scale), min(maxPillClampW, pillW))
		pillH = max(36*scale, min(maxPillH, pillH))
	}
	a.fusion.capsuleW, a.fusion.capsuleH = pillW, pillH
	pillLeft := (winW - pillW) / 2

	stage.Draw(func(painter *ui.Painter, bounds ui.Rect) {
		if a.fusionFloatingShape() {
			painter.Fill(ui.Rect{X: bounds.X + (bounds.W-pillW)/2, Y: bounds.Y + 2*scale, W: pillW, H: pillH - 2*scale}, ui.RGB(0, 0, 0), (pillH-2*scale)/2)
		} else {
			painter.FillPath(shape(bounds.X+bounds.W/2, pillW, pillH, 16*scale, min(38*scale, pillH*0.5)), ui.RGB(0, 0, 0))
		}
	})
	stage.Children(func() {
		pill := ui.Row(c.Key("island-pill")).Absolute().Top(0).Left(pillLeft).Width(pillW).Height(pillH).
			Padding(2*scale, 16*scale, 6*scale, 16*scale).Gap(12 * scale).AlignItems(ui.Center).
			DragWindow()
		if a.fusion.win != nil {
			a.bindFloatingContextMenu(c, pill, &a.fusion.overlayHandle, a.fusion.win, true, a.buildFusionMenuItems, nil, nil)
		} else {
			pill.ContextMenu(a.fusionMenu)
		}
		pill.Children(func() {
			a.fusionEmblem(c, 26*scale)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2 * scale).Justify(ui.Center).Children(func() {
				a.fusionAnimatedCaption(c, fusionIslandOrigSize*scale, fusionIslandTransSize*scale, false, fitTextW)
			})
			if track := a.pl.Current(); track != nil {
				size := min(32*scale, pillH-16*scale)
				a.fusionCover(c, track.Album.PicURL, size, 7*scale)
			}
			if pill.Hovered() && !a.settings.FusionLocked {
				if iconButton(c.Key("close-float"), iconX, 11, white.Alpha(0.65), "关闭桌面歌词").
					Absolute().Right(5*scale).Top(2).Size(20, 20).Clicked() {
					a.setFusionMode("")
				}
			}
		})
		if a.settings.FusionLocked && a.fusion.lockRevealed {
			rect := fusionUnlockRect(mygo.Rectangle{Width: int(winW), Height: int(winH)}, "capsule", pillW, pillH, scale)
			a.fusionUnlockButton(c, rect, scale)
		}
	})
}

func (a *app) fusionEmblem(c *ui.Context, size float32) {
	ui.Box(c).Size(size, size).Shrink(0).Draw(func(painter *ui.Painter, bounds ui.Rect) {
		green := ui.RGB(0, 186, 111)
		if track := a.pl.Current(); track != nil {
			if art := a.art.get(spotify.Sized(track.Album.PicURL, 160), false); art != nil && !art.failed {
				green = art.tint.Mix(white, 0.15)
			}
		}
		moving := a.pl.Playing() && !a.settings.FusionStatic && !c.Preferences().ReduceMotion
		unit := bounds.W / 32
		for index, bar := range []struct{ x, y, w, h, alpha float32 }{{3, 9, 5, 16, .55}, {8, 4, 5, 26, .8}, {13, 1, 5, 31, 1}, {18, 7, 5, 21, .75}, {23, 11, 5, 13, .5}} {
			if moving {
				factor := float32(.86 + .14*math.Sin(a.fusionPosition().Seconds()*5+float64(index)*1.3))
				bar.y += (bar.h - bar.h*factor) / 2
				bar.h *= factor
			}
			painter.Fill(ui.Rect{X: bounds.X + bar.x*unit, Y: bounds.Y + bar.y*unit, W: bar.w * unit, H: bar.h * unit}, green.Alpha(bar.alpha), 2*unit)
		}
	})
}

func (a *app) fusionOverlayControls(c *ui.Context, island bool) {
	if island {
		if iconButton(c.Key("close-float"), iconX, 11, white.Alpha(0.65), "关闭桌面歌词").Absolute().Right(23*a.fusionScale()).Top(2).Size(20, 20).Clicked() {
			a.setFusionMode("")
		}
		return
	}
	ui.Row(c).Absolute().Top(0).Left(16).Right(10).Height(34).Gap(3).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, iconFusion).Size(18, 18).TextColor(white.Alpha(0.65))
		name := appName
		if track := a.pl.Current(); track != nil {
			name = track.Name + " · " + track.ArtistNames()
		}
		ui.Text(c, name).FontSize(12).TextColor(white.Alpha(0.75)).Grow(1).MinWidth(0).SingleLine()
		if iconButton(c.Key("prev"), iconPrev, 13, white.Alpha(0.8), "上一首").Clicked() {
			a.pl.Prev()
		}
		play, caption := iconPlay, "播放"
		if a.pl.Playing() {
			play, caption = iconPause, "暂停"
		}
		if iconButton(c.Key("play"), play, 13, white.Alpha(0.8), caption).Clicked() {
			a.pl.TogglePlay()
		}
		if iconButton(c.Key("next"), iconNext, 13, white.Alpha(0.8), "下一首").Clicked() {
			a.pl.Next()
		}
		if iconButton(c.Key("lock"), iconFusionLock, 13, white.Alpha(0.8), "锁定桌面歌词").Clicked() {
			a.toggleFusionLock()
		}
		if iconButton(c.Key("close-float"), iconX, 14, white.Alpha(0.8), "关闭桌面歌词").Clicked() {
			a.setFusionMode("")
		}
	})
}

func (a *app) fusionSingleLine(c *ui.Context, line lyrics.Line, position time.Duration, size float32, lit, dim ui.Color, outline, animate bool, fitWidth float32) {
	box := ui.Box(c).Height(size * 1.5).AlignSelf(ui.Stretch)
	cache := ui.Local(box, "lyric-layout", func() fusionLineLayout { return fusionLineLayout{} })
	box.Draw(func(painter *ui.Painter, bounds ui.Rect) {
		maxWidth := max(1, bounds.W-10)
		if fitWidth > 0 {
			maxWidth = fitWidth
		}
		layout := cache.shape(line.Text, a.fusionFontForText(line.Text), size, maxWidth)
		width, height := layout.Size()
		origin, y := bounds.X+(bounds.W-width)/2, bounds.Y+(bounds.H-height)/2
		words := line.Words
		if len(words) == 0 && !line.Unsynced && !lyrics.IsCredit(line.Text) && line.End > line.At {
			words = lyrics.SpreadWords(line.Text, line.At, line.End)
		}
		painter.Clip(bounds, 0, func() {
			if outline {
				dim = ui.RGB(180, 184, 190)
				for _, offset := range [][2]float32{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-.7, -.7}, {.7, -.7}, {-.7, .7}, {.7, .7}} {
					painter.TextLayout(layout, origin+offset[0], y+offset[1], ui.RGBA(0, 0, 0, .8))
				}
			}
			if !animate || len(words) == 0 {
				painter.TextLayout(layout, origin, y, lit)
				return
			}
			painter.TextLayout(layout, origin, y, dim)
			before, sweep := float32(0), float32(0)
			offsets := cache.wordOffsets(words)
			for index, word := range words {
				end := layout.Caret(offsets[index]).X
				progress, _ := fusionWordMotion(word, position)
				if progress > 0 {
					sweep = max(sweep, before+(end-before)*progress)
				}
				before = end
			}
			if sweep > 0 {
				lyricSweep(painter, ui.Rect{X: origin, Y: bounds.Y, W: width, H: bounds.H}, false, min(1, sweep/max(1, width)), min(10, size*.3), func(alpha float32) {
					painter.TextLayout(layout, origin, y, dim.Mix(lit, alpha))
				})
			}
		})
	})
}

type fusionLineLayout struct {
	text, family string
	size, width  float32
	layout       *ui.TextLayout
	wordTexts    []string
	offsets      []int
}

func (cache *fusionLineLayout) wordOffsets(words []lyrics.Word) []int {
	same := len(cache.wordTexts) == len(words)
	if same {
		for index, word := range words {
			if cache.wordTexts[index] != word.Text {
				same = false
				break
			}
		}
	}
	if !same {
		cache.wordTexts = make([]string, len(words))
		for index, word := range words {
			cache.wordTexts[index] = word.Text
		}
		cache.offsets = fusionWordOffsets(cache.text, words)
	}
	return cache.offsets
}

func (cache *fusionLineLayout) shape(text, family string, size, width float32) *ui.TextLayout {
	if cache.layout != nil && cache.text == text && cache.family == family && cache.size == size && cache.width == width {
		return cache.layout
	}
	font := ui.Font{Family: family, Size: size, Weight: 400}
	layout := ui.ShapeText(text, font, 0)
	measured, _ := layout.Size()
	if measured > width {
		font.Size = max(13, size*width/measured)
		layout = ui.ShapeText(text, font, 0)
	}
	*cache = fusionLineLayout{text: text, family: family, size: size, width: width, layout: layout}
	return layout
}
