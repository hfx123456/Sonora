package localmusic

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/dhowden/tag"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"

	"vinyl/internal/spotify"
)

func Supported(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3", ".flac", ".m4a", ".wav", ".ogg", ".opus", ".aac":
		return true
	}
	return false
}

func isPlayableLocalFile(info fs.FileInfo) bool {
	if info == nil {
		return false
	}
	return info.Mode()&(os.ModeDir|os.ModeSymlink|os.ModeNamedPipe|os.ModeSocket|os.ModeDevice|os.ModeCharDevice) == 0
}

func dedupPathKey(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

func shrinkLocalCover(data []byte) []byte {
	const maxDim = 640
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || max(cfg.Width, cfg.Height) <= maxDim {
		return data
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return data
	}
	r := img.Bounds()
	long := max(r.Dx(), r.Dy())
	if long <= maxDim {
		return data
	}
	out := image.NewRGBA(image.Rect(0, 0, max(1, r.Dx()*maxDim/long), max(1, r.Dy()*maxDim/long)))
	xdraw.ApproxBiLinear.Scale(out, out.Bounds(), img, r, xdraw.Src, nil)
	var buf bytes.Buffer
	opaque := false
	if o, ok := img.(interface{ Opaque() bool }); ok && o.Opaque() {
		opaque = true
	}
	if opaque {
		if jpeg.Encode(&buf, out, &jpeg.Options{Quality: 90}) == nil && buf.Len() < len(data) {
			return buf.Bytes()
		}
	} else {
		if png.Encode(&buf, out) == nil && buf.Len() < len(data) {
			return buf.Bytes()
		}
	}
	return data
}

func writeCoverAtomic(coverDir, cover string, data []byte) error {
	if _, err := os.Stat(cover); err == nil {
		return nil
	}
	data = shrinkLocalCover(data)
	if err := os.MkdirAll(coverDir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(coverDir, "cover-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmpName)
		if werr != nil {
			return werr
		}
		return cerr
	}
	if err := os.Rename(tmpName, cover); err != nil {
		os.Remove(tmpName)
		if _, statErr := os.Stat(cover); statErr == nil {
			return nil
		}
		return err
	}
	return nil
}

type localIndexEntry struct {
	Size        int64         `json:"size"`
	ModUnixNano int64         `json:"mod"`
	Track       spotify.Track `json:"track"`
}

func localIndexPath(coverDir string) string {
	if coverDir == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(coverDir), "local-index.json")
}

func loadLocalIndex(path string) map[string]localIndexEntry {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out map[string]localIndexEntry
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	return out
}

func saveLocalIndex(path string, index map[string]localIndexEntry) {
	if path == "" {
		return
	}
	data, err := json.Marshal(index)
	if err != nil {
		return
	}
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, "local-index-*.tmp")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmpName, path) != nil {
		os.Remove(tmpName)
	}
}

func localFileURLExists(address string) bool {
	if address == "" {
		return true
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "file" {
		return true
	}
	path := parsed.Path
	if parsed.Host != "" && !strings.EqualFold(parsed.Host, "localhost") {
		path = "//" + parsed.Host + path
	} else if len(path) > 2 && path[0] == '/' && path[2] == ':' {
		path = path[1:]
	}
	_, err = os.Stat(filepath.FromSlash(path))
	return err == nil
}

func Scan(roots []string, coverDir string) ([]spotify.Track, []string) {
	var tracks []spotify.Track
	var warnings []string
	seen := map[string]bool{}
	idxPath := localIndexPath(coverDir)
	cached := loadLocalIndex(idxPath)
	nextIndex := map[string]localIndexEntry{}
	dirty := false
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("%s：%v", path, err))
				return nil
			}
			if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !Supported(path) {
				return nil
			}
			absolute, err := filepath.Abs(path)
			if err != nil {
				return nil
			}
			key := dedupPathKey(absolute)
			if seen[key] {
				return nil
			}
			seen[key] = true
			if cached != nil {
				if info, ierr := entry.Info(); ierr == nil && isPlayableLocalFile(info) && !cloudOnly(info) && info.Size() > 0 {
					if hit, ok := cached[key]; ok && hit.Size == info.Size() && hit.ModUnixNano == info.ModTime().UnixNano() && hit.Track.LocalPath == absolute && !hit.Track.Unplayable && localFileURLExists(hit.Track.Album.PicURL) {
						nextIndex[key] = hit
						tracks = append(tracks, hit.Track)
						return nil
					}
				}
			}
			track, err := Read(absolute, coverDir)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("%s：%v", path, err))
				if track.ID != "" {
					track.Unplayable, track.LocalError = true, err.Error()
					tracks = append(tracks, track)
				}
				return nil
			}
			if idxPath != "" {
				if info, ierr := entry.Info(); ierr == nil && isPlayableLocalFile(info) {
					nextIndex[key] = localIndexEntry{
						Size:        info.Size(),
						ModUnixNano: info.ModTime().UnixNano(),
						Track:       track,
					}
					dirty = true
				}
			}
			tracks = append(tracks, track)
			return nil
		})
		if err != nil {
			warnings = append(warnings, err.Error())
		}
	}
	if idxPath != "" && (dirty || len(nextIndex) != len(cached)) {
		saveLocalIndex(idxPath, nextIndex)
	}
	slices.SortFunc(tracks, func(first, second spotify.Track) int {
		if first.Unplayable != second.Unplayable {
			if first.Unplayable {
				return 1
			}
			return -1
		}
		return cmp.Or(strings.Compare(strings.ToLower(first.Name), strings.ToLower(second.Name)), strings.Compare(first.LocalPath, second.LocalPath))
	})
	return tracks, warnings
}

