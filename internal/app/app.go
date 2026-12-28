package app

import (
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/localmusic"
	"vinyl/internal/player"
	"vinyl/internal/qtweb"
	"vinyl/internal/spotify"
)

type searchSource int

const (
	searchSourceSpotify searchSource = iota
	searchSourceNetEase
	searchSourceQQ
)

type searchExternalState struct {
	query   string
	loading bool
	loaded  bool
	err     string
	tracks  []spotify.Track
}

type searchTabDragState struct {
	active        bool
	dragged       bool
	suppressClick bool
	src           searchSource
	startX        float32
	anchorX       float32
	curX          float32
	handles       [3]ui.Handle
}

type hybridTrackDragState struct {
	active    bool
	dragged   bool
	pid       string
	uid       string
	fromIdx   int
	targetIdx int
	startY    float32
	curY      float32
}

type pageKind int

const (
	pageHome pageKind = iota
	pageDaily
	pageCharts
	pagePlaylist
	pageSearch
	pageArtist
	pageRecent
	pageTrack
	pageBrowse
	pageCategory
	pageUser
	pageSection
	pageSettings
	pageLocal
)

type route struct {
	page     pageKind
	playlist string
	artist   string // its URI
	track    string // its ID
	category string // its page's URI
	user     string // their username
	section  string // a home section's key (sectionKey)
}

