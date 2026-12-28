package app

import (
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	floatingMenuPad       = 18
	floatingMenuMinWidth  = 168
	floatingMenuMaxWidth  = 280
	floatingMenuMaxHeight = 560
)

// floatingMenuItem describes one row (or separator) in a popup menu shared by
// floating frameless windows (Mini Player, Desktop Lyrics) and standard ui.Menu.
type floatingMenuItem struct {
	label     string
	checked   bool
	checkable bool
	disabled  bool
	separator bool
	onClick   func()
	submenu   []floatingMenuItem
}

// populateUIMenu feeds floatingMenuItem entries into a MyGo ui.Menu so main
// window menus and headless tests share the exact same item definitions.
func populateUIMenu(m *ui.Menu, items []floatingMenuItem) {
	for _, it := range items {
		if it.separator {
			m.Separator()
			continue
		}
		if len(it.submenu) > 0 {
			sub := it.submenu
			subItem := m.Submenu(it.label, func(sm *ui.Menu) {
				populateUIMenu(sm, sub)
			})
			if it.disabled {
				subItem.Disabled(true)
			}
			continue
		}
		entry := m.Item(it.label)
		if it.checkable {
			entry.Checked(it.checked)
		}
		if it.disabled {
			entry.Disabled(true)
		}
		if entry.Chosen() && it.onClick != nil {
			it.onClick()
		}
	}
}

type floatingMenuSession struct {
	app         *app
	parent      *mygo.Window
	alwaysOnTop bool
	items       []floatingMenuItem
	rowHandles  []ui.Handle

	rootWin *mygo.Window
	subWin  *mygo.Window

	hiRoot     int
	subIdx     int
	hiSub      int
	inSub      bool
	rootScroll ui.ScrollState
	subScroll  ui.ScrollState

	rootPtrInit bool
	rootLastPtr [2]float32
	rootLastOver bool
	subPtrInit  bool
	subLastPtr  [2]float32
	subLastOver bool

	closeSubTimer *time.Timer
	subHovered    bool
	onClose       func()
	closed        bool
}

func (a *app) floatingMenuOpenFor(parent *mygo.Window) bool {
	return a.floatMenu != nil && !a.floatMenu.closed && a.floatMenu.parent == parent
}

func (a *app) closeFloatingMenuFor(parent *mygo.Window) {
	if a.floatMenu != nil && (parent == nil || a.floatMenu.parent == parent) {
		a.closeFloatingMenu()
	}
}

func (a *app) closeFloatingMenu() {
	s := a.floatMenu
	if s == nil {
		return
	}
	a.floatMenu = nil
	s.close()
}

func (s *floatingMenuSession) close() {
	if s.closed {
		return
	}
	s.closed = true
	s.stopSubTimer()
	if s.subWin != nil {
		w := s.subWin
		s.subWin = nil
		w.Close()
	}
	if s.rootWin != nil {
		w := s.rootWin
		s.rootWin = nil
		w.Close()
	}
	if s.onClose != nil {
		fn := s.onClose
		s.onClose = nil
		fn()
	}
}

func (s *floatingMenuSession) stopSubTimer() {
	if s.closeSubTimer != nil {
		s.closeSubTimer.Stop()
		s.closeSubTimer = nil
	}
}

func (s *floatingMenuSession) closeSubmenu() {
	s.stopSubTimer()
	s.subIdx = -1
	s.hiSub = -1
	s.inSub = false
	s.subHovered = false
	if s.subWin != nil {
		w := s.subWin
		s.subWin = nil
		w.Close()
	}
	if s.rootWin != nil {
		s.rootWin.Invalidate()
	}
}

func (s *floatingMenuSession) scheduleCloseSubmenu() {
	s.stopSubTimer()
	if s.subIdx < 0 {
		return
	}
	idx := s.subIdx
	s.closeSubTimer = time.AfterFunc(140*time.Millisecond, func() {
		s.app.post(func() {
			if s.closed || s.subIdx != idx || s.subHovered || s.hiRoot == idx {
				return
			}
			s.closeSubmenu()
		})
	})
}

