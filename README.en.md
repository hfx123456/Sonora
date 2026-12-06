# Sonora

[简体中文](README.md) | **English** | [日本語](README.ja.md) | [한국어](README.ko.md) | [Español](README.es.md)

<p align="center">
  <img src="AppIcon.icon/Assets/record.png" width="112" alt="Sonora icon">
</p>

<p align="center">
  Native multi-source desktop music player built with <b>Go + MyGo</b> (based on <a href="https://github.com/margbug01/MySpotify">MySpotify</a>)<br>
  <b>Spotify + Direct NetEase &amp; QQ Music Playlists &amp; Multi-Source Search + 6 Cloud Drives + 5-Source Hybrid Playlists (with GitHub Gist Cloud Sync) · Smart Cross-Source Dedup &amp; Multi-Tier Fallback · Word-by-Word Bilingual Lyrics · Dynamic Island · Apple Music Mini Player · Windows &amp; macOS</b>
</p>

<p align="center">
  <a href="https://github.com/hfx123456/Sonora/releases/latest"><img src="https://img.shields.io/github/v/release/hfx123456/Sonora?label=Release&color=e5484d" alt="Latest Release"></a>
  <img src="https://img.shields.io/badge/Platform-Windows%20%7C%20macOS-blue" alt="Platform">
  <img src="https://img.shields.io/badge/License-AGPL--3.0-green" alt="License">
  <a href="https://awesomemygo.dev/apps/sonora"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo"></a>
</p>

<p align="center">
  <img src="docs/screenshots/sonora-showcase.png" width="100%" alt="Sonora Showcase: Flow Backdrop, Bilingual Lyrics, Dynamic Island & 6 Cloud Music Drives">
</p>

---

## 1. Personal Cloud Music Disk & Local Library

Store your personal audio library in your own cloud drive and stream seamlessly across devices—without copying gigabytes of files:

- **6 Cloud Providers Built In**: Native support for **OneDrive / Microsoft 365**, **Google Drive**, **Baidu Netdisk**, **Quark Drive**, **115 Drive**, and **WebDAV** (with quick presets for Alist, Jianguoyun, 123Pan, and NAS).
- **Sign In First, Pick Folder Visually**: Built-in QR login window for Quark & 115; after sign-in, a visual folder browser lets you single-click to select a folder and double-click to drill into subfolders—scanning only the folder you pick.
- **Fast Scan + Auto-Cache on Play**: OneDrive uses `/delta` flat scanning with instant startup cache; playing a cloud track caches it locally and extracts embedded album art & tags automatically, plus a one-click **Cache All Locally** button.
- **Cross-Device `spotify:local:` Matching & Upload**: Cloud tracks automatically light up matching `spotify:local:` entries in your Spotify playlists across devices; right-click local tracks to upload to cloud, or hide unwanted non-song audio files (automatically cleaning up local cache without touching original files).
- **Privacy First**: All passwords, cookies, and OAuth refresh tokens are encrypted locally via the OS keystore (Windows DPAPI / macOS Keychain).

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/cloud-music-connect.webp" alt="Cloud Music Disk setup and visual folder picker"><br><b>6 Cloud Providers &amp; Visual Folder Picker</b>: Sign in first, single-click to select, double-click to browse.</td>
    <td width="50%"><img src="docs/screenshots/cloud-music-library.webp" alt="Cloud and local music library with album covers"><br><b>Full Embedded Artwork &amp; Local Caching</b>: Instant playback and embedded cover extraction once cached.</td>
  </tr>
</table>

---

## 2. Flow Backdrop, Liquid Glass & Word-by-Word Bilingual Lyrics

- **Flow Backdrop**: GPU fluid mesh gradient driven by the current cover palette, smoothly crossfading on track changes and settling when paused.
- **Liquid Glass**: iOS-style frosted refraction across bars and floating controls with adjustable strength.
- **Stage & Scrolling Bilingual Motion**: Translated words animate in lockstep with the original vocals; mid-song interludes gently keep the last sung line visible above breathing countdown dots.

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/stage-bilingual.webp" alt="Stage mode with word-by-word bilingual lyrics and Flow backdrop"><br><b>Stage Bilingual Motion</b>: Synchronized word-by-word animation for original and translated lines.</td>
    <td width="50%"><img src="docs/screenshots/nowplaying-glass.webp" alt="Now Playing scrolling lyrics with Flow and Liquid Glass"><br><b>Now Playing Lyrics</b>: Continuous sweep highlighting over Flow backdrop and Liquid Glass chrome.</td>
  </tr>
