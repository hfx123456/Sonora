//go:build windows && (amd64 || arm64)

package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
	"vinyl/internal/spotify"
)

// Windows decodes local and authenticated HTTP audio without starting a browser.
func TestNativeFilePlayback(t *testing.T) {
	if mfCreateReader.Find() != nil {
		t.Skip("Media Foundation unavailable")
	}
	var wav bytes.Buffer
	wav.WriteString("RIFF")
	binary.Write(&wav, binary.LittleEndian, uint32(36+192000))
	wav.WriteString("WAVEfmt ")
	binary.Write(&wav, binary.LittleEndian, []uint32{16, 0x10001, 48000, 96000, 0x100002})
	wav.WriteString("data")
	binary.Write(&wav, binary.LittleEndian, uint32(192000))
	wav.Write(make([]byte, 192000))
	path := filepath.Join(t.TempDir(), "sample.wav")
	if err := os.WriteFile(path, wav.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test") != "song" {
			w.WriteHeader(403)
			return
		}
		http.ServeContent(w, r, "sample.wav", time.Time{}, bytes.NewReader(wav.Bytes()))
	}))
	defer srv.Close()
	for key, m := range map[string]*spotify.Media{"local": {LocalPath: path}, "remote": {File: srv.URL + "/song.wav", Headers: map[string]string{"X-Test": "song"}}} {
		t.Run(key, func(t *testing.T) {
			out := openWindowsAudio(context.Background(), m)
			if out == nil {
				t.Fatal("native reader rejected WAV")
			}
			defer out.Close()
			if out.Duration() != 2*time.Second {
				t.Fatal(out.Duration())
			}
			out.Seek(time.Second)
			if out.Position() != time.Second {
				t.Fatal(out.Position())
			}
		})
	}
}