func (s *floatingMenuSession) openSubmenu(idx int, rowBounds ui.Rect, focusFirst bool) {
	if s.closed || idx < 0 || idx >= len(s.items) {
		return
	}
	sub := s.items[idx].submenu
	if len(sub) == 0 || s.items[idx].disabled {
		s.closeSubmenu()
		return
	}
	s.stopSubTimer()
	if s.subIdx == idx && s.subWin != nil {
		if focusFirst {
			s.inSub = true
			s.hiSub = firstEnabledMenuIndex(sub)
			s.subWin.Invalidate()
		}
		return
	}
	if s.subWin != nil {
		w := s.subWin
		s.subWin = nil
		w.Close()
	}
	s.subIdx = idx
	s.inSub = focusFirst
	s.hiSub = -1
	if focusFirst {
		s.hiSub = firstEnabledMenuIndex(sub)
	}
	s.subScroll = ui.ScrollState{}
	s.subHovered = false
	s.subPtrInit = false
	s.subLastPtr = [2]float32{}
	s.subLastOver = false
	if s.rootWin == nil {
		return
	}

	// Align submenu card horizontally 4 DIPs outside the root card and
	// vertically so its first row matches rowBounds.Y.
	anchor := mygo.Rectangle{
		X:      int(math.Round(float64(rowBounds.X))) - 5,
		Y:      int(math.Round(float64(rowBounds.Y))) - floatingMenuPad - 5,
		Width:  int(math.Round(float64(rowBounds.W))) + 10,
		Height: int(math.Round(float64(rowBounds.H))) + 10,
	}
	w := mygo.NewFlyout(mygo.FlyoutOptions{
		Parent:     s.rootWin,
		Anchor:     anchor,
		Placement:  mygo.PlacementRightStart,
		Gap:        -floatingMenuPad + 4,
		Width:      floatingMenuMinWidth + floatingMenuPad*2,
		Height:     120,
		FitContent: true,
		MinWidth:   floatingMenuMinWidth + floatingMenuPad*2,
		MaxWidth:   floatingMenuMaxWidth + floatingMenuPad*2,
		MaxHeight:  floatingMenuMaxHeight + floatingMenuPad*2,
		Focusable:  false,
		Hidden:     true,
		Content:    ui.View(s.subView),
	})
	if s.alwaysOnTop {
		w.SetAlwaysOnTop(true)
	}
	w.OnClose(func(*mygo.CloseEvent) {
		if s.subWin == w {
			s.subWin = nil
			s.subIdx = -1
			s.hiSub = -1
			s.inSub = false
		}
	})
	s.subWin = w
	w.ShowInactive()
	s.rootWin.Invalidate()
}

func (s *floatingMenuSession) activateItem(it floatingMenuItem) {
	if it.disabled || it.separator || len(it.submenu) > 0 {
		return
	}
	fn := it.onClick
	if s.app != nil && s.app.floatMenu == s {
		s.app.closeFloatingMenu()
	} else {
		s.close()
	}
	if fn != nil {
		if s.app != nil {
			s.app.post(fn)
		} else {
			fn()
		}
	}
}

func (a *app) openFloatingMenu(parent *mygo.Window, anchor mygo.Rectangle, placement mygo.Placement, gap int, alwaysOnTop bool, items []floatingMenuItem, onClose func()) {
	if parent == nil || len(items) == 0 {
		if onClose != nil {
			onClose()
		}
		return
	}
	a.closeFloatingMenu()

	s := &floatingMenuSession{
		app:         a,
		parent:      parent,
		alwaysOnTop: alwaysOnTop,
		items:       items,
		rowHandles:  make([]ui.Handle, len(items)),
		hiRoot:      -1,
		subIdx:      -1,
		hiSub:       -1,
		onClose:     onClose,
	}
	a.floatMenu = s

	w := mygo.NewFlyout(mygo.FlyoutOptions{
		Parent:     parent,
		Anchor:     anchor,
		Placement:  placement,
		Gap:        gap,
		Width:      floatingMenuMinWidth + floatingMenuPad*2,
		Height:     160,
		FitContent: true,
		MinWidth:   floatingMenuMinWidth + floatingMenuPad*2,
		MaxWidth:   floatingMenuMaxWidth + floatingMenuPad*2,
		MaxHeight:  floatingMenuMaxHeight + floatingMenuPad*2,
		Focusable:  true,
		Hidden:     true,
		Content:    ui.View(s.rootView),
	})
	if alwaysOnTop {
		w.SetAlwaysOnTop(true)
	}
	w.OnClose(func(*mygo.CloseEvent) {
		if a.floatMenu == s {
			a.floatMenu = nil
		}
		s.rootWin = nil
		s.close()
	})
	s.rootWin = w
	w.Show()
}

func (a *app) openFloatingContextMenuAt(parent *mygo.Window, winX, winY float32, alwaysOnTop bool, items []floatingMenuItem, onClose func()) {
	anchor := mygo.Rectangle{
		X: int(math.Round(float64(winX))) - floatingMenuPad,
		Y: int(math.Round(float64(winY))),
	}
	a.openFloatingMenu(parent, anchor, mygo.PlacementBottomStart, -floatingMenuPad, alwaysOnTop, items, onClose)
}