</table>

---

## 3. Draggable Multi-Monitor Dynamic Island & Click-Through Desktop Lyrics

- **Multi-Monitor Dynamic Island**: Drag freely away from the top bezel or onto another monitor—automatically morphing between a top-attached notch and a rounded floating capsule, with a menu shortcut to move to the next display.
- **Instant Unlock Pill**: While locked (click-through), hovering or clicking reveals a compact **Unlock** pill without adding any dark background box.
- **Pure-Go Multi-Source Bilingual Lookup**: Native zero-`.NET` lyrics engine aggregating **NetEase Cloud Music, QQ Music (local QRC decryption), and LRCLIB** with YRC / QRC / TTML (including inline translations) / LRC parsing, cross-script alias matching, and ±0.5s timing offset.

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/island-floating.png" alt="Draggable floating Dynamic Island"><br><b>Floating Island</b>: Dragged away from the top edge or onto another monitor.</td>
    <td width="50%"><img src="docs/screenshots/fusion-locked-unlock.png" alt="Locked desktop lyrics with unlock pill"><br><b>Quick Unlock Pill</b>: Appears on hover/click while keeping lyrics click-through.</td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/island.png" alt="Top-edge Dynamic Island"><br><b>Top-Edge Island</b>: Attached cleanly to the display's physical top with live spectrum bars.</td>
    <td width="50%"><img src="docs/screenshots/desktop-lyrics.png" alt="Transparent desktop lyrics"><br><b>Desktop Lyrics</b>: Crisp outlined bilingual subtitles over any window.</td>
  </tr>
</table>

---

## 4. Unified Track Covers Toggle & Sticky Capsule Search

- **Unified Album Thumbnails**: Playlists, Liked Songs, Recently Played, Daily Mix, Artist Top Tracks, and Local/Cloud Music all display consistent per-row album thumbnails—toggleable anytime in **Settings → Appearance → Show Track Covers in Lists**.
- **Sticky Capsule Search & Quick Navigation**: Sticks cleanly to the top while scrolling, with Simplified/Traditional Chinese matching, multi-term filtering, a sticky **Locate Currently Playing** button in playlists and local libraries, click-song-title-to-jump-to-album in both the bottom player bar and track lists, single-click row play buttons, consistent sorting, and full-queue playback preservation.

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/playlist-covers.png" alt="Track covers enabled with sticky capsule search"><br><b>Track Covers On + Sticky Capsule Search</b>: Per-row rounded album thumbnails, source badges, and sticky search/sort bar while scrolling.</td>
    <td width="50%"><img src="docs/screenshots/playlist-covers-off.png" alt="Track covers disabled minimal list view"><br><b>Track Covers Off (Compact List)</b>: Toggle anytime in Settings → Appearance for a clean cover-free list view.</td>
  </tr>
</table>

---

## 5. Apple Music-Style Mini Player, 6 Synced Progress Effects & Launch Animation

