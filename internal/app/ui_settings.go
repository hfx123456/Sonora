package app

import (
	"cmp"
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/spotify"
)

// openSettings goes to the settings page. The main window comes up first,
// for the menu's sake: its accelerators reach the app while it lies hidden.
func (a *app) openSettings() {
	a.showMain()
	a.open(route{page: pageSettings})
}

// changed applies the settings everywhere and keeps them.
func (a *app) changed() {
	a.settings.save()
	a.settings.applyAppearance()
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	a.syncMiniPlayer()
	a.redraw()
}

// toggleAppearance switches between dark and light mode, keeps the choice, and
// applies it across the windows.
func (a *app) toggleAppearance() {
	if a.pal.dark {
		a.settings.Appearance = "light"
	} else {
		a.settings.Appearance = "dark"
	}
	a.changed()
}

// settingsPage is the settings, a page of the main window like the others.
// The theme and the palette are the window's, which view set.
func (a *app) settingsPage(c *ui.Context) {
	p := a.pal
	s := &a.settings

	// Tinted as the window the settings had to themselves, so their cards
	// stand from the page as they did there.
	top, bottom := a.insets(c)
	scroll := ui.Scroll(c.Key("settings")).TrackScroll(&a.pageScroll).Grow(1).
		Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0).Gap(8)
	if !a.glassEnabled() {
		scroll.Background(p.sidebar)
	}
	scroll.Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		group := func(title string, rows func()) {
			ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(p.muted).Margin(14, 4, 4, 4)
			card := ui.Column(c).Radius(12).Dividers(1, p.hairline)
			if a.glassEnabled() {
				card.Material(a.liquidGlass(false, ui.Color{}))
			} else {
				card.Background(p.bg).Border(1, p.hairline)
			}
			card.Children(rows)
		}
		row := func(label, desc string, control func()) {
			ui.Row(c).Padding(12, 16).Gap(16).AlignItems(ui.Center).MinHeight(48).Children(func() {
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, label).FontSize(13.5).FontWeight(500)
					if desc != "" {
						ui.Text(c, desc).FontSize(12).TextColor(p.muted).LineHeight(1.4)
					}
				})
				control()
			})
		}

		accountBadge := func(label string, primary bool) {
			bg, fg := p.hover, p.muted
			if primary {
				bg, fg = p.accent.Alpha(0.14), p.accent
			}
			ui.Box(c).Padding(2, 7).Radius(999).Background(bg).Shrink(0).Children(func() {
				ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(fg).SingleLine()
			})
		}

		group("账号", func() {
			if a.profile == nil {
				row("Spotify 未登录", "主账号 · 登录 Spotify 后可播放 Spotify 曲库，并作为网易云无版权曲目的自动回退", func() {
					// In the main window already, which the login
					// window opens over.
					if ui.PrimaryButton(c.Key("login"), "登录").Clicked() {
						a.openLogin()
					}
				})
			} else {
				prof := a.profile
				ui.Row(c).Padding(12, 16).Gap(12).AlignItems(ui.Center).Children(func() {
					a.profileAvatar(c, prof, 36)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, prof.Nickname).FontSize(13.5).FontWeight(600).SingleLine()
							accountBadge("主账号", true)
						})
						ui.Text(c, cmp.Or(prof.Email, "Spotify")).FontSize(12).TextColor(p.muted)
					})
					if ui.Button(c.Key("logout"), "退出登录").Clicked() {
						a.signOut()
					}
				})
			}

			neLoggedIn := a.settings.NetEaseUserID > 0 && a.settings.neteaseCookie() != ""
			if !neLoggedIn {
				desc := "子账号 · 扫码登录后自动同步你的网易云歌单到侧栏「网易云歌单」，也可随时加入混合歌单"
				if a.netease.err != "" {
					desc = a.netease.err
				} else if a.netease.logging && a.netease.status != "" {
					desc = a.netease.status
				}
				row("网易云音乐未登录", desc, func() {
					label := "登录"
					if a.netease.logging {
						label = "等待扫码…"
					}
					if ui.PrimaryButton(c.Key("settings-netease-login"), label).Disabled(a.netease.logging).Clicked() {
						a.openNetEaseLogin()
					}
				})
			} else {
				name := cmp.Or(a.settings.NetEaseNickname, "网易云用户")
				sub := fmt.Sprintf("网易云音乐 · 已同步 %d 个歌单", len(a.neteaseLists))
				if a.netease.playlistsLoading {
					sub = "网易云音乐 · 正在同步歌单…"
				} else if a.netease.playlistsErr != "" {
					sub = a.netease.playlistsErr
				}
				ui.Row(c).Padding(12, 16).Gap(12).AlignItems(ui.Center).Children(func() {
					a.profileAvatar(c, &spotify.Profile{
						Nickname:    name,
						AvatarURL:   a.settings.NetEaseAvatarURL,
						AvatarColor: 0xC20C0C,
					}, 36)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, name).FontSize(13.5).FontWeight(600).SingleLine()
							accountBadge("子账号", false)
						})
						ui.Text(c, sub).FontSize(12).TextColor(p.muted)
					})
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						if ui.Button(c.Key("settings-netease-refresh"), "刷新歌单").Disabled(a.netease.playlistsLoading).Clicked() {
							a.loadNetEasePlaylists()
						}
						if ui.Button(c.Key("settings-netease-logout"), "退出登录").Clicked() {
							a.signOutNetEase()
						}
					})
				})
			}

			qqLoggedIn := a.settings.QQUIN != "" && a.settings.qqCookie() != ""
			if !qqLoggedIn {
				desc := "子账号 · 扫码登录后自动同步你的 QQ 音乐歌单到侧栏「QQ 音乐歌单」，也可随时加入混合歌单"
				if a.qq.err != "" {
					desc = a.qq.err
				} else if a.qq.logging && a.qq.status != "" {
					desc = a.qq.status
				}
				row("QQ 音乐未登录", desc, func() {
					label := "登录"
					if a.qq.logging {
						label = "等待扫码…"
					}
					if ui.PrimaryButton(c.Key("settings-qq-login"), label).Disabled(a.qq.logging).Clicked() {
						a.openQQLogin()
					}
				})
			} else {
				name := cmp.Or(a.settings.QQNickname, "QQ音乐用户")
				sub := fmt.Sprintf("QQ 音乐 · 已同步 %d 个歌单", len(a.qqLists))
				if a.qq.playlistsLoading {
					sub = "QQ 音乐 · 正在同步歌单…"
				} else if a.qq.playlistsErr != "" {
					sub = a.qq.playlistsErr
				}
				ui.Row(c).Padding(12, 16).Gap(12).AlignItems(ui.Center).Children(func() {
					a.profileAvatar(c, &spotify.Profile{
						Nickname:    name,
						AvatarURL:   a.settings.QQAvatarURL,
						AvatarColor: 0x31C27C,
					}, 36)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, name).FontSize(13.5).FontWeight(600).SingleLine()
							accountBadge("子账号", false)
						})
						ui.Text(c, sub).FontSize(12).TextColor(p.muted)
					})
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						if ui.Button(c.Key("settings-qq-refresh"), "刷新歌单").Disabled(a.qq.playlistsLoading).Clicked() {
							a.loadQQPlaylists()
						}
						if ui.Button(c.Key("settings-qq-logout"), "退出登录").Clicked() {
							a.signOutQQ()
						}
					})
				})
			}
		})

		group("混合歌单云同步", func() {
			row("GitHub Token", "填入带 gist 权限的 GitHub Token（各设备填同一个即可自动发现并合并私密 Gist）", func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					in := ui.TextInput(c.Key("gist-sync-token"), &a.gistSync.tokenInput).Password().Placeholder("ghp_...").Label("GitHub Token").Width(200)
					if in.Submitted() {
						a.saveHybridGistToken()
					}
					label := "保存并同步"
					if a.gistSync.syncing {
						label = "同步中…"
					}
					if ui.PrimaryButton(c.Key("gist-sync-save"), label).Disabled(a.gistSync.syncing).Clicked() {
						a.saveHybridGistToken()
					}
				})
			})
			hasToken := a.settings.gistSyncToken() != ""
			row("同步状态", a.hybridGistSyncSummary(), func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if ui.Button(c.Key("gist-sync-now"), "立即同步").Disabled(a.gistSync.syncing || !hasToken).Clicked() {
						a.syncHybridPlaylists(true)
					}
					if hasToken {
						if ui.Button(c.Key("gist-sync-clear"), "关闭同步").Clicked() {
							a.clearHybridGistSync()
						}
					}
				})
			})
		})

		// Only on macOS, the one with a notch player.
		if a.notch != nil {
			group("刘海播放器", func() {
				row("显示刘海播放器", "在屏幕顶部的刘海处显示迷你播放器，鼠标悬停即可展开", func() {
					if ui.Switch(c.Key("notch"), &s.Notch).Label("显示刘海播放器").Changed() {
						a.changed()
					}
				})
				row("播放时显示实时活动", "在刘海两侧显示封面与音频波形，可能遮挡刘海旁的菜单栏图标", func() {
					if ui.Switch(c.Key("activity"), &s.NotchActivity).Label("播放时显示实时活动").Disabled(!s.Notch).Changed() {
						a.changed()
					}
				})
				row("在无刘海的屏幕上常驻显示", "关闭时，将鼠标移至屏幕顶部中央即可唤出，不会遮挡菜单栏", func() {
					if ui.Switch(c.Key("virtual"), &s.NotchVirtual).Label("在无刘海的屏幕上常驻显示").Disabled(!s.Notch).Changed() {
						a.changed()
					}
				})
			})
		}

		group("外观", func() {
			row("外观", "", func() {
				modes := []string{"system", "light", "dark"}
				i := 0
				for k, m := range modes {
					if m == s.Appearance {
						i = k
					}
				}
				if segmented(c.Key("appearance"), &i, "跟随系统", "浅色", "深色") {
					s.Appearance = modes[i]
					a.changed()
				}
			})
			row("侧栏歌单视图", "", func() {
				i := 0
				if s.MyPlaylistGrid {
					i = 1
				}
				if segmented(c.Key("my-playlist-grid"), &i, "列表", "网格") {
					s.MyPlaylistGrid = i == 1
					a.changed()
				}
			})
			row("列表显示歌曲封面", "在歌单、我喜欢的音乐和本地与云盘音乐中显示每首歌的专辑封面", func() {
				if ui.Switch(c.Key("playlist-track-covers"), &s.PlaylistTrackCovers).Label("列表显示歌曲封面").Changed() {
					a.changed()
				}
			})
			strengthPct := int(math.Round(min(max(s.GlassStrength, 0), 1) * 100))
			row("液态玻璃", "启用 iOS 风格液态玻璃折射与磨砂质感，并调节强度", func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("%d%%", strengthPct)).FontSize(12.5).FontFeatures("tnum").TextColor(p.muted).Width(36)
					if ui.Slider(c.Key("glass-strength"), &s.GlassStrength, 0, 1).Label("玻璃强度").Width(140).Disabled(!s.Glass).Changed() {
						a.changed()
					}
					if ui.Switch(c.Key("glass"), &s.Glass).Label("液态玻璃").Changed() {
						a.changed()
					}
				})
			})
			row("开机动画", "冷启动时播放音符飘落入场动画；开启系统「减少动态效果」时自动跳过", func() {
				if ui.Switch(c.Key("startup-animation"), &s.StartupAnimation).Label("开机动画").Changed() {
					a.changed()
				}
			})
			row("进度条样式", "主界面底栏、播放页与迷你播放器进度条同步切换（极光扫光 / 律动声波 / 呼吸光珠 / 星尘光点等）", func() {
				labels := make([]string, len(progressStyleOptions))
				for i, opt := range progressStyleOptions {
					labels[i] = opt.label
				}
				chosen := progressStyleLabel(s.effectiveProgressStyle())
				if ui.Select(c.Key("progress-style"), &chosen, labels).Label("进度条样式").Width(140).Changed() {
					a.setProgressStyle(progressStyleIDByLabel(chosen))
				}
			})
		})

		group("搜索", func() {
			row("显示艺人", "关闭后在 Spotify 搜索结果页中隐藏「艺人」区块", func() {
				show := !s.SearchHideArtists
				ui.Switch(c.Key("search-show-artists"), &show).Label("Spotify 搜索显示艺人").OnClick(func() {
					s.SearchHideArtists = !show
					s.save()
					a.redraw()
				})
			})
			row("显示专辑", "关闭后在 Spotify 搜索结果页中隐藏「专辑」区块", func() {
				show := !s.SearchHideAlbums
				ui.Switch(c.Key("search-show-albums"), &show).Label("Spotify 搜索显示专辑").OnClick(func() {
					s.SearchHideAlbums = !show
					s.save()
					a.redraw()
				})
			})
			row("显示歌单", "关闭后在 Spotify 搜索结果页中隐藏「歌单」区块", func() {
				show := !s.SearchHidePlaylists
				ui.Switch(c.Key("search-show-playlists"), &show).Label("Spotify 搜索显示歌单").OnClick(func() {
					s.SearchHidePlaylists = !show
					s.save()
					a.redraw()
				})
			})
			row("显示播客", "关闭后在 Spotify 搜索结果页中隐藏「播客」区块", func() {
				show := !s.SearchHideShows
				ui.Switch(c.Key("search-show-shows"), &show).Label("Spotify 搜索显示播客").OnClick(func() {
					s.SearchHideShows = !show
					s.save()
					a.redraw()
				})
			})
		})

		group("歌词", func() {
			row("中文歌词字体", "单独设置中文原词和中文译文的字体；优先列出本机常见中文字体", func() {
				selected := s.FusionChineseFont
				if selected == "" {
					selected = fusionFollowFontLabel
				}
				if ui.Select(c.Key("fusion-chinese-font"), &selected, fusionChineseFontChoices(s.FusionChineseFont)).Label("中文歌词字体").Width(200).Changed() {
					if selected == fusionFollowFontLabel {
						selected = ""
					}
					s.FusionChineseFont = selected
					s.save()
					a.redraw()
				}
			})
			row("歌词字体", "应用于双语歌词面板、桌面歌词和词岛；缺少的文字会自动使用系统字体", func() {
				selected := s.FusionFont
				if selected == "" {
					selected = fusionDefaultFontLabel
				}
				if ui.Select(c.Key("fusion-font"), &selected, fusionFontChoices(s.FusionFont)).Label("歌词字体").Width(200).Changed() {
					if selected == fusionDefaultFontLabel {
						selected = ""
					}
					s.FusionFont = selected
					s.save()
					a.redraw()
				}
			})
		})

		group("窗口", func() {
			row("关闭窗口时退出", "关掉后音乐停止；不打开时，关闭窗口只是收起，音乐接着放", func() {
				if ui.Switch(c.Key("quit-on-close"), &s.QuitOnClose).Label("关闭窗口时退出").Changed() {
					a.changed()
				}
			})
		})

		group("迷你播放器", func() {
			row("进入迷你模式", "收起主窗口并切入桌面悬浮迷你小窗（也可直接点击窗口右上角图标一键切换）", func() {
				miniOn := s.MiniPlayer
				if ui.Switch(c.Key("mini-player"), &miniOn).Label("进入迷你模式").Changed() {
					if miniOn {
						a.enterMiniMode()
					} else {
						a.setMiniPlayerEnabled(false)
					}
				}
			})
			row("迷你播放器样式", "紧凑长条平时极简、悬停切换播控；封面卡片采用渐变融底一体布局，自动同步应用浅色/黑夜外观", func() {
				i := 0
				if s.effectiveMiniStyle() == miniStyleCard {
					i = 1
				}
				if segmented(c.Key("mini-style"), &i, "紧凑长条", "封面卡片") {
					if i == 1 {
						s.MiniStyle = miniStyleCard
					} else {
						s.MiniStyle = miniStyleBar
					}
					a.changed()
				}
			})
			row("始终置顶", "开启后迷你播放器始终悬浮在其他窗口上方", func() {
				if ui.Switch(c.Key("mini-top"), &s.MiniAlwaysOnTop).Label("始终置顶").Changed() {
					a.changed()
				}
			})
		})

		group("全局快捷键", func() {
			for _, act := range hotkeyActions {
				desc := ""
				if a.hotkeyErr[act.id] {
					desc = "被占用了，换一个"
				}
				row(act.label, desc, func() { a.hotkeyButton(c, act.id, act.label) })
			}
		})
		ui.Text(c, "在其他应用里也能用。点按钮后按下组合键（要带 "+hotkeyLabel("Ctrl")+"、"+hotkeyLabel("Alt")+" 或 "+hotkeyLabel("Super")+"），Esc 取消").
			FontSize(12).TextColor(p.muted).LineHeight(1.4).Margin(2, 4, 0, 4)

		group("网络", func() {
			desc := "留空跟随系统代理；可填 http、https 或 socks5 代理，如 127.0.0.1:7890" + webProxyNote
			if a.proxyErr != "" {
				desc = a.proxyErr
			}
			row("代理", desc, func() {
				in := ui.TextInput(c.Key("proxy"), &a.proxyText).Placeholder("跟随系统").Label("代理地址").Width(200).Error(a.proxyErr)
				// Set as Enter is pressed or the field is left, not as each
				// key is typed, a port half written.
				if in.Submitted() || a.proxyTyping && !in.Focused() {
					a.setProxy()
				}
				a.proxyTyping = in.Focused()
			})
		})

		group("实验性功能", func() {
			row("烟雾背景", "播放页的背景化作封面色调的烟雾，缓缓升起，随低音起伏；仍在打磨，会多用一些电量", func() {
				if ui.Switch(c.Key("fog"), &s.Fog).Label("烟雾背景").Changed() {
					if s.Fog {
						s.Flow = false
					}
					a.changed()
				}
			})
			row("流光背景", "播放页从专辑封面取色，让光带缓缓流动，换歌时柔和过渡，暂停后逐渐停住", func() {
				if ui.Switch(c.Key("flow"), &s.Flow).Label("流光背景").Changed() {
					if s.Flow {
						s.Fog = false
					}
					a.changed()
				}
			})
		})

		group("缓存", func() {
			row("歌单信息缓存", "自动缓存所有自建和收藏歌单；本机加歌后立即更新，其他设备的改动约每 5 分钟同步", func() {
				label := "已开启"
				if a.playlistSync.active != "" {
					label = "正在同步"
				}
				ui.Text(c, label).FontSize(12).TextColor(p.muted)
			})
			row("歌曲缓存", "听过的歌曲（加密的）保存在本机，再次播放更快、不耗流量，但仍要联网授权；"+a.cacheUsage(), func() {
				labels := make([]string, len(cacheLimits))
				chosen := cacheLimits[2].label
				for i, l := range cacheLimits {
					labels[i] = l.label
					if l.mb == s.CacheMB {
						chosen = l.label
					}
				}
				if ui.Select(c.Key("cache"), &chosen, labels).Label("歌曲缓存").Width(150).Changed() {
					for _, l := range cacheLimits {
						if l.label == chosen {
							s.CacheMB = l.mb
						}
					}
					s.save()
					a.applyCacheLimit()
				}
			})
			row("清除缓存", "删除保存在本机的全部歌曲", func() {
				if ui.Button(c.Key("clear-cache"), "清除").Disabled(a.cacheUsed <= 0).Clicked() {
					a.clearCache()
				}
			})
		})

		group("关于", func() { a.aboutRows(c, row) })
	})
}