// app is the state both windows show. Everything in it is read and changed
// on the main thread: by the views, and by goroutines through post.
type app struct {
	win    *mygo.Window
	notch  *notch
	tray   *mygo.Tray // the icon in the notification area, where there is one
	art    *artCache
	pl     *player.Player
	pal    palette
	fusion fusionState

	route   route
	history []route
	forward []route // the pages gone back from, the last first to go to
	// Where each page was left. shortcut: by page, not by visit, so a page
	// in the history twice comes back where it was last left.
	spots map[route]pageSpot

	connect     *connectState
	mineLoading bool
	mineAgain   bool
	mineGen     int
	mineChecked time.Time
	mineTimer   *time.Timer

	profile                             *spotify.Profile
	playlistCacheRoot                   string
	playlistQueries                     map[string]string
	playlistSorts                       map[string]playlistSort
	playlistOrderCache                  playlistOrderCache
	playlistHeaderHeights               map[string]float32
	localHeaderHeight                   float32
	playlistFilterCache                 trackFilterCache
	localFilterCache                    trackFilterCache
	playlistSync                        playlistSyncState
	mine, saved                         []spotify.Playlist   // the listener's playlists: made, and saved
	hybrids                             []spotify.Playlist   // locally stored hybrid playlists (Spotify + local + cloud + NetEase + QQ Music)
	hybridStore                         hybridPlaylistStore  // persistence for hybrid playlists
	gistSync                            hybridGistSyncState  // GitHub Gist cloud sync for hybrid playlists
	neteaseLists                        []spotify.Playlist   // dedicated NetEase playlists (signed-in account + manually added)
	qqLists                             []spotify.Playlist   // dedicated QQ Music playlists (signed-in account + manually added)
	followed                            []spotify.ArtistCard // the artists the listener follows
	next                                *route               // the page to open once the frame is built (goTo)
	signin                              signin               // the web player's window, which signs the listener in
	accountOpen                         bool                 // the dropdown of the account row shows
	liked                               map[string]bool      // the songs the listener likes
	liking                              map[string]*liking   // the songs liked or unliked here, by ID
	toast                               string               // a message to show once
	naming                              nameDialog           // the name of a playlist asked for
	deleting                            deleteDialog         // whether to delete a playlist, asked
	radioStarting                       string               // the radio asked for its first songs, or ""
	played                              []spotify.Track      // the songs Vinyl played, the latest first
	playedFrom                          []spotify.HomeItem   // the lists, artists and podcasts Vinyl played them from
	queuedFrom                          *queued              // what the queue was played from, until it plays
	recentLists                         []spotify.Playlist   // what the listener played in Spotify's apps
	recentArtists                       []spotify.ArtistCard
	recentLoading                       bool
	foundAlbums, foundLists, foundShows []spotify.Playlist // the albums, playlists and podcasts a search found

	daily       []spotify.Track
	dailyURI    string
	dailySpin   spinState // the record on the daily card
	dailyBars   barState  // the bars on its play button
	charts      []spotify.Playlist
	homeErr     string
	homeLoading bool

	homeShelves   map[string]*ui.ScrollState
	homeSections  []spotify.HomeSection            // what the home page shows: Spotify's sections
	homeShortcuts []spotify.HomeItem               // what the listener played lately, for the grid over them
	homeFacet     string                           // the chip chosen over the home page, "" for all
	facets        map[string][]spotify.HomeSection // the home's sections with a chip chosen, by chip
	sectionAll    map[string][]spotify.HomeItem    // all of a section's cards, by its URI
	homeTint      ui.Color                         // the color over the top of the home page
	pageTints     map[pageKind]ui.Color            // dynamic top-wash colors for browse/charts/recent pages

	playlists      map[string]*spotify.Playlist
	loadingPl      map[string]bool
	plThenPlay     map[string]bool
	plRefreshAgain map[string]bool
	plErr          map[string]string
	coverPicker    coverPickerDialog

	artists    map[string]*spotify.ArtistPage
	loadingAr  map[string]bool
	arErr      map[string]string
	loadingRel map[string]bool // an artist's releases of a kind, all asked for

	tracks            map[string]*spotify.TrackPage
	loadingTr         map[string]bool
	trErr             map[string]string
	barCredits        map[string][]spotify.Credit
	barCreditsLoading map[string]bool
	barCreditsRetry   map[string]time.Time

	cats            []spotify.Category               // the tiles of the browse page
	catPages        map[string]*spotify.CategoryPage // by URI
	users           map[string]*spotify.UserPage     // profiles, by username
	shelfOpen       map[string]bool                  // a category's rows shown whole
	loading         map[string]bool                  // what fetch loads, by key
	loadErr         map[string]string                // why it did not, by key
	trackList       ui.ListState
	trackListHandle ui.Handle
	// Where the page and the sidebar are scrolled, kept while Now Playing
	// covers them, unbuilt.
	pageScroll ui.ScrollState
	navScroll  ui.ScrollState

	query               string
	searched            string
	searchTab           searchSource
	searchTabDrag       searchTabDragState
	hybridTrackDrag     hybridTrackDragState
	searchHeroHeight    float32
	searchSpotifyLoaded bool
	searchNetEase       searchExternalState
	searchQQ            searchExternalState
	dailyTab            searchSource
	dailyNetEase        searchExternalState
	dailyQQ             searchExternalState
	dailyGen            uint64
	results             []spotify.Track
	found               []spotify.ArtistCard // the artists matching the search
	searching           bool
	searchGen           uint64
	searchErr           string
	searchBox         ui.Handle
	playlistSearchBox ui.Handle

	nowPlaying  bool
	npOpen      bool      // Now Playing as it last showed: open or not
	npChangedAt time.Time // when it last opened or closed
	npFrom      float32   // how far into the cover it was then (genieAmount)
	npPane      int       // paneLyrics, paneQueue or paneStage
	npPaneTop   float32   // how far the cover beside the pane starts below its top
	lyricScroll ui.ScrollState
	lyricGlide  lyricGlide
	lyricAt     int
	lyricTrack  string
	queueList   ui.ListState
	queueAt     int // the row of the queue pane last scrolled to, -1 while it is hidden

	scrub      float64
	scrubbing  bool
	volume     float64
	volumeOpen bool // the volume popover of the player bar shows
	mutedFrom  float64

	rowBars barState
	// The row whose double-click press is still waiting for mouse-up.
	songDoubleClick uint64
	// underTop and underBottom say whether the page has content under its
	// bars, which show their scroll edges then.
	underTop, underBottom bool
	startMarkW            float32
	startMarkTop          float32
	startMarkY            float32
	barScrub              scrubState
	npScrub               scrubState
	backdropCache         backdropCache // the backdrop of Now Playing, as last painted
	npArt                 *artwork      // the cover whose colors Now Playing shows
	npCoverState          coverState    // the cover of Now Playing, as it is tilted and flicked
	sig                   playerSig
	dockSig               string // what the Dock's menu was last set for
	quitting              bool

	// How the music video shows (mvInCover, mvTheater, mvFullScreen), and
	// the way it showed before full screen, which leaving it goes back to.
	mvMode, mvFrom int
	mvMadeFull     bool      // the window went full screen for the video, to leave with it
	mvEnteredFull  bool      // full screen entry already handled for the current mvFullScreen mode
	mvShown        bool      // the video filled Now Playing in the last frame
	mvMoved        bool      // the pointer moved over the video since the last frame
	mvMovedAt      time.Time // when the pointer last moved over the video
	lyricsToast    string    // how far the lyrics over a video were moved, to show

	settings        settings
	lyricsOffsets   lyricsOffsetStore
	localTracks     []spotify.Track
	localLoading    bool
	localLoaded     bool
	localScanGen    int
	localScanCancel func()
	localWarnings   []string
	localQuery      string
	localSort       playlistSort
	localScope      int // 0: all, 1: local only, 2: cloud only
	localOrderCache playlistOrderCache
	localScopeCache localScopeCache
	localSearchBox  ui.Handle
	cloudOffline    bool

	cloudFormOpen        bool
	cloudFormTab         int // 0: WebDAV, 1: OneDrive, 2: Google Drive, 3: Baidu, 4: Quark, 5: 115
	cloudFormAdvanced    bool
	cloudFormName        string
	cloudFormURL         string
	cloudFormFolder      string
	cloudFormUser        string
	cloudFormPass        string
	cloudFormClientID    string
	cloudFormSecret      string
	cloudFormTesting     bool
	cloudFormTestGen     int
	cloudFormAuthing     bool
	cloudOAuthCancel     func()
	cloudFormErr         string
	cloudFormOK          string
	cloudLoginWin        *mygo.Window
	cloudLoginGen        int
	netease              neteaseImportState
	qq                   qqImportState
	externalPlayback     *externalPlaybackCache
	cloudBrowseID        string
	cloudBrowsePath      string
	cloudBrowseSelected  string
	cloudBrowseClickPath string
	cloudBrowseClickAt   time.Time
	cloudBrowseDirs      []localmusic.CloudFolder
	cloudBrowseLoading   bool
	cloudBrowseErr       string
	cloudBrowseGen       int
	cloudUploading       bool
	cloudSyncing         bool
	cloudSyncDone        int
	cloudSyncSucceeded   int
	cloudSyncFailed      int
	cloudSyncLastFailed  int
	cloudSyncTotal       int
	cloudSyncCancel      func()
	cloudSyncGen         uint64
	proxyText            string          // the proxy as typed in the settings, till it is set
	proxyErr             string          // why what was typed cannot be set
	proxyTyping          bool            // the proxy's field had the focus last frame
	recording            string          // the action whose global shortcut the settings wait for
	recFocused           bool            // and its button has had the focus since
	recSeen              bool            // whether the recording button was built this frame
	hotkeyErr            map[string]bool // the actions whose shortcut the system would not take
	cacheUsed            int64           // the bytes the cache of tracks takes, -1 until measured
	cacheMeasureGen      int             // guards stale async cache size measurements
	upd                  updates         // a newer version, looked for and installed

	restored        bool        // playback picked up where it was left
	accountGen      int         // signed in or out how many times: a sign-in asked before is no one's
	accountSession  uint32      // 1 while an account session may exist; prevents guest requests from spawning hidden WebViews
	savedSession    string      // the session as last kept
	sessionDue      bool        // a save of the session is due
	sessionTrack    string      // the track the session was last kept of
	sessionGen      int         // incremented on clearSession to drop pending saves
	fusionSaveTimer *time.Timer // debounces settings.save during floating window drag
	homeFile        string        // where what the home page shows is kept, "" to keep none
	postHook        func(func())  // test hook for a.post when no window exists
	scavengerStop   chan struct{} // closed on quit to stop the idle memory scavenger
	splash          splashState
	mini            miniState
	floatMenu       *floatingMenuSession
}

