# Sonora

**简体中文** | [English](README.en.md) | [日本語](README.ja.md) | [한국어](README.ko.md) | [Español](README.es.md)

<p align="center">
  <img src="AppIcon.icon/Assets/record.png" width="112" alt="Sonora 图标">
</p>

<p align="center">
  基于 <b>Go + MyGo</b> 打造的原生多音源桌面音乐播放器（源于 <a href="https://github.com/margbug01/MySpotify">MySpotify</a>）<br>
  支持 <b>Spotify + 网易云 + QQ 音乐歌单直连与多音源搜索 + 6 大个人音乐云盘 + 五源混合歌单（支持 GitHub Gist 跨设备云同步）· 跨音源智能去重与多级回退 · 双语逐字动效歌词 · 可拖动灵动岛 · Apple Music 风格迷你播放器 · 6 种动效进度条 · Windows &amp; macOS 双端开箱即用</b>
</p>

<p align="center">
  <a href="https://github.com/hfx123456/Sonora/releases/latest"><img src="https://img.shields.io/github/v/release/hfx123456/Sonora?label=Release&color=e5484d" alt="Latest Release"></a>
  <img src="https://img.shields.io/badge/Platform-Windows%20%7C%20macOS-blue" alt="Platform">
  <img src="https://img.shields.io/badge/License-AGPL--3.0-green" alt="License">
  <a href="https://awesomemygo.dev/apps/sonora"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo"></a>
</p>

<p align="center">
  <img src="docs/screenshots/sonora-showcase.png" width="100%" alt="Sonora 主展示图：流光背景、双语逐字歌词、跨屏灵动岛与 6 大个人音乐云盘">
</p>

---

## 核心亮点一览

- **🎶 网易云 & QQ 音乐歌单直连（无 Spotify 也能畅听）**：侧栏独立 **「网易云歌单」** 与 **「QQ 音乐歌单」** 分组，支持在 **「设置 → 账号」** 内置扫码登录（统一头像卡片，`Spotify 主账号` + `网易云 / QQ 音乐子账号`）自动同步「我喜欢」、自建与收藏歌单，或免登录粘贴公开歌单链接 / 短链 / ID 持久保存（支持随时从列表移除与一键恢复）；播放前自动探测直链可用性与备用 CDN 节点，遇到无版权、VIP 限制或 30 秒试听段时自动无缝回退至本地/云盘、Spotify 或跨平台网易云完整版。
- **🔀 五源混合歌单、跨音源智能去重 & GitHub Gist 云同步**：将 **Spotify、网易云、QQ 音乐、本机文件与云盘音乐** 混排进同一张混合歌单，支持整单导入、一键打乱与直接随机混播；跨音源自动识别同一首歌（简繁 + 日文新字体 + 拉丁重音归一化、日文汉字/假名歌手译名匹配、双向双语括号提取），随机播放与导入自动跳过重复项并严格按 **`Spotify > 本地/云盘 > 网易云 > QQ 音乐`** 保留最高优先级音源；新增 **GitHub Gist 跨设备自动同步**（仅需填入带 `gist` 权限的 Token，零配置自动发现私密 Gist 并按 `updatedAt` 与删除时间戳多端合并）；底栏悬停封面「制作人员」浮窗实时展示当前播放 **来源**。
- **☁️ 个人音乐云盘（网易云式跨设备曲库）**：原生直连 **OneDrive / Microsoft 365、Google Drive、百度网盘、夸克网盘、115网盘、WebDAV**（内置坚果云 / 123云盘 / Alist 快捷预设），支持扫码登录、可视化选目录、边播边缓存与自动点亮 Spotify 歌单里的 `spotify:local:` 灰歌。
- **✨ 流光背景 & 液态玻璃**：Apple Music 风格 GPU 流体网格背景（Flow）与 iOS 风格液态玻璃（Liquid Glass）质感，支持强度滑块连续调节。
- **🎤 逐字双语动效歌词 & 单曲独立校准**：纯 Go 原生多源歌词引擎（网易云 + QQ 音乐 QRC 解密 + LRCLIB），原句与译文同步逐字弹跳/扫光，支持间奏保留上一句、呼吸倒计时点，以及**按「歌曲 + 歌词源」独立记忆的 `±0.2s` 时间轴校准**（全端同步生效，不串歌）。
- **🏝️ 跨屏灵动岛 & 点击穿透桌面歌词**：自由拖动跨显示器、贴顶/悬浮胶囊自动切换、锁定点击穿透后移入/轻点即可浮出「解锁」按钮。
- **🎛️ Apple Music 风格迷你播放器（双形态 + 快捷加歌单 + 同步深浅外观）**：支持 **紧凑长条**（同心 `16px` 圆角 + 定向柔光内描边，静息态纯净封面无遮挡，点击封面一键喜欢/取消喜欢，悬停原地切出播控与 `⋯` 菜单，可一键添加到 Spotify 歌单或混合歌单）与 **渐变融底封面卡片**（满幅圆角封面平滑羽化融进控栏、零硬拼缝、全区可拖动且集成红心、加歌单与播控），右键小窗同样直达歌单入口，窗口右上角紧凑方角按钮一键从大窗直切迷你模式、小窗 `⤢` 一键返回主窗口，自动同步应用浅色/黑夜外观。
- **🌈 6 种全局同步进度条特效**：内置 **极光扫光（默认）、律动声波、呼吸光珠、星尘光点、彗星烟雾、经典极简** 6 种高颜值进度条样式，点击底栏 ✨「进度条样式」按钮、右键进度条/小窗或在设置中一键切换，主界面底栏、播放页与迷你播放器实时同步，黑白封面也能保持通透鲜亮。
- **🎵 无边框音符飘落开机动画**：冷启动时在透明桌面上直接飘落矢量音符，无白底成形 Sonora 音符后丝滑渐显主页；支持设置内一键开关并自动遵循系统「减少动态效果」。
- **🎨 统一歌曲封面、多音源搜索与快捷导航**：搜索页新增 **Spotify / 网易云 / QQ 音乐** 吸顶音源标签页（支持懒加载缓存与拖拽排序，首个标签自动保存为默认搜索源），Spotify 搜索页右侧与「设置 → 搜索」同步提供 **艺人 / 专辑 / 歌单 / 播客** 一键开关；全站歌单、我喜欢的音乐、最近播放与本地/云盘库统一支持专辑封面（可在设置中一键开关），支持简繁匹配、空格多词筛选、悬浮 **「定位当前播放」** 一键滚回在播曲目、点击底栏/列表歌名直达所属专辑、单击行播放按钮即刻起播，以及点喜欢/加歌单秒级原地更新。

