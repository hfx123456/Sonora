package player

import (
	"time"
	"vinyl/internal/spotify"
)

type QueueRequest struct {
	Tracks     []spotify.Track
	Start      int
	ContextURI string
}

func (p *Player) ConnectQueue(tracks []spotify.Track) {
	if len(tracks) == 0 || p.track == nil || p.track.URI() != tracks[0].URI() {
		return
	}
	prevDur := p.track.Duration
	renamed := p.track.ArtistNames() != tracks[0].ArtistNames()
	p.queue = append([]spotify.Track(nil), tracks...)
	if p.queue[0].Duration == 0 && prevDur > 0 {
		p.queue[0].Duration = prevDur
	}
	durChanged := prevDur == 0 && p.queue[0].Duration > 0
	p.order = make([]int, len(tracks))
	for index := range p.order {
		p.order[index] = index
	}
	p.at = 0
	p.track = &p.queue[0]
	if out, ok := p.out.(*remoteOutput); ok && p.track.Length() > 0 {
		out.duration = p.track.Length()
	}
	if renamed || durChanged {
		// Its artist or duration known only now: the system, and what was played, hear.
		p.announce(p.track, p.cover)
		p.sync()
	}
	// What comes next may be known only now.
	p.lyricsAhead()
}

func (p *Player) ConnectOptions(options spotify.ConnectOptions) {
	if options.Shuffle != nil {
		wasShuffled := p.shuffle
		p.shuffle = *options.Shuffle
		if !p.shuffle {
			p.smartShuffle = false
			p.removeUnplayedSmartTracks()
		}
		if !p.IsRemote() && len(p.order) > 0 && p.shuffle != wasShuffled {
			cur := p.order[min(max(p.at, 0), len(p.order)-1)]
			if p.shuffle {
				p.shuffleOrder(cur)
				p.at = 0
			} else {
				p.order = make([]int, len(p.queue))
				for i := range p.order {
					p.order[i] = i
				}
				p.at = cur
			}
		}
	}
	if mode, ok := RepeatOf(options); ok {
		p.repeat = mode
	}
}

// RepeatOf is the repeat options say, if they say.
func RepeatOf(options spotify.ConnectOptions) (RepeatMode, bool) {
	switch {
	case options.RepeatContext == nil || options.RepeatTrack == nil:
		return RepeatOff, false
	case *options.RepeatTrack:
		return RepeatOne, true
	case *options.RepeatContext:
		return RepeatAll, true
	}
	return RepeatOff, true
}

func (p *Player) control(action string, value any) bool {
	return p.Control != nil && p.Control(action, value)
}

func (p *Player) ApplyConnect(track spotify.Track, position time.Duration, paused bool) {
	control := p.Control
	p.Control = nil
	defer func() { p.Control = control }()
	_, remote := p.out.(*remoteOutput)
	if position < 0 && !remote && p.out == nil && !p.loading && p.track != nil && p.track.URI() == track.URI() {
		position = p.Position()
	}
	if p.track != nil && p.track.URI() == track.URI() && !remote && (p.out != nil || p.loading || p.waiting) {
		if position >= 0 {
			p.Seek(position)
		}
		if p.playing == paused {
			p.TogglePlay()
		}
		return
	}
	p.endRadio()
	p.smartGen++
	p.smartFeeding = false
	p.smartAdded = nil
	p.queue = []spotify.Track{track}
	p.order = []int{0}
	p.loadSkipping(0, 0, !paused, max(0, position))
}

func (p *Player) MirrorConnect(track spotify.Track, position time.Duration, playing bool) {
	output, remote := p.out.(*remoteOutput)
	if !remote || p.track == nil || p.track.URI() != track.URI() {
		p.endRadio()
		p.smartGen++
		p.smartFeeding = false
		p.smartAdded = nil
		p.queue = []spotify.Track{track}
		p.order = []int{0}
		// Prevent cue() -> refillSmart() from injecting local recommendations into a mirrored remote queue.
		smart := p.smartShuffle
		p.smartShuffle = false
		p.cue(0, false, 0)
		p.smartShuffle = smart
		// A playing remote output cancels the local idle timeout. Release
		// the old pages now so they cannot stay alive for the whole session.
		p.closePages()
		p.prefetched = nil
		output = &remoteOutput{duration: track.Length()}
		p.out = output
	} else if track.Length() > 0 {
		prevDur := p.track.Duration
		output.duration = track.Length()
		p.track.Duration = track.Duration
		if len(p.queue) > 0 && p.queue[0].URI() == track.URI() {
			p.queue[0].Duration = track.Duration
		}
		if prevDur == 0 {
			p.announce(p.track, p.cover)
		}
	}
	output.position, output.at, output.playing = position, time.Now(), playing
	p.playing, p.loading = playing, false
	p.sync()
}

func (p *Player) StopConnect() { p.playing = false; p.stop(); p.sync() }

func (p *Player) IsRemote() bool { _, ok := p.out.(*remoteOutput); return ok }

type remoteOutput struct {
	position, duration time.Duration
	at                 time.Time
	playing            bool
}

func (o *remoteOutput) Play()                   {}
func (o *remoteOutput) Pause()                  {}
func (o *remoteOutput) Seek(time.Duration)      {}
func (o *remoteOutput) SetVolume(float64)       {}
func (o *remoteOutput) Close()                  {}
func (o *remoteOutput) Playing() bool           { return o.playing }
func (o *remoteOutput) Duration() time.Duration { return o.duration }
func (o *remoteOutput) OnEnd(func()) func()     { return func() {} }
func (o *remoteOutput) Position() time.Duration {
	position := o.position
	if o.playing {
		position += time.Since(o.at)
	}
	if o.duration > 0 {
		return min(max(0, position), o.duration)
	}
	return max(0, position)
}