// playbackChanged follows what the player did to what plays.
func (a *app) playbackChanged() {
	a.notePlayed()
	// The app may be killed before any timer comes due: the track playing
	// is kept as it changes, so that a start made after finds it; the
	// position is kept every little while instead.
	if cur := a.pl.Current(); cur != nil && cur.ID != a.sessionTrack {
		a.sessionTrack = cur.ID
		a.saveSession()
	}
	a.keepSession()
	a.connectPlaybackChanged()
	a.reportConnect()
	a.ensureFusion(false)
	a.syncFusionVisibility()
}

func (a *app) hasAccountSession() bool {
	return atomic.LoadUint32(&a.accountSession) != 0
}

func (a *app) setAccountSession(on bool) {
	var v uint32
	if on {
		v = 1
	}
	atomic.StoreUint32(&a.accountSession, v)
}

// post runs fn on the main thread and redraws both windows. Without a
// window, as in tests, it drops fn.
func (a *app) post(fn func()) {
	if a.postHook != nil {
		a.postHook(fn)
		return
	}
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		fn()
		a.redraw()
	})
}

func (a *app) redraw() {
	if a.win != nil {
		a.win.Invalidate()
		a.syncDockMenu()
	}
	if a.notch != nil && a.notch.win != nil {
		a.notch.win.Invalidate()
	}
	if a.fusion.win != nil && a.settings.FusionMode != "" {
		a.fusion.win.Invalidate()
	}
	if a.mini.win != nil && a.settings.MiniPlayer {
		a.mini.win.Invalidate()
	}
}