- **One-Click Main Window ↔ Mini Mode**: Click the compact rounded **Switch to Mini Mode** button in the top-right title bar (and in Now Playing) to hide the main window and enter the floating Mini Player; click `⤢` to jump straight back to the main window. Right-click or use Settings to switch between **Compact Bar** (`360 × 56`, strictly concentric `16px` corners and inset soft specular rim, unobstructed cover at rest with click-to-like on hover, crossfading in-place to transport controls plus a `⋯` menu to add the current track directly to Spotify or Hybrid playlists) and **Seamless Gradient-Melt Cover Card** (`232 × 324`, full-bleed rounded artwork smoothly feathered via Oklab gradient into the control deck with zero hard seam, draggable anywhere, plus Like heart, `⋯` playlist menu, and transport). Right-clicking anywhere on the Mini Player also exposes the Add to Playlist submenus. Automatically syncs with the app's Light/Dark appearance and remembers its desktop position.
- **6 Synchronized Progress Bar Effects**: Click the ✨ **Progress Style** button in the bottom player bar, right-click the progress bar or Mini Player, or open **Settings → Appearance → Progress Style** to switch live across the **main player bar, Now Playing, Stage, and Mini Player** (with vibrant fallback palettes so monochrome covers never turn muddy grey):
  - **Shimmer Aurora** (default): Smooth dual-tone gradient rail with a soft drifting light sweep;
  - **Mini Waveform**: Micro equalizer waveform bars whose playhead bars bounce live with the music;
  - **Liquid Pulse Bead**: Dual-tone rail with a luminous breathing crystal bead hugging the playhead;
  - **Stardust Sparkles**: Crisp 2px sparkling stardust particles drifting cleanly above the playhead;
  - Plus **Comet Smoke** and **Classic Minimal**.
- **Borderless Falling-Notes Launch Animation**: Cold launches float vector musical notes directly over the desktop before assembling the borderless Sonora emblem and smoothly fading in the main window (toggleable in **Settings → Appearance → Startup Animation**, and automatically skipped when system Reduce Motion is enabled).

<table>
  <tr>
    <td width="58%" align="center"><img src="docs/screenshots/mini-player-bar.png" alt="Apple Music-style Compact Bar Mini Player in Light and Dark mode"><br><b>Apple Music Compact Bar (Light / Dark)</b>: Minimal at rest, in-place controls on hover, auto-synced with app appearance.</td>
    <td width="42%" align="center"><img src="docs/screenshots/mini-player-card.png" alt="Apple Music-style Seamless Gradient-Melt Cover Card Mini Player in Dark mode"><br><b>Gradient-Melt Cover Card (Dark Mode)</b>: Full-bleed draggable rounded artwork smoothly melting into the control deck below.</td>
  </tr>
  <tr>
    <td colspan="2" align="center"><img src="docs/screenshots/progress-styles.png" alt="4 new synchronized progress bar effects rendered by Sonora: Shimmer Aurora, Mini Waveform, Liquid Pulse Bead, Stardust Sparkles"><br><b>4 New Synced Progress Bar Effects (Native Go Renders)</b>: Shimmer Aurora · Mini Waveform · Liquid Pulse Bead · Stardust Sparkles.</td>
  </tr>
</table>

---

## 6. Direct NetEase & QQ Music Playlists, 5-Source Hybrid Playlists & Multi-Tier Fallback

Bring **Spotify, NetEase Cloud Music, QQ Music, local lossless files, and 6 cloud drives** together into one unified library—usable even without a Spotify account:

- **Dedicated NetEase & QQ Music Sections & Unified Multi-Account Settings**:
  - Clean collapsible sidebar sections: **Pinned Playlists → Spotify Playlists → NetEase Playlists → QQ Music Playlists → Hybrid Playlists → Saved**, all supporting list/grid views, pinning, and non-destructive hide/restore.
  - Manage **Spotify (Primary)**, **NetEase Cloud Music**, and **QQ Music** (built-in QQ/WeChat QR login) side by side in **Settings → Account** with unified circular avatars, playlist sync counts, OS-keystore encrypted cookies, and clean WebView cookie clearing on sign-out.
  - Paste any public NetEase (`163cn.tv`) or QQ Music (`y.qq.com`) playlist link, short URL, or numeric ID to add it directly without signing in (automatically fetching full track lists past 1,000+ songs).