func (a *app) openFloatingMenuFromRect(parent *mygo.Window, r ui.Rect, alwaysOnTop bool, items []floatingMenuItem, onClose func()) {
	anchor := mygo.Rectangle{
		X:      int(math.Round(float64(r.X))) - floatingMenuPad,
		Y:      int(math.Round(float64(r.Y))),
		Width:  int(math.Round(float64(r.W))) + floatingMenuPad*2,
		Height: int(math.Round(float64(r.H))),
	}
	a.openFloatingMenu(parent, anchor, mygo.PlacementBottomStart, -floatingMenuPad+4, alwaysOnTop, items, onClose)
}

// bindFloatingContextMenu intercepts secondary clicks on el (and its children)
// and opens the unified Sonora floating menu flyout anchored at the click point.
func (a *app) bindFloatingContextMenu(c *ui.Context, el ui.Element, handle *ui.Handle, parent *mygo.Window, alwaysOnTop bool, build func() []floatingMenuItem, onOpen, onClose func()) {
	el.Bind(handle)
	el.ObserveInput(func(ev ui.InputEvent) {
		isContextClick := false
		if runtime.GOOS == "darwin" {
			isContextClick = ev.Kind == ui.InputPointerDown && (ev.Button == 1 || (ev.Button == 0 && ev.Mods&ui.Ctrl != 0))
		} else {
			isContextClick = ev.Kind == ui.InputPointerUp && ev.Button == 1 && !ev.Canceled
		}
		if !isContextClick {
			return
		}
		b := handle.Bounds(c)
		wx, wy := b.X+ev.X, b.Y+ev.Y
		a.post(func() {
			if onOpen != nil {
				onOpen()
			}
			a.openFloatingContextMenuAt(parent, wx, wy, alwaysOnTop, build(), onClose)
		})
	})
}

func (s *floatingMenuSession) rootView(c *ui.Context) {
	s.handleKeys(c)
	s.renderMenu(c, s.items, true)
}

func (s *floatingMenuSession) subView(c *ui.Context) {
	if s.subIdx < 0 || s.subIdx >= len(s.items) {
		c.Root().Background(ui.Transparent)
		return
	}
	s.renderMenu(c, s.items[s.subIdx].submenu, false)
}

func (s *floatingMenuSession) handleKeys(c *ui.Context) {
	c.OnShortcut(0, ui.KeyEscape, func() {
		if s.subIdx >= 0 {
			s.closeSubmenu()
			return
		}
		if s.app != nil && s.app.floatMenu == s {
			s.app.closeFloatingMenu()
		} else {
			s.close()
		}
	})
	c.OnShortcut(0, ui.KeyDown, func() {
		if s.inSub && s.subIdx >= 0 && s.subIdx < len(s.items) {
			s.hiSub = stepEnabledMenuIndex(s.items[s.subIdx].submenu, s.hiSub, 1)
			if s.subWin != nil {
				s.subWin.Invalidate()
			}
			return
		}
		s.hiRoot = stepEnabledMenuIndex(s.items, s.hiRoot, 1)
		if s.subIdx >= 0 && s.subIdx != s.hiRoot {
			s.closeSubmenu()
		}
	})
	c.OnShortcut(0, ui.KeyUp, func() {
		if s.inSub && s.subIdx >= 0 && s.subIdx < len(s.items) {
			s.hiSub = stepEnabledMenuIndex(s.items[s.subIdx].submenu, s.hiSub, -1)
			if s.subWin != nil {
				s.subWin.Invalidate()
			}
			return
		}
		s.hiRoot = stepEnabledMenuIndex(s.items, s.hiRoot, -1)
		if s.subIdx >= 0 && s.subIdx != s.hiRoot {
			s.closeSubmenu()
		}
	})
	c.OnShortcut(0, ui.KeyRight, func() {
		if !s.inSub && s.hiRoot >= 0 && s.hiRoot < len(s.items) && len(s.items[s.hiRoot].submenu) > 0 && !s.items[s.hiRoot].disabled {
			idx := s.hiRoot
			rb := s.rowHandles[idx].Bounds(c)
			if s.app != nil {
				s.app.post(func() { s.openSubmenu(idx, rb, true) })
			} else {
				s.openSubmenu(idx, rb, true)
			}
		}
	})
	c.OnShortcut(0, ui.KeyLeft, func() {
		if s.inSub {
			s.closeSubmenu()
		}
	})
	activate := func() {
		if s.inSub && s.subIdx >= 0 && s.subIdx < len(s.items) {
			sub := s.items[s.subIdx].submenu
			if s.hiSub >= 0 && s.hiSub < len(sub) {
				s.activateItem(sub[s.hiSub])
			}
			return
		}
		if s.hiRoot >= 0 && s.hiRoot < len(s.items) {
			it := s.items[s.hiRoot]
			if len(it.submenu) > 0 && !it.disabled {
				idx := s.hiRoot
				rb := s.rowHandles[idx].Bounds(c)
				if s.app != nil {
					s.app.post(func() { s.openSubmenu(idx, rb, true) })
				} else {
					s.openSubmenu(idx, rb, true)
				}
				return
			}
			s.activateItem(it)
		}
	}
	c.OnShortcut(0, ui.KeyEnter, activate)
	c.OnShortcut(0, ui.KeySpace, activate)
}

