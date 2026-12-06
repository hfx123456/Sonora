# Sonora

[简体中文](README.md) | [English](README.en.md) | **日本語** | [한국어](README.ko.md) | [Español](README.es.md)

Sonora は、Spotify、NetEase Cloud Music（網易雲音楽）、QQ Music の楽曲と、自分のパソコンやクラウドに保存した音源を一緒に聴ける、Windows・macOS 向けのデスクトッププレーヤーです。Go と MyGo で開発されています。

![Sonora の再生画面、デスクトップ歌詞、クラウド音楽ライブラリ](docs/screenshots/sonora-showcase.png)

## 曲を探して、一つのプレイリストにまとめる

曲名やアーティスト名を一度入力すると、検索語をそのままに、タブで Spotify、NetEase、QQ Music の検索結果を切り替えられます。NetEase と QQ Music のプレイリストは、共有リンクから追加することも、ログインしたアカウントから選ぶこともできます。

混合プレイリストには、これらの配信サービス、ローカルファイル、クラウドの曲を追加できます。同じ曲を別のサービスから取り込んだ場合は重複をまとめます。元の配信先で再生できないときは、ライブラリや別のサービスから曲名とアーティストが一致する音源を探します。リストをスクロールしても検索欄は上部に残り、再生中の曲の位置にも戻れます。

![配信元の異なる曲をまとめた混合プレイリスト](docs/screenshots/hybrid-playlist.png)

## 自分の音源を聴く

ローカルフォルダーのほか、OneDrive、Google Drive、百度網盤、夸克網盤、115 網盤、WebDAV に対応しています。WebDAV 経由で NAS にも接続できます。取り込みたいフォルダーを選ぶと、その中の曲がライブラリに並びます。クラウドの曲は再生時に端末にキャッシュされ、ファイルに埋め込まれたジャケットやタグも読み込まれます。

## 歌詞とミニプレーヤー

再生画面の背景にはジャケットの色が反映され、曲に合わせて原文と訳文がハイライトされます。歌詞はウィンドウ内のパネル、透明なデスクトップ字幕、画面上部のカプセルで表示できます。カプセルは別のモニターに移動でき、デスクトップ字幕はクリックを背後のウィンドウに通せます。歌詞が早い、または遅い場合は、曲と歌詞の取得元ごとにタイミングを調整できます。

右上のボタンでミニプレーヤーに切り替えられます。細いバーとジャケット付きカードの2種類があり、再生位置バーには6種類の表示スタイルがあります。

![原文と訳文を表示した再生画面](docs/screenshots/stage-bilingual.webp)

## 混合プレイリストを他のパソコンと同期する

1. GitHub で `gist` スコープだけを選び、[Personal Access Token (classic) を作成](https://github.com/settings/tokens/new)します。
2. 1台目の Sonora の設定から混合プレイリストのクラウド同期を開き、トークンを入力して保存・同期します。
3. 2台目でも同じトークンを設定します。Sonora が対応する Gist を自動で見つけ、両方の端末の曲をまとめます。Gist ID の入力は不要です。

## インストールとビルド

[最新版をダウンロード](https://github.com/hfx123456/Sonora/releases/latest)。Windows ではインストーラーを実行するか、ポータブル版の ZIP を展開してください。macOS では DMG を開き、Sonora を「アプリケーション」にドラッグします。更新は設定の「概要」から確認できます。

Windows でソースからビルドする場合は、リポジトリのルートで次の PowerShell コマンドを実行します。

```powershell
$env:CGO_ENABLED = '0'
go test ./internal/...
go build -trimpath -ldflags='-H windowsgui -s -w' -o Sonora.exe .
```

## クレジットとライセンス

Sonora は [MySpotify](https://github.com/margbug01/MySpotify) を基にした [AGPL-3.0](LICENSE) のソフトウェアです。ネイティブ UI には [MyGo](https://github.com/egoist/mygo)、歌詞検索や背景表現には [Lyricify](https://github.com/WXRIW/Lyricify-App) の成果を利用しています。詳細は[第三者ライセンス一覧](THIRD-PARTY-NOTICES.md)をご覧ください。