func Read(path, coverDir string) (spotify.Track, error) {
	sum := sha256.Sum256([]byte(path))
	track := spotify.Track{ID: "local:" + hex.EncodeToString(sum[:16]), LocalPath: path, Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))}
	if info, err := os.Stat(path); err == nil && cloudOnly(info) {
		return track, fmt.Errorf("OneDrive 云端文件尚未下载到本机")
	}
	file, err := os.Open(path)
	if err != nil {
		return track, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !isPlayableLocalFile(info) {
		return track, fmt.Errorf("无法读取音频文件")
	}
	var probe [1]byte
	if _, err := file.ReadAt(probe[:], 0); err != nil {
		return track, err
	}
	track.Duration = duration(file, info.Size(), strings.ToLower(filepath.Ext(path))).Milliseconds()
	file.Seek(0, 0)
	if metadata, err := tag.ReadFrom(file); err == nil {
		track.Name = cmp.Or(strings.TrimSpace(metadata.Title()), track.Name)
		if artist := cmp.Or(strings.TrimSpace(metadata.Artist()), strings.TrimSpace(metadata.AlbumArtist())); artist != "" {
			track.Artists = []spotify.Artist{{Name: artist}}
		}
		track.Album.Name = strings.TrimSpace(metadata.Album())
		track.LocalLyrics = metadata.Lyrics()
		if picture := metadata.Picture(); picture != nil && len(picture.Data) <= 10<<20 && coverDir != "" {
			hash := sha256.Sum256(picture.Data)
			cover := filepath.Join(coverDir, hex.EncodeToString(hash[:16])+".img")
			if writeCoverAtomic(coverDir, cover, picture.Data) == nil {
				track.Album.PicURL = spotify.FileURL(cover)
			}
		}
	}
	if len(track.Artists) == 0 {
		if artist, title, ok := strings.Cut(track.Name, " - "); ok {
			track.Artists = []spotify.Artist{{Name: artist}}
			track.Name = title
		}
	}
	if track.Album.PicURL == "" {
		for _, name := range []string{"cover.jpg", "cover.png", "folder.jpg", "folder.png"} {
			cover := filepath.Join(filepath.Dir(path), name)
			if info, err := os.Stat(cover); err == nil && isPlayableLocalFile(info) && !cloudOnly(info) && info.Size() <= 10<<20 {
				track.Album.PicURL = spotify.FileURL(cover)
				break
			}
		}
	}
	return track, nil
}

func decodeLyricsBytes(data []byte) string {
	if len(data) >= 2 && (data[0] == 0xff && data[1] == 0xfe || data[0] == 0xfe && data[1] == 0xff) {
		if decoded, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(data); err == nil {
			return string(decoded)
		}
	}
	if strings.ToValidUTF8(string(data), "") != string(data) {
		if decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data); err == nil {
			return string(decoded)
		}
	}
	return strings.TrimPrefix(string(data), "\ufeff")
}

func Lyrics(track spotify.Track) string {
	if track.CloudURL != "" {
		if text := cloudLyrics(track.CloudURL, track.CloudLyricsURL); text != "" {
			return text
		}
		return track.LocalLyrics
	}
	if track.LocalPath == "" {
		return track.LocalLyrics
	}
	path := strings.TrimSuffix(track.LocalPath, filepath.Ext(track.LocalPath)) + ".lrc"
	if data, err := os.ReadFile(path); err == nil && len(data) <= 2<<20 {
		return decodeLyricsBytes(data)
	}
	return track.LocalLyrics
}