- **Direct-First Playback with Stream Probing & Multi-Tier Cross-Provider Fallback**:
  - NetEase and QQ Music tracks stream directly via their own APIs by default and fetch exact synced/bilingual lyrics by song ID / `songmid`. Before playback, Sonora probes direct stream availability (`Range: bytes=0-1`) across quality tiers (`M800` → `M500` → `C400` + automatic `media_mid`) and backup CDN (`SIP`) nodes to prevent 403/404/503 skips.
  - When a track is unavailable, VIP-locked, or restricted to a 30-second trial preview, Sonora seamlessly falls back through **Local/Cloud Library → Spotify Full Track → Cross-Provider NetEase** (with Latin diacritic folding, Simplified/Traditional/Japanese Shinjitai normalization, localized CJK artist matching, bidirectional bilingual parens, `Full Ver.` support, strict artist+title NetEase matching to avoid covers/wrong songs, and 429 cooldown protection without cross-source Spotify misplays). Hovering the bottom player cover reveals a **Source** row inside the Credits popover showing the active playback source (e.g., `Spotify`, `NetEase`, `QQ Music (Switched to Spotify)`, `QQ Music (Switched to NetEase)`, `Local`, or cloud drive name).
- **5-Source Hybrid Playlists, Priority Deduplication & GitHub Gist Cloud Sync (`Spotify > Local/Cloud > NetEase > QQ Music`)**:
  - Import whole Spotify, NetEase, QQ Music, local, or cloud playlists into Hybrid Playlists with one-click order shuffling, shuffled playback by default, and atomic rollback on disk write errors.
  - Cross-source duplicate detection automatically skips duplicates during both playlist import and shuffled playback, always keeping the highest-priority source (**Spotify > Local/Cloud > NetEase > QQ Music**).
  - **Cross-Device GitHub Gist Sync**: Paste a GitHub Personal Access Token with only the `gist` scope in **Settings → Hybrid Playlist Cloud Sync** (encrypted via Windows DPAPI / macOS Keychain). No Gist ID copy-paste required—Sonora automatically creates or discovers your private `sonora-hybrid-playlists.json` Gist, syncs on startup, debounces uploads on local edits, merges titles by `updatedAt`, unions & deduplicates tracks across devices, and propagates deletions via tombstones.

<details open>
<summary><b>📖 How to Set Up Hybrid Playlist GitHub Gist Sync (3 Steps, Free &amp; Serverless)</b></summary>

