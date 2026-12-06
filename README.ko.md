# Sonora

[简体中文](README.md) | [English](README.en.md) | [日本語](README.ja.md) | **한국어** | [Español](README.es.md)

Sonora는 Spotify, NetEase Cloud Music(网易云音乐), QQ Music의 곡을 내 컴퓨터와 클라우드에 저장한 음악과 함께 들을 수 있는 Windows·macOS용 데스크톱 플레이어입니다. Go와 MyGo로 만들었습니다.

![Sonora의 재생 화면, 데스크톱 가사, 클라우드 음악 라이브러리](docs/screenshots/sonora-showcase.png)

## 한 번 검색하고 하나의 플레이리스트에 담기

곡명이나 아티스트 이름을 입력한 뒤 탭을 누르면 같은 검색어로 Spotify, NetEase, QQ Music의 결과를 비교할 수 있습니다. NetEase와 QQ Music 플레이리스트는 공유 링크를 붙여 넣거나 로그인한 계정의 목록에서 골라 추가합니다.

혼합 플레이리스트에는 세 서비스의 곡과 로컬·클라우드 파일을 함께 담을 수 있습니다. 여러 곳에서 같은 곡을 가져오면 중복을 정리하고, 원래 서비스에서 재생할 수 없는 곡은 라이브러리나 다른 서비스에서 제목과 아티스트가 일치하는 음원을 찾습니다. 목록을 내려도 검색창은 상단에 남습니다. 현재 재생 중인 곡의 위치로 바로 돌아갈 수도 있습니다.

![여러 서비스에서 가져온 곡을 담은 혼합 플레이리스트](docs/screenshots/hybrid-playlist.png)

## 내 컴퓨터와 클라우드에서 음악 듣기

로컬 폴더 외에 OneDrive, Google Drive, 바이두 클라우드(百度网盘), Quark(夸克网盘), 115网盘, WebDAV를 지원합니다. WebDAV로 NAS도 연결할 수 있습니다. 가져올 폴더를 고르면 그 안의 곡이 라이브러리에 표시됩니다. 클라우드 음원은 재생할 때 로컬에 캐시하며 파일에 포함된 앨범 표지와 태그도 읽어 옵니다.

## 가사와 미니 플레이어

재생 화면의 배경색은 앨범 표지에 맞춰 바뀌고, 원문 가사와 번역이 노래에 맞춰 강조됩니다. 가사를 앱 안의 패널, 바탕 화면의 투명한 두 줄 자막, 화면 상단의 캡슐 중 원하는 방식으로 띄울 수 있습니다. 캡슐을 다른 모니터로 옮기거나, 가사 아래 창을 그대로 클릭하도록 설정할 수도 있습니다. 가사가 어긋나면 곡과 가사 제공처별로 타이밍을 조정합니다.

오른쪽 위 버튼으로 미니 플레이어를 열어 간결한 막대형 또는 앨범 표지가 있는 카드형을 선택하세요. 재생 진행 막대는 여섯 가지 스타일을 지원합니다.

![원문과 번역이 함께 나오는 가사 화면](docs/screenshots/stage-bilingual.webp)

## 컴퓨터 간 혼합 플레이리스트 동기화

1. GitHub에서 `gist` 권한만 선택해 [Personal Access Token (classic)을 발급](https://github.com/settings/tokens/new)합니다.
2. 첫 번째 컴퓨터에서 Sonora 설정의 혼합 플레이리스트 클라우드 동기화 항목에 토큰을 입력하고 저장 및 동기화를 누릅니다.
3. 다른 컴퓨터에도 같은 토큰을 입력합니다. Sonora가 해당 Gist를 찾아 두 기기의 곡 목록을 병합하므로 Gist ID를 따로 입력할 필요가 없습니다.

## 설치 및 빌드

[최신 릴리스 다운로드](https://github.com/hfx123456/Sonora/releases/latest). Windows에서는 설치 프로그램을 실행하거나 포터블 ZIP 파일을 풀어 사용하세요. macOS에서는 DMG 파일을 열고 Sonora를 응용 프로그램 폴더로 드래그하세요. 설정의 앱 정보에서 업데이트를 확인할 수 있습니다.

Windows에서 직접 빌드하려면 저장소 루트에서 다음 PowerShell 명령을 실행하세요.

```powershell
$env:CGO_ENABLED = '0'
go test ./internal/...
go build -trimpath -ldflags='-H windowsgui -s -w' -o Sonora.exe .
```

## 제작 기반 및 라이선스

Sonora는 [MySpotify](https://github.com/margbug01/MySpotify)를 기반으로 한 [AGPL-3.0](LICENSE) 소프트웨어입니다. 네이티브 UI에는 [MyGo](https://github.com/egoist/mygo)를 사용하고, 가사 검색과 배경 효과에는 [Lyricify](https://github.com/WXRIW/Lyricify-App) 프로젝트의 작업을 활용합니다. 자세한 내용은 [제3자 라이선스 고지](THIRD-PARTY-NOTICES.md)를 참고하세요.
