package localmusic

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Overlapping sources import each audio file once, read its length and keep its path and sidecar lyrics.
func TestScanLocalSources(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "中文目录")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "歌手 - 歌名.wav")
	data := make([]byte, 44+16000*2*3)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], 16000)
	binary.LittleEndian.PutUint32(data[28:], 32000)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(len(data)-44))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "歌手 - 歌名.lrc"), []byte("[00:01.00]第一句"), 0o600); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(folder, "protected.m4p"), []byte("not playable"), 0o600)
	tracks, warnings := Scan([]string{root, folder, path}, "")
	if len(warnings) != 0 || len(tracks) != 1 {
		t.Fatalf("tracks=%v warnings=%v", tracks, warnings)
	}
	track := tracks[0]
	if track.Name != "歌名" || track.ArtistNames() != "歌手" || track.Length() != 3*time.Second || track.LocalPath != path || !track.Local() {
		t.Fatalf("metadata: %+v", track)
	}
	if Lyrics(track) != "[00:01.00]第一句" {
		t.Fatal("sidecar lyrics were not read")
	}
	os.Remove(path)
	tracks, _ = Scan([]string{root}, "")
	if len(tracks) != 0 {
		t.Fatal("deleted file remained in a rescan")
	}
}

// Files whose bytes are unavailable stay visible but cannot be played as if they were downloaded.
func TestUnavailableLocalFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unavailable.mp3")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tracks, warnings := Scan([]string{path}, "")
	if len(tracks) != 1 || len(warnings) != 1 || tracks[0].Playable() || tracks[0].LocalError == "" {
		t.Fatalf("unavailable file: %+v, warnings %v", tracks, warnings)
	}
}

// Non-MP3 files containing 0xFF 0xFB sync bytes and MP3s with corrupt ID3 lengths must not produce fake or negative durations.
func TestDurationRejectsNonMP3AndCorruptID3(t *testing.T) {
	dir := t.TempDir()
	ogg := filepath.Join(dir, "sample.ogg")
	// Fake MP3 sync word 0xFF 0xFB 0x90 0x00 inside a non-MP3 file.
	oggBytes := append([]byte("OggS\x00\x02"), 0xff, 0xfb, 0x90, 0x00)
	oggBytes = append(oggBytes, make([]byte, 4096)...)
	if err := os.WriteFile(ogg, oggBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	tr, err := Read(ogg, "")
	if err != nil || tr.Duration != 0 {
		t.Fatalf("expected 0 duration for .ogg with MP3 sync bytes, got %d err=%v", tr.Duration, err)
	}

	badMP3 := filepath.Join(dir, "bad.mp3")
	// ID3 header claiming size larger than file followed by a sync word.
	id3 := []byte{'I', 'D', '3', 3, 0, 0, 0x0f, 0x7f, 0x7f, 0x7f, 0xff, 0xfb, 0x90, 0x00}
	if err := os.WriteFile(badMP3, id3, 0o600); err != nil {
		t.Fatal(err)
	}
	tr2, err := Read(badMP3, "")
	if err != nil || tr2.Duration < 0 {
		t.Fatalf("corrupt ID3 produced negative duration: %d err=%v", tr2.Duration, err)
	}
}

// Rescanning unchanged local audio files reuses the persisted metadata index and invalidates when size or mtime changes.
func TestScanLocalIndexCache(t *testing.T) {
	root := t.TempDir()
	cacheRoot := t.TempDir()
	coverDir := filepath.Join(cacheRoot, "local-covers")
	path := filepath.Join(root, "Artist - Song.wav")
	makeWav := func(seconds int) []byte {
		data := make([]byte, 44+16000*2*seconds)
		copy(data, "RIFF")
		binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
		copy(data[8:], "WAVEfmt ")
		binary.LittleEndian.PutUint32(data[16:], 16)
		binary.LittleEndian.PutUint16(data[20:], 1)
		binary.LittleEndian.PutUint16(data[22:], 1)
		binary.LittleEndian.PutUint32(data[24:], 16000)
		binary.LittleEndian.PutUint32(data[28:], 32000)
		binary.LittleEndian.PutUint16(data[32:], 2)
		binary.LittleEndian.PutUint16(data[34:], 16)
		copy(data[36:], "data")
		binary.LittleEndian.PutUint32(data[40:], uint32(len(data)-44))
		return data
	}
	if err := os.WriteFile(path, makeWav(2), 0o600); err != nil {
		t.Fatal(err)
	}
	tracks, warnings := Scan([]string{root}, coverDir)
	if len(warnings) != 0 || len(tracks) != 1 || tracks[0].Length() != 2*time.Second {
		t.Fatalf("initial scan: tracks=%+v warnings=%v", tracks, warnings)
	}
	idxPath := localIndexPath(coverDir)
	if _, err := os.Stat(idxPath); err != nil {
		t.Fatalf("expected index file at %s: %v", idxPath, err)
	}
	// Mutate the cached track name on disk while keeping size/mtime identical to prove the cache is hit.
	idx := loadLocalIndex(idxPath)
	abs, _ := filepath.Abs(path)
	key := dedupPathKey(abs)
	entry := idx[key]
	entry.Track.Name = "Cached Title"
	idx[key] = entry
	saveLocalIndex(idxPath, idx)

	tracks2, warnings2 := Scan([]string{root}, coverDir)
	if len(warnings2) != 0 || len(tracks2) != 1 || tracks2[0].Name != "Cached Title" {
		t.Fatalf("expected cached hit, got tracks=%+v warnings=%v", tracks2, warnings2)
	}
	// Changing the file size invalidates the cache and re-reads the actual file.
	if err := os.WriteFile(path, makeWav(4), 0o600); err != nil {
		t.Fatal(err)
	}
	tracks3, warnings3 := Scan([]string{root}, coverDir)
	if len(warnings3) != 0 || len(tracks3) != 1 || tracks3[0].Name != "Song" || tracks3[0].Length() != 4*time.Second {
		t.Fatalf("expected cache invalidation, got tracks=%+v warnings=%v", tracks3, warnings3)
	}
}