1. **Create a minimal `gist`-only GitHub Token**:
   - Open [GitHub Classic Token creation](https://github.com/settings/tokens/new), enter a note (e.g., `Sonora Sync`), choose an expiration (or `No expiration`).
   - Check **only the `gist` (Create gists)** scope at the bottom (leave `repo`, `workflow`, `admin:*`, etc. unchecked), click **Generate token**, and copy the `ghp_...` token.
2. **Initial upload from your first device**:
   - Open Sonora → **Settings → Hybrid Playlist Cloud Sync** → paste the token → click **Save & Sync**.
   - Sonora automatically creates a **private Gist** (`sonora-hybrid-playlists.json`, visible only to you) and uploads your hybrid playlists.
3. **Auto-sync on any other computer (Windows / macOS)**:
   - Open Sonora on your second computer → paste the **same token** → click **Save & Sync**.
   - No Gist ID needed: Sonora auto-discovers the private Gist and merges both devices cleanly. Afterwards, devices don't need to be online at the same time—Sonora syncs on launch and auto-uploads edits after a 3-second debounce.

</details>
- **Per-Track Lyrics Timing Offset**:
  - Fine-tune lyrics timing in `±0.2s` steps (with one-click reset) persisted independently per `(track, lyrics source)` across desktop lyrics, Dynamic Island, side panel, Now Playing, and Stage.

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/hybrid-playlist.png" alt="5-source Hybrid Playlist and sidebar playlist sections (Light Mode)"><br><b>5-Source Hybrid Playlist (Light Mode)</b>: Mix Spotify, NetEase, QQ Music, local, and cloud tracks with smart dedup and shuffled playback.</td>
    <td width="50%"><img src="docs/screenshots/hybrid-playlist-dark.png" alt="5-source Hybrid Playlist and sidebar playlist sections (Dark Mode)"><br><b>5-Source Hybrid Playlist (Dark Mode)</b>: Adaptive dark cover wash, Liquid Glass bar, and crisp source badges.</td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/gist-sync-settings.png" alt="Hybrid Playlist GitHub Gist Cloud Sync settings (Light Mode)"><br><b>Hybrid Playlist GitHub Gist Sync (Light Mode)</b>: Paste a <code>gist</code>-scoped token and click Save &amp; Sync to auto-discover your private Gist.</td>
    <td width="50%"><img src="docs/screenshots/gist-sync-settings-dark.png" alt="Hybrid Playlist GitHub Gist Cloud Sync settings (Dark Mode)"><br><b>Hybrid Playlist GitHub Gist Sync (Dark Mode)</b>: Shows linked Gist ID, last sync timestamp, and hybrid playlist count with one-click Sync Now.</td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/dual-account-settings.png" alt="Settings Account card with Spotify primary and NetEase & QQ Music secondary accounts (Light Mode)"><br><b>Unified Multi-Account Settings (Light Mode)</b>: Manage Spotify (Primary), NetEase, and QQ Music side by side with one-click playlist sync.</td>
    <td width="50%"><img src="docs/screenshots/dual-account-settings-dark.png" alt="Settings Account card with Spotify primary and NetEase & QQ Music secondary accounts (Dark Mode)"><br><b>Unified Multi-Account Settings (Dark Mode)</b>: Matching dark-mode multi-account cards, Liquid Glass, and progress bar settings.</td>
  </tr>
  <tr>
    <td colspan="2" align="center"><img src="docs/screenshots/home-multisource.png" alt="Sonora v1.2.6 Home overview with pinned playlists and Spotify / NetEase / QQ Music / Hybrid sidebar"><br><b>Sonora v1.2.6 Home Overview</b>: Pinned playlists, separated Spotify / NetEase / QQ Music / Hybrid sections, multi-source search tabs, Liquid Glass, and animated progress bar.</td>
  </tr>
</table>

---

## Install, Isolation & Build

1. Download from **[Sonora Releases](https://github.com/hfx123456/Sonora/releases/latest)**:
   - **Windows**: Run `sonora-setup-1.2.6-amd64.exe` for one-click install (handles shortcuts & WebView2), or extract `Sonora-1.2.6-windows-amd64.zip`.
   - **macOS**: Download `sonora-1.2.6.dmg` (Apple Silicon & Intel) and drag Sonora to Applications (for the first launch of an unnotarized build, right-click → Open or allow it in Privacy & Security).
   Pure Go native binary (~20 MB) with built-in multi-source lyrics—no `.NET` runtime or extra setup needed.
2. **Isolated from upstream MySpotify**: Uses its own single-instance lock, icon, identifier (`dev.hfx123456.sonora`), and directories (`%APPDATA%\Sonora` / `%LOCALAPPDATA%\Sonora`), migrating existing settings on first launch without altering the legacy folder.

```powershell
$env:CGO_ENABLED = '0'
go test ./internal/...
go build -trimpath -ldflags='-H windowsgui -s -w' -o Sonora.exe .
```

## Acknowledgments & License

- **[margbug01/MySpotify](https://github.com/margbug01/MySpotify)** (**AGPL-3.0**): Upstream base providing Spotify browsing, playback, MV, podcasts, media keys, tray, and core architecture; retained under **AGPL-3.0**.
- **[egoist/mygo](https://github.com/egoist/mygo)** (**MIT**): Native cross-platform UI toolkit, spring animations, Liquid Glass material, and GPU shader pipeline.
- **[WXRIW / Lyricify](https://github.com/WXRIW/Lyricify-App)**:
  - **[Lyricify Lyrics Helper](https://github.com/WXRIW/Lyricify-Lyrics-Helper)** (**Apache-2.0**): Multi-source bilingual lyrics search & QRC decryption (NetEase, QQ Music, LRCLIB).
  - **[Lyricify Backgrounds](https://github.com/WXRIW/Lyricify-Backgrounds)** (**Apache-2.0**): Dynamic backdrop shader adaptation inspired by iOS Classic backgrounds.
  - **Dynamic Lyrics Island concept** (**CC BY-SA 4.0**): Top lyrics island and desktop lyrics appearance credited to Lyricify.
- Full third-party notices and license texts are in [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) and `licenses/`. See also [DEVELOPMENT.md](DEVELOPMENT.md), [FUSION.md](FUSION.md), and [CHANGELOG.md](CHANGELOG.md).