func (s *floatingMenuSession) renderMenu(c *ui.Context, items []floatingMenuItem, isRoot bool) {
	t := *c.Theme()
	pal := paletteFor(&t)
	t.Accent, t.AccentText = pal.accent, pal.onAccent
	t.Font = appFont
	c.SetTheme(&t)
	c.Root().Background(ui.Transparent)

	var (
		surfaceTop ui.Color
		surfaceBot ui.Color
		shadowCol  ui.Color
		sepCol     ui.Color
	)
	if pal.dark {
		surfaceTop = ui.RGBA(44, 44, 48, 0.97)
		surfaceBot = ui.RGBA(36, 36, 40, 0.97)
		shadowCol = ui.RGBA(0, 0, 0, 0.48)
		sepCol = ui.RGBA(255, 255, 255, 0.12)
	} else {
		surfaceTop = ui.RGBA(255, 255, 255, 0.97)
		surfaceBot = ui.RGBA(247, 247, 250, 0.97)
		shadowCol = ui.RGBA(0, 0, 0, 0.16)
		sepCol = ui.RGBA(0, 0, 0, 0.09)
	}

	hasMarks := false
	for _, it := range items {
		if !it.separator && (it.checkable || it.checked) {
			hasMarks = true
			break
		}
	}

	const rad float32 = 14
	wrap := ui.Box(c.Key("float-menu-wrap")).Padding(floatingMenuPad)
	px, py, over := wrap.PointerPosition()
	if !isRoot {
		wasSubHovered := s.subHovered
		s.subHovered = wrap.Hovered()
		if s.subHovered {
			s.stopSubTimer()
		}
		if s.subHovered != wasSubHovered && s.rootWin != nil {
			s.rootWin.Invalidate()
		}
	}
	wrap.Children(func() {
		shell := ui.Box(c.Key("float-menu-shell")).Radius(rad).Shadow(0, 6, 16, -4, shadowCol)
		shell.Children(func() {
			scrollState := &s.rootScroll
			if !isRoot {
				scrollState = &s.subScroll
			}
			card := ui.Scroll(c.Key("float-menu-card")).
				TrackScroll(scrollState).
				MinWidth(floatingMenuMinWidth).MaxWidth(floatingMenuMaxWidth).MaxHeight(floatingMenuMaxHeight).
				Padding(5).Gap(1).Radius(rad).Clip().
				Font(appFont).FontSize(13).TextColor(pal.text).
				Draw(func(pt *ui.Painter, r ui.Rect) {
					pt.FillGradient(r, ui.LinearGradient{
						Angle: 180,
						From:  surfaceTop,
						To:    surfaceBot,
					}, rad)
					drawMiniSoftRim(pt, r, rad, pal.dark, false)
				})
			card.Children(func() {
				// Phase 1: create all rows first and read their hover state before
				// styling any row, so moving the pointer never paints two items
				// highlighted in the same frame.
				rows := make([]ui.Element, len(items))
				hoveredIdx := -1
				for i, it := range items {
					if it.separator {
						ui.Box(c.Key(i)).Height(1).Margin(4, 8).Background(sepCol).Shrink(0)
						continue
					}
					row := ui.ButtonBase(c.Key(i)).Row().
						AlignItems(ui.Center).Gap(8).Padding(6, 10).Radius(8).Shrink(0).
						FocusRing(false).Label(it.label).Disabled(it.disabled)
					if isRoot && i < len(s.rowHandles) {
						row.Bind(&s.rowHandles[i])
					}
					if !it.disabled && row.Hovered() {
						hoveredIdx = i
					}
					rows[i] = row
				}

				ptrInit := &s.rootPtrInit
				lastPtr := &s.rootLastPtr
				lastOver := &s.rootLastOver
				if !isRoot {
					ptrInit = &s.subPtrInit
					lastPtr = &s.subLastPtr
					lastOver = &s.subLastOver
				}
				pointerMoved := false
				if !*ptrInit {
					*ptrInit = true
					*lastPtr = [2]float32{px, py}
					*lastOver = over
					if hoveredIdx >= 0 {
						pointerMoved = true
					}
				} else if over != *lastOver || (over && (px != lastPtr[0] || py != lastPtr[1])) {
					pointerMoved = true
					*lastPtr = [2]float32{px, py}
					*lastOver = over
				}

				if pointerMoved {
					if isRoot {
						s.hiRoot = hoveredIdx
						if hoveredIdx >= 0 {
							s.inSub = false
							it := items[hoveredIdx]
							if len(it.submenu) > 0 {
								if s.subIdx != hoveredIdx {
									idx := hoveredIdx
									rb := s.rowHandles[idx].Bounds(c)
									if s.app != nil {
										s.app.post(func() { s.openSubmenu(idx, rb, false) })
									} else {
										s.openSubmenu(idx, rb, false)
									}
								} else {
									s.stopSubTimer()
								}
							} else if s.subIdx >= 0 {
								s.scheduleCloseSubmenu()
							}
						} else if s.subIdx >= 0 && !s.subHovered {
							s.scheduleCloseSubmenu()
						}
					} else {
						s.hiSub = hoveredIdx
						if hoveredIdx >= 0 {
							s.inSub = true
						}
					}
				}

				// Phase 2: style every row from the single settled highlight index.
				for i, it := range items {
					if it.separator {
						continue
					}
					row := rows[i]
					hasSub := len(it.submenu) > 0

					active := false
					subTrail := false
					if isRoot {
						if s.subIdx == i && (s.inSub || s.subHovered || s.hiRoot != i) {
							subTrail = true
						} else if s.hiRoot == i {
							active = true
						}
					} else {
						active = s.hiSub == i
					}

					fg := pal.text
					muted := pal.muted
					switch {
					case it.disabled:
						fg = pal.faint
						muted = pal.faint
						row.DimDisabled(false)
					case active:
						fg = pal.onAccent
						muted = pal.onAccent
						row.Background(pal.accent)
					case subTrail:
						row.Background(pal.hover)
					}
					row.TextColor(fg)

					row.Children(func() {
						if hasMarks {
							markCol := fg
							mark := ui.Box(c).Size(16, 16).Shrink(0)
							if it.checked {
								mark.Draw(func(p *ui.Painter, r ui.Rect) {
									var path ui.Path
									path.MoveTo(r.X+r.W*0.22, r.Y+r.H*0.52).
										LineTo(r.X+r.W*0.42, r.Y+r.H*0.71).
										LineTo(r.X+r.W*0.78, r.Y+r.H*0.31)
									p.StrokePath(&path, 1.5, markCol)
								})
							}
						}
						ui.Text(c, it.label).FontSize(13).TextColor(fg).SingleLine().Grow(1).Shrink(1).MinWidth(0)
						if hasSub {
							chevCol := muted
							ui.Box(c).Size(16, 16).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
								cx, cy, d := r.X+r.W/2, r.Y+r.H/2, r.W/8
								var path ui.Path
								path.MoveTo(cx-d, cy-2*d).LineTo(cx+d, cy).LineTo(cx-d, cy+2*d)
								p.StrokePath(&path, 1.5, chevCol)
							})
						}
					})

					if !it.disabled && row.Clicked() {
						if hasSub {
							if isRoot {
								idx := i
								rb := s.rowHandles[idx].Bounds(c)
								if s.app != nil {
									s.app.post(func() { s.openSubmenu(idx, rb, true) })
								} else {
									s.openSubmenu(idx, rb, true)
								}
							}
						} else {
							s.activateItem(it)
						}
					}
				}
			})
		})
	})
}

func firstEnabledMenuIndex(items []floatingMenuItem) int {
	for i, it := range items {
		if !it.separator && !it.disabled {
			return i
		}
	}
	return -1
}

func stepEnabledMenuIndex(items []floatingMenuItem, cur, delta int) int {
	n := len(items)
	if n == 0 {
		return -1
	}
	start := cur
	if start < 0 || start >= n {
		if delta > 0 {
			start = -1
		} else {
			start = n
		}
	}
	for step := 1; step <= n; step++ {
		i := ((start+delta*step)%n + n) % n
		if !items[i].separator && !items[i].disabled {
			return i
		}
	}
	return -1
}