---

## 1. 个人「音乐云盘」与本地音乐（跨设备同步）

把个人无损音频放进你自己的网盘，**换任何电脑登录 Sonora 都能直接流式播放，无需手动拷贝几 GB 歌曲**：

- **6 大云盘原生直连**：支持 **OneDrive / Microsoft 365**、**Google Drive**、**百度网盘**、**夸克网盘**、**115网盘** 与 **WebDAV**（坚果云 / 123云盘 / Alist / 群晖・飞牛 NAS）。
- **先登录，再可视化选目录**：夸克 / 115 支持内置窗口扫码一键登录；所有云盘登录后自动展开可视化文件夹浏览器（**单击选中、双击进入子目录**），选定音乐文件夹后才开始扫描，绝不误扫全盘。
- **极速扫盘 + 边播边缓存本地**：OneDrive 采用 `/delta` 扁平极速扫描，启动秒读本地索引；云盘歌曲点播时自动缓存到本机并解析高清内嵌专辑封面与标签，也支持点击 **「全部缓存到本地」** 批量离线化。
- **跨设备点亮 Spotify 歌单 & 一键上传**：云盘曲目自动匹配点亮 Spotify 歌单里原本灰掉的 `spotify:local:` 本地歌曲；本机歌曲右键可直接 **「上传到云盘」**；右键任意非歌曲音频可 **「从音乐库移除」**（不删原文件，并自动清理本地缓存）。
- **隐私安全**：所有网盘密码、Cookie 与 OAuth 刷新令牌均使用系统钥匙串（Windows DPAPI / macOS Keychain）加密保存在本机，不经过任何第三方服务器。

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/cloud-music-connect.webp" alt="连接 6 大音乐云盘与可视化目录选择"><br><b>6 大云盘连接 + 可视化选目录</b>：登录后单击选中文件夹、双击进入子目录。</td>
    <td width="50%"><img src="docs/screenshots/cloud-music-library.webp" alt="本地与云盘曲库高清专辑封面"><br><b>自动补全封面与标签</b>：云盘歌曲缓存到本地后自动亮出高清封面与完整元数据。</td>
  </tr>
