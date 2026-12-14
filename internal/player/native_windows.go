//go:build windows && (amd64 || arm64)

package player

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo/audio"
	"golang.org/x/sys/windows"
	"vinyl/internal/spotify"
)

func init() { openNative = openWindowsAudio }

// The source reader runs on one MTA thread. Only decoded samples cross
// into MyGo's bounded streaming buffer, never COM interfaces.
type mfDecoder struct {
	rate, channels int
	frames         int64
	requests       chan mfRequest
	reply          chan mfResult
	failed         atomic.Bool
}
type mfRequest struct {
	dst   []float32
	frame int64
}
type mfResult struct {
	n   int
	err error
}

func (d *mfDecoder) SampleRate() int { return d.rate }
func (d *mfDecoder) Channels() int   { return d.channels }
func (d *mfDecoder) Len() int64      { return d.frames }
func (d *mfDecoder) Close() error    { close(d.requests); return nil }
func (d *mfDecoder) Read(dst []float32) (int, error) {
	d.requests <- mfRequest{dst: dst}
	r := <-d.reply
	d.failed.Store(r.err != nil && r.err != io.EOF)
	return r.n, r.err
}
func (d *mfDecoder) SetPosition(frame int64) error {
	d.requests <- mfRequest{frame: frame}
	r := <-d.reply
	d.failed.Store(r.err != nil)
	return r.err
}

type windowsOutput struct {
	audioOut
	decoder *mfDecoder
	cancel  context.CancelFunc
}

func (o *windowsOutput) Close()             { o.cancel(); o.Player.Close() }
func (o *windowsOutput) decodeFailed() bool { return o.decoder.failed.Load() }

// Use the same range and redirect handling as web playback. The reader
// sees only a random loopback URL, never the provider's credentials.
func nativeURL(ctx context.Context, m *spotify.Media) (string, error) {
	if m.LocalPath != "" {
		if !filepath.IsAbs(m.LocalPath) {
			return "", errors.New("relative audio path")
		}
		return m.LocalPath, nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	path := "/" + rand.Text()
	addr := ln.Addr().String()
	w := &Web{outs: map[int]*webOut{1: {file: true, sources: []string{m.File}, headers: m.Headers}}}
	srv := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if r.Host != addr || r.URL.Path != path || (r.Method != "GET" && r.Method != "HEAD") {
				http.NotFound(rw, r)
				return
			}
			w.serveMedia(rw, r, "1/0")
		}),
	}
	context.AfterFunc(ctx, func() { srv.Close() })
	go srv.Serve(ln)
	return "http://" + addr + path, nil
}

func openWindowsAudio(ctx context.Context, m *spotify.Media) Output {
	ctx, cancel := context.WithCancel(ctx)
	src, err := nativeURL(ctx, m)
	if err != nil {
		cancel()
		return nil
	}
	d := &mfDecoder{requests: make(chan mfRequest), reply: make(chan mfResult)}
	ready := make(chan bool)
	go d.run(ctx, src, ready)
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case ok := <-ready:
		if ok {
			return &windowsOutput{audioOut{audio.NewPlayer(d)}, d, cancel}
		}
	case <-ctx.Done():
	case <-timer.C:
	}
	cancel()
	return nil
}

var (
	mfplat         = windows.NewLazySystemDLL("mfplat.dll")
	mfStartup      = mfplat.NewProc("MFStartup")
	mfShutdown     = mfplat.NewProc("MFShutdown")
	mfCreateType   = mfplat.NewProc("MFCreateMediaType")
	mfCreateReader = windows.NewLazySystemDLL("mfreadwrite.dll").NewProc("MFCreateSourceReaderFromURL")
)

type mfObject struct{ vt *[42]uintptr }

func (o *mfObject) release() { syscall.SyscallN(o.vt[2], uintptr(unsafe.Pointer(o))) }