// readsTraditional reports whether the first Chinese among the listener's
// languages is written in traditional characters (zh-Hant, zh-TW, zh-HK).
func readsTraditional(langs []string) bool {
	for _, l := range langs {
		if strings.HasPrefix(l, "zh") {
			return strings.Contains(l, "Hant") || strings.Contains(l, "TW") || strings.Contains(l, "HK") || strings.Contains(l, "MO")
		}
	}
	return false
}

// shotHook, when set, drives the app to check its design.
var shotHook func(a *app)

func (a *app) showMain() {
	if a.settings.MiniPlayer {
		a.setMiniPlayerEnabled(false)
	}
	if a.splash.win != nil {
		a.finishSplash()
		return
	}
	if a.win != nil {
		a.win.Show()
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Focus()
	}
}

// Run runs the app until it quits.
// appName is the name the app shows.
const appName = "Sonora"

func Run() error {
	a := &app{
		playlists:  map[string]*spotify.Playlist{},
		loadingPl:  map[string]bool{},
		plErr:      map[string]string{},
		artists:    map[string]*spotify.ArtistPage{},
		loadingAr:  map[string]bool{},
		arErr:      map[string]string{},
		loadingRel: map[string]bool{},
		lyricAt:    -1,
		cacheUsed:  -1,
		queueAt:    -1,
	}
	// Separate app identity & data directories ("Sonora") so Sonora runs
	// independently from upstream Vinyl/MySpotify with its own single-instance lock.
	mygo.App.SetName("Sonora")
	// One runs: launched again, it shows the window of the one running,
	// hidden in the notification area perhaps. The scenes run beside it.
	if shotHook == nil && !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	if shotHook == nil {
		userDir, _ := mygo.App.Path(mygo.PathUserData)
		cacheDir, _ := mygo.App.Path(mygo.PathCache)
		migrateLegacyVinylData(userDir, cacheDir)
	}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
		a.playlistCacheRoot = filepath.Join(dir, "playlist-cache-v1")
		player.LyricsCacheDir = filepath.Join(dir, "lyrics-cache-v1")
		log.SetOutput(io.MultiWriter(&logFile{path: filepath.Join(dir, "sonora.log")}, os.Stderr))
		spotify.OpsFile = filepath.Join(dir, "queries.json")
		spotify.LoadOps()
		spotify.ClientTokenFile = filepath.Join(dir, "client-token")
	}
	log.Printf("start, pid %d", os.Getpid())
	startPprofDiag()
	// MyGo's updater asks GitHub with http.DefaultClient: through the
	// proxy the requests to Spotify go through.
	if t, ok := http.DefaultTransport.(*http.Transport); ok {
		t.Proxy = spotify.Proxy
	}
	// The app shows Windows what plays itself (mygo.NowPlaying): the page
	// showed it too, as a second media session of msedgewebview2.exe titled
	// Vinyl, which could take the media keys.
	wvArgs := strings.Fields(os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS"))
	for _, flag := range []string{
		"--autoplay-policy=no-user-gesture-required",
		"--in-process-gpu",
		"--disable-gpu",
		"--disable-features=HardwareMediaKeyHandling,MediaSessionService",
	} {
		if !slices.Contains(wvArgs, flag) {
			wvArgs = append(wvArgs, flag)
		}
	}
	os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", strings.Join(wvArgs, " "))
	// Keep Go heap bounded and return temporary cover/playlist burst pages to
	// the OS promptly while leaving enough headroom above steady-state UI/clip
	// mask caches (~85-95 MB) so GOMEMLIMIT does not trigger GC thrashing.
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(192 << 20)
	}
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(60)
	}
	mygo.App.WhenReady(func() {
		a.settings = loadSettings()
		a.searchTab = a.settings.orderedSearchSources()[0]
		a.lyricsOffsets = loadLyricsOffsets()
		a.loadHybridPlaylists()
		a.loadNetEaseLibrary()
		a.loadQQLibrary()
		a.settings.applyAppearance()
		// Before anything asks Spotify, or a web page loads.
		a.applyProxy()
		a.initHybridGistSync()
		a.npPane = a.lyricsPaneChosen()
		a.mvMode = a.mvModeChosen()
		// Before the window: on Windows it lays out its content as it is
		// made, and the view asks the player what plays.
		a.art = newArtCache(a.post)
		if dir, err := mygo.App.Path(mygo.PathCache); err == nil {
			a.art.dir = filepath.Join(dir, "covers")
			go pruneCovers(a.art.dir, coversMax)
		}
		player.SimplifyLyrics = !readsTraditional(mygo.App.PreferredLanguages())
		a.pl = player.New(a.post)
		a.pl.TryNative = os.Getenv("SONORA_WEB_AUDIO") != "1"
		a.pl.SmartFeed = a.smartShuffleFeed()
		a.configurePlaybackSources()
		a.applySavedPlaybackModes()
		a.pl.Leads = a.mvLead
		a.pl.Cache = newPartCache(a.settings.CacheMB)
		a.pl.NewWeb = func() (*player.Web, error) {
			web, err := player.NewWeb()
			if err == nil {
				web.Cache = a.pl.Cache
			}
			return web, err
		}
		a.pl.Changed = a.playbackChanged
		a.applyHotkeys()
		a.played, a.playedFrom = loadPlayed()
		a.volume = a.settings.Volume
		a.pl.SetVolume(a.volume)
		useSplash := a.settings.StartupAnimation && shotHook == nil && os.Getenv("NM_SCENE") == ""
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Hidden:        os.Getenv("NM_SCENE") == "fusion-motion" || useSplash,
			Title:         appName,
			Width:         1180,
			Height:        780,
			MinWidth:      880,
			MinHeight:     580,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			// As tall as the edge over a page (Linux, Windows).
			TitleBarHeight: buttonsHeight,
			// Inset from the corner, within the sidebar, as macOS 26's
			// apps with a sidebar place them.
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Vibrancy:             sidebarVibrancy(),
			BackgroundColor:      "light-dark(#ffffff, #141416)",
			Content:              ui.View(a.view),
		})
		if err := a.win.SetIcon(trayIcon); err != nil {
			log.Printf("window icon: %v", err)
		}
		if shotHook == nil && os.Getenv("NM_SCENE") == "" {
			a.centerMainWindow()
		}
		if useSplash {
			a.openSplash()
		}
		// Music videos play in a web view of the window, which Now Playing
		// shows where the cover goes.
		a.pl.NewVideo = func() (*player.Web, error) { return player.NewVideoWeb(a.win) }
		// Full screen left with the system's own button or keys: the video
		// shows as it did before.
		a.win.OnLeaveFullScreen(func() {
			a.post(func() {
				a.mvMadeFull = false
				a.mvEnteredFull = false
				if a.mvMode == mvFullScreen {
					a.mvMode = a.mvFrom
				}
			})
		})
		// What the home page and the sidebar showed last time shows at
		// once, while the app signs in and loads them again. Not before the
		// window: their covers, from disk, would load as it lays out its
		// content, before a.win is set, and post would drop them. The
		// scenes show what loads.
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && shotHook == nil {
			a.homeFile = filepath.Join(dir, "home.json")
			a.restoreHome()
			a.redraw()
		}
		a.win.OnFocus(func() { a.refreshMine(time.Now()) })
		a.restoreLocalSession()
		a.scanLocalMusic()
		if slices.Contains(os.Args, "--local-music") {
			a.route = route{page: pageLocal}
		}
		a.scheduleMine()
		a.upd = myGoUpdates(a.post)
		a.setMenu()
		if shotHook == nil || os.Getenv("NM_SCENE") != "local" && os.Getenv("NM_SCENE") != "fusion-motion" {
			a.boot()
		}
		if shotHook == nil {
			a.watchUpdates()
		}
		// The notch player is macOS's, over its menu bar: elsewhere it would
		// hang at the top of the screen as a black box, and the app sits in
		// the notification area instead.
		if runtime.GOOS == "darwin" {
			a.notch = newNotch(a)
		} else {
			a.tray = a.newTray()
		}
		if a.settings.FusionMode != "" {
			if a.pl.Playing() {
				a.setFusionMode(a.settings.FusionMode)
			} else {
				a.fusion.mode = a.settings.FusionMode
				a.fusion.pauseHidden = true
				a.fusion.manualShow = false
			}
		}
		if shotHook == nil {
			a.startMemoryScavenger()
		}
		if shotHook != nil {
			shotHook(a)
		}
		a.win.OnMinimize(func() {
			if !a.quitting {
				a.trimIdleMemory()
			}
		})
		// Closing the window hides it: music plays on, and the Dock icon
		// (macOS) or the one in the notification area brings it back.
		// Without either, nothing would bring it back, so closing it quits.
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				return
			}
			e.PreventDefault()
			if !a.settings.QuitOnClose && (runtime.GOOS == "darwin" || a.tray != nil) {
				a.win.Hide()
				a.trimIdleMemory()
			} else {
				mygo.App.Quit()
			}
		})
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting = true
		if a.scavengerStop != nil {
			close(a.scavengerStop)
			a.scavengerStop = nil
		}
		a.cancelCloudOAuth()
		if a.splash.guard != nil {
			a.splash.guard.Stop()
			a.splash.guard = nil
		}
		if w := a.splash.win; w != nil {
			a.splash.win = nil
			w.Close()
		}
		if a.fusion.cancel != nil {
			a.fusion.cancel()
		}
		a.keepFusionPosition()
		a.closeFloatingMenu()
		a.closeMiniPlayer()
		a.closeSignin()
		a.closeCloudLoginWindow()
		a.closeNetEaseLoginWindow()
		a.cancelNetEaseImport()
		a.closeQQLoginWindow()
		a.cancelQQImport()
		a.stopConnectWait(1500 * time.Millisecond)
		if a.mineTimer != nil {
			a.mineTimer.Stop()
		}
		a.settings.Volume = a.volume
		if a.pl != nil {
			a.settings.ShuffleMode = int(a.pl.ShuffleMode())
			a.settings.RepeatMode = int(a.pl.Repeat())
			a.settings.PlaybackModesSaved = true
		}
		a.settings.save()
		a.saveSession()
		if a.pl != nil {
			a.pl.CloseWeb()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) { a.showMain() })
	mygo.App.OnSecondInstance(func([]string, string) { a.showMain() })
	defer qtweb.Shutdown()
	return mygo.App.Run()
}