</table>

<details>
<summary><b>📖 云盘免费配置指南（全部 0 费用、不绑卡，点击展开）</b></summary>

- **夸克网盘 / 115网盘**：无需任何申请，点「添加云盘」→ 选对应网盘 → 点击 **「扫码登录」**，在弹出窗口扫码即可自动完成连接并挑选音乐文件夹。
- **WebDAV（坚果云 / 123云盘 / Alist / NAS）**：点「添加云盘 → WebDAV」，选用一键预设或填入 WebDAV 地址与账号密码即可。
- **OneDrive / Microsoft 365**（免费申请自己的 Client ID，1 分钟完成）：
  1. 打开 [Azure 应用注册](https://portal.azure.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade) → 点 **「新注册」**（跳过订阅提示，无需绑卡）。
  2. 名称填 `Sonora`，受支持的账户类型选 **「任何组织目录中的账户和个人 Microsoft 账户」**（选仅个人账户同样自动兼容），重定向 URI 平台选 **「公共客户端/本机（移动和桌面）」** 并填 `http://127.0.0.1`。
  3. 复制生成的 **「应用程序(客户端) ID」** 填入 Sonora 即可浏览器一键授权。
- **Google Drive**：在 [Google Cloud Console](https://console.cloud.google.com/apis/dashboard) 启用 Google Drive API → 在「OAuth 同意屏幕」添加自己的 Gmail → 创建 **「桌面应用」** OAuth 凭据，将 Client ID 与 Secret 填入 Sonora 即可。
- **百度网盘**：在百度网盘开放平台免费创建应用（回调地址填 `http://127.0.0.1`），将 `AppKey` 与 `SecretKey` 填入 Sonora 即可。

</details>

---

## 2. 流光背景、液态玻璃与双语逐字歌词

- **流光背景（Flow）**：从当前专辑封面提取主色调，驱动 GPU 流体网格渐变随音乐柔和呼吸，切歌平滑过渡、暂停渐缓静止。
- **液态玻璃（Liquid Glass）**：iOS 风格磨砂折射质感覆盖底栏与悬浮控件，支持在设置中自由调节玻璃强度。
- **「律动」&「歌词」双语逐字动效**：中文译文随原句逐字/逐词弹性飞入、亮起封面主色微光并缓慢漂移；歌曲中段间奏自动保留上一句柔和淡暗的歌词并配合底部呼吸倒计时点。

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/stage-bilingual.webp" alt="律动模式双语逐字飞入与流光背景"><br><b>「律动」双语逐字舞台</b>：原词与中文译文同步逐字弹性亮起，指针移开自动隐藏播控栏。</td>
    <td width="50%"><img src="docs/screenshots/nowplaying-glass.webp" alt="流光背景与液态玻璃滚动歌词页"><br><b>「歌词」流光 + 液态玻璃</b>：逐字连续扫光与轻抬动效，原词与译文同步推进。</td>
  </tr>
</table>

---

## 3. 跨屏灵动岛 & 透明桌面歌词

- **自由拖动 & 跨显示器**：顶部灵动岛可自由拖动至任意位置或另一块显示器——拖离屏幕顶部自动切换为**圆角悬浮胶囊**，拖回任意屏幕顶部边缘自动**贴顶吸附**；多屏环境支持右键「词岛移至下一屏幕」。
- **锁定穿透 + 悬停一键解锁**：开启点击穿透锁定后不遮挡下方操作、无多余黑框；鼠标移入或轻点歌词区域即自动浮出可点击的 **「解锁」** 小胶囊。
- **多源双语词库开箱即用**：内置纯 Go 多源歌词引擎（零 `.NET` 依赖），聚合 **网易云音乐、QQ 音乐（本地解密 QRC）、LRCLIB**，原生解析 YRC / QRC / TTML / LYS / LYL / LRC，支持罗马音/跨文字体系别名匹配、手动选源与 `±0.5s` 轴偏移微调。

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/island-floating.png" alt="可拖动悬浮灵动岛"><br><b>悬浮灵动岛</b>：拖离顶部或拖至副屏后自动切换为独立圆角胶囊。</td>
    <td width="50%"><img src="docs/screenshots/fusion-locked-unlock.png" alt="锁定点击穿透态悬停浮出解锁按钮"><br><b>锁定态一键解锁</b>：保持点击穿透，移入或点击自动浮出「解锁」按钮。</td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/island.png" alt="贴顶灵动岛与彩色音频频谱"><br><b>贴顶灵动岛</b>：紧贴屏幕顶部边缘，集成动态音波柱与双语字幕。</td>
    <td width="50%"><img src="docs/screenshots/desktop-lyrics.png" alt="透明桌面双语歌词"><br><b>透明桌面歌词</b>：清晰双语描边字幕，支持单独设置中文字体。</td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/fusion.webp" alt="侧边双语歌词与选源面板"><br><b>侧边双语词面板</b>：独立字体缩放、译文开关与时间轴微调。</td>
    <td width="50%" align="center"><img src="docs/screenshots/fusion-menu.webp" height="280" alt="歌词右键快捷菜单"><br><b>多源检索与切换</b>：一键重搜网易云 / QQ 音乐 / LRCLIB 词源。</td>
  </tr>
</table>

---

## 4. 统一歌曲封面开关 & 吸顶胶囊搜索

- **全站列表统一专辑封面**：歌单、我喜欢的音乐、最近播放、每日推荐、艺人热门与本地/云盘音乐统一显示圆角专辑封面，可在 **「设置 → 外观 → 列表显示歌曲封面」** 一键开关。
- **吸顶胶囊搜索 & 简繁多词筛选**：滚动歌单或本地库时搜索框自动吸顶悬浮，支持 `Ctrl+F` 快捷聚焦、简繁互搜、空格多关键词组合，筛选后双击播放仍保留完整队列。
- **悬浮定位当前播放 & 点击歌名直达专辑**：歌单与本地/云盘曲库新增悬浮 **「定位当前播放」** 按钮，长列表一键定位到正在播放的歌曲；点击底栏当前播放歌名或曲目列表中的歌名可直接跳转所属专辑页，并支持单击曲目行播放按钮直接起播。

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/playlist-covers.png" alt="开启统一专辑封面与吸顶胶囊搜索"><br><b>开启专辑封面 + 吸顶胶囊搜索</b>：滚动时搜索与排序栏自动吸顶，每首歌展示圆角专辑缩略图与来源徽章。</td>
    <td width="50%"><img src="docs/screenshots/playlist-covers-off.png" alt="关闭专辑封面的极简列表模式与吸顶胶囊搜索"><br><b>关闭专辑封面（极简列表）</b>：在「设置 → 外观」一键切换为清爽无封面列表，吸顶搜索与排序保持一致。</td>
  </tr>
</table>

---

## 5. Apple Music 风格迷你播放器、6 种动效进度条 & 开机动画

- **主窗口 ↔ 迷你模式一键直切**：点击主窗口与全屏播放页右上角的紧凑圆角 **切换迷你模式** 按钮，直接将大窗口收起并切入悬浮迷你小窗；点击小窗右上角 `⤢` 即可无缝返回主窗口。支持 **紧凑长条**（`360 × 56`，严格同心 `16px` 圆角与内缩柔光描边，静息态封面纯净无角标，悬停封面点击一键喜欢/取消喜欢，中间悬停平滑切出 5 键播控 + `⋯` 更多菜单，支持把当前曲目直接加入 Spotify 歌单或混合歌单）与 **渐变融底封面卡片**（`232 × 324` 统一 `18px` 圆角底板，满幅封面底部通过 Oklab 羽化平滑融进控栏、整片封面均可直接拖动，下方集成红心喜欢、`⋯` 加歌单菜单、可拖动进度条与播控键），右键小窗同样直达歌单入口，自动同步主窗口浅色 / 黑夜外观并记忆拖动位置。
- **6 种高颜值进度条特效（全局同步可随时切换）**：点击主界面底栏音量旁的 ✨ **「进度条样式」** 按钮、右键进度条/迷你小窗，或在 **「设置 → 外观 → 进度条样式」** 中自由切换，**主界面底栏、播放页、律动舞台与迷你播放器**实时同步生效（自动适配黑白/暗色封面，绝不发灰脏字）：
  - **极光扫光（默认）**：柔和双色渐变轨道 + 轻盈白光流光缓缓扫过；
  - **律动声波**：微缩音轨波形柱，当前进度头附近细柱随音乐实时律动起伏；
  - **呼吸光珠**：双色细轨 + 末端晶莹光珠随节拍轻柔呼吸并泛出贴边微晕；
  - **星尘光点**：进度头轻盈散出清透 2px 星尘光点并闪烁消散；
  - 同时保留 **彗星烟雾** 与 **经典极简** 两种模式。
- **无边框音符飘落开机动画**：冷启动不弹出突兀大白窗，直接在透明桌面上飘落矢量音符，无白底成形 Sonora 音符后平滑渐显主窗口；可在 **「设置 → 外观 → 开机动画」** 一键开关，且自动遵循系统「减少动态效果」偏好。

<table>
  <tr>
    <td width="58%" align="center"><img src="docs/screenshots/mini-player-bar.png" alt="Apple Music 风格紧凑长条迷你播放器（浅色与黑夜模式）"><br><b>Apple Music 紧凑长条（浅色 / 黑夜模式）</b>：平时极简、悬停原地切播控，自动同步主应用深浅外观。</td>
    <td width="42%" align="center"><img src="docs/screenshots/mini-player-card.png" alt="Apple Music 风格渐变融底封面卡片迷你播放器（黑夜模式）"><br><b>渐变融底封面卡片（黑夜模式）</b>：满幅圆角封面自然羽化融进控栏，全区可直接拖动，集成红心喜欢与动效进度条。</td>
  </tr>
  <tr>
    <td colspan="2" align="center"><img src="docs/screenshots/progress-styles.png" alt="4 套全新全局同步进度条特效实机渲染：极光扫光、律动声波、呼吸光珠、星尘光点"><br><b>4 套全新全局同步进度条特效（Go 原生实机渲染）</b>：极光扫光 · 律动声波 · 呼吸光珠 · 星尘光点，底栏 ✨ 按钮一键实时切换。</td>
  </tr>
</table>

---

## 6. 网易云 & QQ 音乐歌单直连、五源混合歌单与智能多级回退

让 Spotify、网易云、QQ 音乐、本机无损与网盘曲库真正融为一体，**哪怕没有 Spotify 账号，也能直接用网易云 / QQ 音乐 + 本地/云盘畅听**：

- **独立「网易云歌单 / QQ 音乐歌单」分组与三账号体系**：
  - 侧栏歌单清晰划分为 **「置顶歌单」→「Spotify 歌单」→「网易云歌单」→「QQ 音乐歌单」→「混合歌单」→「我的收藏」**，均支持折叠、双列封面网格、统一置顶与自由从列表移除/一键恢复。
  - 在 **「设置 → 账号」** 卡片中统一管理 **Spotify（主账号）**、**网易云音乐（子账号）** 与 **QQ 音乐（子账号，支持 QQ/微信扫码）**，显示圆形头像、昵称、已同步歌单数与一键刷新/退出（退出自动清理对应 WebView Cookie 方便换号）；凭证使用系统钥匙串加密保存。
  - 也可免登录点击「网易云歌单」或「QQ 音乐歌单」右侧 `+`，直接粘贴分享文案、`163cn.tv` / `y.qq.com` 短链或纯数字歌单 ID 持久化添加到侧栏（自动补全超过千首的完整曲目）。
- **直连优先 + 音频流探测 + 跨平台多级自动回退**：
  - 播放网易云 / QQ 音乐曲目时默认走各自官方播放接口并精准按歌曲 ID / `songmid` 拉取逐行歌词与中文译文；播放前自动做轻量级 `Range` 音频流探测并轮询备用音质（`M800` → `M500` → `C400` + 自动 `media_mid`）与备用 CDN 节点，避免 403/404 触发播放错误直接跳过。
  - 遇到无版权、VIP 限制或仅限 30 秒试听段时，自动无缝接力到 **本机/云盘曲库 → Spotify 完整版 → 跨平台网易云曲库**（支持拉丁重音、简繁、日文新字体、`川嶋あい ↔ 川嶋愛` 类译名歌手、双向双语括号、`Full Ver.` 等广泛匹配；网易云回退检索严格校验「歌手 + 歌名」避免翻唱误播，Spotify 曲目触发 429 限流时自动冷却保护、绝不跨源播错版本）；底栏悬停封面「制作人员」浮窗底部 **「来源」** 行实时标明实际播放来源（如 `Spotify`、`网易云`、`QQ 音乐（已切换 Spotify）`、`QQ 音乐（已切换 网易云）`、`本机` 等）。
- **五源混合歌单、跨音源优先级去重 & GitHub Gist 跨设备云同步**：
  - 任意 Spotify、网易云、QQ 音乐、本机或云盘歌单均可一键整单导入混合歌单，支持 **一键打乱顺序** 与 **主按钮直接随机混播**；磁盘写入失败自动回滚保护，避免数据静默丢失。
  - 导入与随机播放均内置跨音源智能去重，同一首歌在不同来源同时存在时自动跳过重复项，并严格遵循 **`Spotify > 本地/云盘 > 网易云 > QQ 音乐`** 优先级（导入更高优先级音源时自动原位升级）。
  - **GitHub Gist 跨设备自动同步**：在 **「设置 → 混合歌单云同步」** 中填入仅勾选 `gist` 权限的 GitHub Personal Access Token（使用系统钥匙串加密保存），无需手动复制 Gist ID——首台设备自动创建私密 Gist（`sonora-hybrid-playlists.json`），其他设备填入同一个 Token 即可自动发现并拉取；支持启动自动同步、改动后 3 秒防抖自动上传与手动「立即同步」，按歌单 `updatedAt` 合并标题、多端新增曲目自动并集去重，删歌与删歌单通过删除时间戳可靠同步到其他设备。

<details open>
<summary><b>📖 混合歌单 GitHub Gist 跨设备云同步使用教程（3 步完成，免费、无需服务器）</b></summary>

1. **生成仅含 `gist` 权限的 GitHub Token**：
   - 打开 [GitHub Classic Token 创建页](https://github.com/settings/tokens/new)，随意填写备注（如 `Sonora Sync`）、选择过期时间（可选 `No expiration`）。
   - 权限列表里**只勾选最底部的 `gist`（Create gists）这一项**（其余 `repo`、`workflow`、`admin:*` 等全部不勾），拉到页面底部点击 **Generate token** 并复制生成的 `ghp_...`。
2. **第一台设备（已有混合歌单的电脑）首次上传**：
   - 打开 Sonora → **「设置 → 混合歌单云同步」** → 粘贴刚才复制的 Token → 点击 **「保存并同步」**。
   - Sonora 会自动在你的 GitHub 账号下创建一个**私密 Gist**（`sonora-hybrid-playlists.json`，仅你自己可见）并将本地混合歌单上传。
3. **其他设备（如办公室电脑 / Mac）一键同步**：
   - 在另一台电脑打开 Sonora → **「设置 → 混合歌单云同步」** → 粘贴**同一个 Token** → 点击 **「保存并同步」**。
   - 无需手动复制 Gist ID，Sonora 会自动发现该私密 Gist 并与本地歌单智能合并；之后两台电脑无需同时开机——每次启动自动拉取合并，本地增删改歌单后 3 秒自动上传。

</details>
- **单曲独立歌词时间校准**：
  - 歌词时间偏移按 **「歌曲 + 歌词源」** 独立记忆并持久化，桌面歌词、顶部灵动岛、侧边双语面板、Now Playing 与律动舞台完全同步，提供 `±0.2s` 精细微调与点击归零。

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/hybrid-playlist.png" alt="五源混合歌单与悬浮定位当前播放（浅色模式）"><br><b>五源混合歌单（浅色模式）</b>：Spotify、网易云、QQ 音乐、本机与云盘同单混排，支持悬浮「定位当前播放」、一键随机混播与智能去重。</td>
    <td width="50%"><img src="docs/screenshots/hybrid-playlist-dark.png" alt="五源混合歌单与侧栏多音源歌单分组（黑夜模式）"><br><b>五源混合歌单（黑夜模式）</b>：深色封面渐变顶光 + 液态玻璃底栏，多音源徽章清晰直观。</td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/gist-sync-settings.png" alt="设置页混合歌单 GitHub Gist 云同步（浅色模式）"><br><b>混合歌单 GitHub Gist 云同步（浅色模式）</b>：填入带 <code>gist</code> 权限的 Token 一键保存并同步，自动发现私密 Gist。</td>
    <td width="50%"><img src="docs/screenshots/gist-sync-settings-dark.png" alt="设置页混合歌单 GitHub Gist 云同步（黑夜模式）"><br><b>混合歌单 GitHub Gist 云同步（黑夜模式）</b>：实时显示已连接 Gist、上次同步时间与混合歌单数量，支持一键立即同步或关闭。</td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/dual-account-settings.png" alt="设置页 Spotify 主账号与网易云、QQ 音乐子账号统一卡片（浅色模式）"><br><b>三账号统一管理（浅色模式）</b>：Spotify 主账号与网易云 / QQ 音乐子账号统一头像样式，一键刷新歌单。</td>
    <td width="50%"><img src="docs/screenshots/dual-account-settings-dark.png" alt="设置页 Spotify 主账号与网易云、QQ 音乐子账号统一卡片（黑夜模式）"><br><b>三账号统一管理（黑夜模式）</b>：深色外观下的统一三账号卡片、液态玻璃与进度条设置。</td>
  </tr>
  <tr>
    <td colspan="2" align="center"><img src="docs/screenshots/home-multisource.png" alt="Sonora v1.2.6 主页与置顶歌单、Spotify / 网易云 / QQ 音乐 / 混合歌单侧栏及多音源搜索"><br><b>Sonora v1.2.6 主页总览</b>：置顶歌单、Spotify / 网易云 / QQ 音乐 / 混合歌单清晰分层，配合多音源搜索、液态玻璃与动效进度条。</td>
  </tr>
</table>

---

## 下载与开始使用

1. 前往 **[Sonora Releases](https://github.com/hfx123456/Sonora/releases/latest)** 下载最新版本：
   - **Windows**：推荐下载一键安装包 `sonora-setup-1.2.6-amd64.exe`（自动创建快捷方式并按需安装 WebView2）；或下载便携版 `Sonora-1.2.6-windows-amd64.zip` 解压即用。
   - **macOS**：下载通用镜像 `sonora-1.2.6.dmg`（同时支持 Apple Silicon 与 Intel），拖入「应用程序」即可；因未进行 Apple 公证，首次打开请右键「打开」或在「系统设置 → 隐私与安全性」中允许运行。
2. 全程纯 Go 原生编译（仅约 20 MB），**无需额外安装 `.NET` 或任何第三方运行库**。

## 数据隔离与自动更新

- **独立双开不冲突**：使用独立单实例锁、应用标识（`dev.hfx123456.sonora`）与数据目录（`%APPDATA%\Sonora` / `%LOCALAPPDATA%\Sonora`），可与原版 MySpotify 并行运行；首次启动自动迁移旧配置且保留原目录不动。
- **独立更新源**：支持在「设置 → 关于」一键检查并更新至最新 Release。

## 致谢与声明

- **[margbug01/MySpotify](https://github.com/margbug01/MySpotify)**（**AGPL-3.0**）：Spotify 首页浏览、搜索、歌单、专辑、艺人、喜欢与收藏、在线播放、MV、播客、系统媒体键、全局快捷键、托盘及基础客户端架构来自上游 MySpotify，完整保留 **AGPL-3.0** 开源协议。
- **[egoist/mygo](https://github.com/egoist/mygo)**（**MIT**）：原生跨平台桌面界面、动画弹簧、液态玻璃材质与 GPU 着色器管线均基于 MyGo 构建。
- **[WXRIW / Lyricify](https://github.com/WXRIW/Lyricify-App)**：
  - **[Lyricify Lyrics Helper](https://github.com/WXRIW/Lyricify-Lyrics-Helper)**（**Apache-2.0**）：提供网易云音乐、QQ 音乐（QRC 解密）与 LRCLIB 多源双语歌词检索与解析。
  - **[Lyricify Backgrounds](https://github.com/WXRIW/Lyricify-Backgrounds)**（**Apache-2.0**）：动态背景着色器效果参考自 iOS Classic 背景实现。
  - **Dynamic Lyrics Island（动态歌词岛）概念**（**CC BY-SA 4.0**）：顶部词岛与桌面歌词视觉交互参考自 Lyricify 官方设计。
- 更多依赖与完整第三方许可原文见 [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) 与 `licenses/` 目录。

Sonora 为非官方个人开源项目，与 Spotify 无关；在线功能依赖网页播放器内部接口，请仅使用自己的账号。

## 从源码构建

```powershell
$env:CGO_ENABLED = '0'
go test ./internal/...
go build -trimpath -ldflags='-H windowsgui -s -w' -o Sonora.exe .
```

更多开发细节见 [DEVELOPMENT.md](DEVELOPMENT.md)、[FUSION.md](FUSION.md) 与 [CHANGELOG.md](CHANGELOG.md)。