// COM slots below follow mfobjects.h and mfreadwrite.h.
//
//go:uintptrescapes
func (o *mfObject) call(slot int, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(o.vt[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(hr) < 0 {
		return syscall.Errno(hr)
	}
	return nil
}

func mfGUID(s string) *windows.GUID {
	g, err := windows.GUIDFromString("{" + s + "}")
	if err != nil {
		panic(err)
	}
	return &g
}

const firstAudio = 0xfffffffd

// PROPVARIANT for VT_I8 seek times and VT_UI8 durations in 100 ns units.
type mfPosition struct {
	kind  uint16
	pad   [6]byte
	ticks int64
	extra uint64
}

// Keep the MTA and Media Foundation alive between tracks. Tearing down
// the last apartment while the next HTTP reader starts can crash Windows
// networking in a background thread. Readers still own their own threads.
var (
	mfOnce    sync.Once
	mfAcquire = make(chan chan bool)
	mfRelease = make(chan struct{})
)

func acquireMF() bool {
	mfOnce.Do(func() {
		go func() {
			for first := range mfAcquire {
				serveMF(first)
			}
		}()
	})
	ok := make(chan bool)
	mfAcquire <- ok
	return <-ok
}

// Serialize startup and shutdown on one thread. No apartment or worker
// pool stays alive indefinitely after playback returns to the web view.
func serveMF(first chan bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(first)
	if mfStartup.Find() != nil || mfShutdown.Find() != nil || mfCreateReader.Find() != nil || mfCreateType.Find() != nil {
		return
	}
	if windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED) != nil {
		return
	}
	defer windows.CoUninitialize()
	if hr, _, _ := mfStartup.Call(0x20070, 0); int32(hr) < 0 {
		return
	}
	defer mfShutdown.Call()
	first <- true
	idle := time.NewTimer(30 * time.Second)
	idle.Stop()
	defer idle.Stop()
	for users := 1; ; {
		select {
		case req := <-mfAcquire:
			idle.Stop()
			users++
			req <- true
		case <-mfRelease:
			users--
			if users == 0 {
				idle.Reset(30 * time.Second)
			}
		case <-idle.C:
			return
		}
	}
}

func (d *mfDecoder) run(ctx context.Context, src string, ready chan bool) {
	defer close(ready)
	if !acquireMF() {
		return
	}
	defer func() { mfRelease <- struct{}{} }()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ctx.Err() != nil || windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED) != nil {
		return
	}
	defer windows.CoUninitialize()
	name, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return
	}
	var reader *mfObject
	if hr, _, _ := mfCreateReader.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&reader))); int32(hr) < 0 {
		return
	}
	defer reader.release()
	if ctx.Err() != nil || !d.configure(reader) {
		return
	}
	var buf, scratch []float32
	var skip int64 = -1
	// Probe the first sample before committing to this backend.
	buf, err = d.sample(reader, buf, &skip)
	if err != nil || len(buf) == 0 {
		return
	}
	scratch = buf[:0]
	select {
	case ready <- true:
	case <-ctx.Done():
		return
	}
	for req := range d.requests {
		var result mfResult
		if req.dst == nil {
			buf = buf[:0]
			skip = req.frame
			pos := mfPosition{kind: 20, ticks: req.frame * 10000000 / int64(d.rate)}
			result.err = reader.call(8, uintptr(unsafe.Pointer(&windows.GUID{})), uintptr(unsafe.Pointer(&pos)))
		} else {
			for len(buf) == 0 && result.err == nil {
				buf, result.err = d.sample(reader, scratch, &skip)
				scratch = buf[:0]
			}
			result.n = copy(req.dst, buf)
			buf = buf[result.n:]
		}
		d.reply <- result
	}
}

func (d *mfDecoder) configure(r *mfObject) bool {
	var typ, actual *mfObject
	if hr, _, _ := mfCreateType.Call(uintptr(unsafe.Pointer(&typ))); int32(hr) < 0 {
		return false
	}
	defer typ.release()
	set := func(k, v string) bool {
		return typ.call(24, uintptr(unsafe.Pointer(mfGUID(k))), uintptr(unsafe.Pointer(mfGUID(v)))) == nil
	}
	// MFMediaType_Audio, MFAudioFormat_Float.
	if !set("48eba18e-f8c9-4687-bf11-0a74c9f96a8f", "73647561-0000-0010-8000-00aa00389b71") ||
		!set("f7e34c9a-42e8-4714-b74b-cb29d72c35e5", "00000003-0000-0010-8000-00aa00389b71") ||
		r.call(4, 0xfffffffe, 0) != nil || r.call(4, firstAudio, 1) != nil ||
		r.call(7, firstAudio, 0, uintptr(unsafe.Pointer(typ))) != nil ||
		r.call(6, firstAudio, uintptr(unsafe.Pointer(&actual))) != nil {
		return false
	}
	defer actual.release()
	get := func(k string) int {
		var v uint32
		actual.call(7, uintptr(unsafe.Pointer(mfGUID(k))), uintptr(unsafe.Pointer(&v)))
		return int(v)
	}
	d.rate = get("5faeeae7-0290-4c31-9e8a-c534f68d9dba")
	d.channels = get("37e48bf5-645e-4c5b-89de-ada9e29b696a")
	if d.rate < 8000 || d.rate > 192000 || d.channels < 1 || d.channels > 2 {
		return false
	}
	var duration mfPosition
	key := mfGUID("6c990d33-bb8e-477a-8598-0d5d96fcd88a") // MF_PD_DURATION
	if r.call(12, 0xffffffff, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&duration))) != nil ||
		duration.kind != 21 || duration.ticks <= 0 || duration.ticks > 86400*10000000 {
		return false
	}
	d.frames = duration.ticks * int64(d.rate) / 10000000
	return true
}

func (d *mfDecoder) sample(r *mfObject, buf []float32, skip *int64) ([]float32, error) {
	var flags uint32
	var stamp int64
	var s *mfObject
	if err := r.call(9, firstAudio, 0, 0, uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&stamp)), uintptr(unsafe.Pointer(&s))); err != nil {
		return nil, err
	}
	if s != nil {
		defer s.release()
	}
	if flags&0x21 != 0 {
		return nil, fmt.Errorf("audio format changed: %x", flags)
	}
	if s == nil {
		if flags&2 != 0 {
			return nil, io.EOF
		}
		return nil, io.ErrNoProgress
	}
	var b *mfObject
	if err := s.call(41, uintptr(unsafe.Pointer(&b))); err != nil {
		return nil, err
	}
	defer b.release()
	var data *float32
	var size uint32
	if err := b.call(3, uintptr(unsafe.Pointer(&data)), 0, uintptr(unsafe.Pointer(&size))); err != nil {
		return nil, err
	}
	defer b.call(4)
	if size == 0 || size > 4<<20 || int(size)%(4*d.channels) != 0 {
		return nil, io.ErrUnexpectedEOF
	}
	samples := unsafe.Slice(data, int(size)/4)
	if *skip >= 0 {
		n := (*skip - stamp*int64(d.rate)/10000000) * int64(d.channels)
		if n >= int64(len(samples)) {
			return buf, nil
		}
		samples = samples[max(0, n):]
		*skip = -1
	}
	return append(buf[:0], samples...), nil
}