// trimIdleMemory drops off-screen caches and returns unused Go heap pages to
// the OS when the window hides to the system tray.
func (a *app) trimIdleMemory() {
	var keepCover string
	if a.pl != nil {
		if tr := a.pl.Current(); tr != nil {
			keepCover = tr.Album.PicURL
		}
	}
	a.art.trim(keepCover)
	a.npArt = nil
	a.backdropCache.release()
	a.fusion.background.release()
	go func() {
		time.Sleep(300 * time.Millisecond)
		debug.FreeOSMemory()
	}()
}

// startMemoryScavenger periodically returns retained idle Go heap pages to the
// OS after heavy browsing or cover-decoding bursts.
func (a *app) startMemoryScavenger() {
	if a.scavengerStop != nil {
		return
	}
	stop := make(chan struct{})
	a.scavengerStop = stop
	go func() {
		ticker := time.NewTicker(45 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				var ms runtime.MemStats
				runtime.ReadMemStats(&ms)
				if ms.HeapIdle > ms.HeapReleased && ms.HeapIdle-ms.HeapReleased > 8<<20 {
					debug.FreeOSMemory()
				}
			}
		}
	}()
}

// sidebarVibrancy is the material behind the sidebar: macOS's. Windows'
// stays light under a dark theme, the sidebar's text unreadable on it, so
// the sidebar is painted there.
func sidebarVibrancy() mygo.Vibrancy {
	if runtime.GOOS == "darwin" {
		return mygo.VibrancySidebar
	}
	return mygo.VibrancyNone
}
