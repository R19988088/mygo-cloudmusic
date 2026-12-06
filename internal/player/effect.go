package player

import (
	"math"
	"sync/atomic"

	"github.com/egoist/mygo/audio"
)

// An Effect is a sound effect applied to what plays, as the presets of the
// client are: a ten-band graphic EQ, a bass and a treble shelf, a wider stereo
// image and a room. A preset is nothing but which of them it uses, and how
// much.
type Effect struct {
	// Bands are the graphic EQ's gains, in dB, on bandHz; zero leaves a band
	// out.
	Bands [10]float64
	// Bass and Treble are the shelves' gains, in dB, at their frequencies;
	// zero leaves a shelf out.
	Bass, Treble     float64
	BassHz, TrebleHz float64
	// Width widens the stereo image, as the client's stereoizer does: 1
	// leaves it as it is, 2 doubles the sides.
	Width float64
	// Presence lifts the middle of the image, in dB, as the client's
	// stereo enhancer does.
	Presence float64
	// PEQ are the parametric EQ's bands, applied after the graphic EQ and
	// the shelves, as the client's chain does.
	PEQ []PEQBand
	// Rotate turns the image around the listener, if the preset asks for it.
	Rotate *Rotate
	// FIR is the preset's convolution model, when it is one of the presets
	// whose sound is its impulse response alone.
	FIR *FIR
	// Limiter is the last stage a preset asks for, if it names one.
	Limiter *Limiter
	// Reverb adds the room a preset asks for, if any.
	Reverb *Reverb
}

// A Limiter keeps the peaks under threshold, in dB, at ratio, with attack and
// release in seconds: the last stage of the client's chain.
type Limiter struct {
	Threshold, Ratio, Attack, Release float64
}

// A Rotate is the turn a preset gives the image: velocity is degrees a second,
// a full turn in eighteen seconds at the client's usual 20.
type Rotate struct {
	Velocity float64
}

// A PEQBand is one parametric EQ band: Type is the client's FilterType, kept
// so a preset stays a copy of its JSON; the types this app knows are peaking
// and shelving filters.
type PEQBand struct {
	Type int
	Freq float64
	Gain float64
	Q    float64
}

// A FIR is an impulse response, a channel's coefficients at Rate: the whole
// voice of the presets the client ships as a convolution and nothing else.
// Mix is the wet share, 0.2 when unset: the client keeps most of the dry
// voice and lays the convolution over it, so a resonant impulse cannot run
// away with the level.
type FIR struct {
	L, R []float32
	Rate int
	Mix  float64
}

// defaultFIRMix is the dry/wet split measured against the client: the
// high-resolution vocal impulse measures about +6 dB on its own and +1.4 dB
// in the client, which is 0.8 dry + 0.2 wet.
const defaultFIRMix = 0.2

// A Reverb is the room a preset puts a song in, as far as this app can make
// one: the decay, how the highs die in it, and how loud its two parts play.
type Reverb struct {
	// Decay is the seconds it takes to fall 60 dB.
	Decay float64
	// Damping is how much the highs die first, from 0 to 1.
	Damping float64
	// Density is how many echoes of the room there are, from 0 to 100.
	Density float64
	// Diffusion is how smeared they are, from 0 to 1.
	Diffusion float64
	// Wet is the tail's level, and Early the reflections' before it, in dB:
	// 0 is as loud as the song.
	Wet, Early float64
}

// bandHz are the graphic EQ's bands, an octave apart, as the client's are.
var bandHz = [10]float64{31.5, 63, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}

// bandQ widens each band to about an octave, so neighbours overlap the way a
// graphic EQ's do.
const bandQ = 1.0

// biquad is a second-order section, its coefficients divided through by a0.
type biquad struct {
	b0, b1, b2, a1, a2 float64
}

// state is the two past samples a biquad keeps, of a channel.
type state struct {
	x1, x2, y1, y2 float64
}

func (q biquad) run(s *state, x float64) float64 {
	y := q.b0*x + q.b1*s.x1 + q.b2*s.x2 - q.a1*s.y1 - q.a2*s.y2
	s.x2, s.x1 = s.x1, x
	s.y2, s.y1 = s.y1, y
	return y
}

// peaking is a bell of gain db at hz, q samples wide.
func peaking(hz, db, q, rate float64) biquad {
	a := math.Pow(10, db/40)
	w := 2 * math.Pi * hz / rate
	alpha := math.Sin(w) / (2 * q)
	a0 := 1 + alpha/a
	return biquad{
		b0: (1 + alpha*a) / a0,
		b1: (-2 * math.Cos(w)) / a0,
		b2: (1 - alpha*a) / a0,
		a1: (-2 * math.Cos(w)) / a0,
		a2: (1 - alpha/a) / a0,
	}
}

// lowShelf lifts or cuts what is below hz by db, its slope a shelf's.
func lowShelf(hz, db, rate float64) biquad {
	a := math.Pow(10, db/40)
	w := 2 * math.Pi * hz / rate
	alpha := math.Sin(w) / 2 * math.Sqrt2
	c, s := math.Cos(w), 2*math.Sqrt(a)*alpha
	a0 := (a + 1) + (a-1)*c + s
	return biquad{
		b0: a * ((a + 1) - (a-1)*c + s) / a0,
		b1: 2 * a * ((a - 1) - (a+1)*c) / a0,
		b2: a * ((a + 1) - (a-1)*c - s) / a0,
		a1: -2 * ((a - 1) + (a+1)*c) / a0,
		a2: ((a + 1) + (a-1)*c - s) / a0,
	}
}

// highShelf lifts or cuts what is above hz by db.
func highShelf(hz, db, rate float64) biquad {
	a := math.Pow(10, db/40)
	w := 2 * math.Pi * hz / rate
	alpha := math.Sin(w) / 2 * math.Sqrt2
	c, s := math.Cos(w), 2*math.Sqrt(a)*alpha
	a0 := (a + 1) - (a-1)*c + s
	return biquad{
		b0: a * ((a + 1) + (a-1)*c + s) / a0,
		b1: -2 * a * ((a - 1) + (a+1)*c) / a0,
		b2: a * ((a + 1) + (a-1)*c - s) / a0,
		a1: 2 * ((a - 1) - (a+1)*c) / a0,
		a2: ((a + 1) - (a-1)*c - s) / a0,
	}
}

// peqFilter builds one parametric band. The client's FilterType numbers 6
// and 8 are the peaking bands its presets use; 4 and 9 are the shelves.
func peqFilter(b PEQBand, rate float64) biquad {
	switch b.Type {
	case 4:
		return lowShelf(b.Freq, b.Gain, rate)
	case 9:
		return highShelf(b.Freq, b.Gain, rate)
	default:
		return peaking(b.Freq, b.Gain, orDefault(b.Q, 1), rate)
	}
}

// chainPlan is what an effect does to the samples: built away from the audio
// thread, then swapped in whole, so picking a preset never waits on the buffer
// playing.
type chainPlan struct {
	sect     []biquad
	peq      []biquad
	width    float64
	presence float64
	rotate   *rotateUnit
	fir      *firUnit
	limiter  *limiterUnit
	rvb      *reverbUnit
}

// effectChain decodes the song and puts the effect over its samples, as they
// play: it is the decoder package audio reads.
type effectChain struct {
	dec  audio.Decoder
	ch   int
	rate float64

	cur atomic.Pointer[chainPlan]
	// eff is the effect the plan was built from: picking the same preset
	// again builds nothing.
	eff *Effect
	// last is the plan the states belong to, and state the sections' memory
	// of the past frames, a channel's after another's. Only the audio thread
	// touches them.
	last  *chainPlan
	state []state
}

func newEffectChain(dec audio.Decoder, e *Effect) *effectChain {
	c := &effectChain{dec: dec, ch: max(dec.Channels(), 1), rate: float64(dec.SampleRate())}
	c.set(e)
	return c
}

// set puts the effect e over what plays from the next buffer on, and reports
// whether it changed: it builds the plan off the audio thread and swaps it in
// at once. The sections keep nothing of what played before them.
func (c *effectChain) set(e *Effect) bool {
	if e == c.eff {
		return false
	}
	c.eff = e
	c.cur.Store(c.plan(e))
	return true
}

func (c *effectChain) plan(e *Effect) *chainPlan {
	p := &chainPlan{}
	if e == nil {
		return p
	}
	for i, db := range e.Bands {
		if db != 0 {
			p.sect = append(p.sect, peaking(bandHz[i], db, bandQ, c.rate))
		}
	}
	if e.Bass != 0 {
		p.sect = append(p.sect, lowShelf(orDefault(e.BassHz, 120), e.Bass, c.rate))
	}
	if e.Treble != 0 {
		p.sect = append(p.sect, highShelf(orDefault(e.TrebleHz, 6000), e.Treble, c.rate))
	}
	for _, b := range e.PEQ {
		if b.Gain != 0 && b.Freq > 0 {
			p.peq = append(p.peq, peqFilter(b, c.rate))
		}
	}
	if e.Width > 1 {
		p.width = e.Width
	}
	if e.Presence != 0 {
		p.presence = math.Pow(10, e.Presence/20)
	}
	if e.Rotate != nil && e.Rotate.Velocity != 0 {
		p.rotate = newRotate(e.Rotate, c.rate)
	}
	if e.FIR != nil {
		p.fir = newFIR(e.FIR, c.rate)
	}
	if e.Limiter != nil {
		p.limiter = newLimiter(e.Limiter, c.rate)
	}
	if e.Reverb != nil && e.Reverb.Decay > 0 {
		p.rvb = newReverb(e.Reverb, c.rate, min(c.ch, 2))
	}
	return p
}

func orDefault(v, d float64) float64 {
	if v <= 0 {
		return d
	}
	return v
}

func (c *effectChain) SampleRate() int { return c.dec.SampleRate() }
func (c *effectChain) Channels() int   { return c.dec.Channels() }
func (c *effectChain) Len() int64      { return c.dec.Len() }

func (c *effectChain) SetPosition(frame int64) error {
	c.last = nil // the sections start again from silence
	return c.dec.SetPosition(frame)
}

func (c *effectChain) Read(dst []float32) (int, error) {
	n, err := c.dec.Read(dst)
	if n > 0 {
		c.process(dst[:n])
	}
	return n, err
}

// process runs every frame through the sections, widens it, puts the room
// around it, and keeps it under the rails.
func (c *effectChain) process(buf []float32) {
	p := c.cur.Load()
	if p == nil || (len(p.sect) == 0 && len(p.peq) == 0 && p.width == 0 && p.presence == 0 && p.rotate == nil && p.fir == nil && p.limiter == nil && p.rvb == nil) {
		return
	}
	ch := c.ch
	if need := (len(p.sect) + len(p.peq)) * ch; len(c.state) < need {
		c.state = make([]state, need)
	} else if p != c.last {
		clear(c.state)
	}
	c.last = p

	width, presence, rotate, fir, limiter, rvb := p.width, p.presence, p.rotate, p.fir, p.limiter, p.rvb
	sectN := len(p.sect)
	for i := 0; i+ch <= len(buf); i += ch {
		if ch >= 2 {
			l, r := float64(buf[i]), float64(buf[i+1])
			// The client's order is room, stereo, turn, then the tone
			// controls, convolution and limit: the room is part of what
			// the EQ later shapes, not a tail laid over the result.
			if rvb != nil {
				l += rvb.run(0, l)
				r += rvb.run(1, r)
			}
			if presence != 0 {
				mid, side := (l+r)/2*presence, (l-r)/2
				l, r = mid+side, mid-side
			}
			if width != 0 {
				mid, side := (l+r)/2, (l-r)/2*width
				l, r = mid+side, mid-side
			}
			if rotate != nil {
				l, r = rotate.run(l, r)
			}
			for j := range p.sect {
				l = p.sect[j].run(&c.state[j*ch], l)
				r = p.sect[j].run(&c.state[j*ch+1], r)
			}
			for j := range p.peq {
				l = p.peq[j].run(&c.state[(sectN+j)*ch], l)
				r = p.peq[j].run(&c.state[(sectN+j)*ch+1], r)
			}
			if fir != nil {
				dl, dr := l, r
				l, r = fir.run(l, r)
				l, r = dl*(1-fir.mix)+l*fir.mix, dr*(1-fir.mix)+r*fir.mix
			}
			if limiter != nil {
				l, r = limiter.run(0, l), limiter.run(1, r)
			}
			buf[i], buf[i+1] = float32(softClip(l)), float32(softClip(r))
			continue
		}
		x := float64(buf[i])
		if rvb != nil {
			x += rvb.run(0, x)
		}
		for j := range p.sect {
			x = p.sect[j].run(&c.state[j*ch], x)
		}
		for j := range p.peq {
			x = p.peq[j].run(&c.state[(sectN+j)*ch], x)
		}
		if fir != nil {
			dry := x
			x, _ = fir.run(x, x)
			x = dry*(1-fir.mix) + x*fir.mix
		}
		if limiter != nil {
			x = limiter.run(0, x)
		}
		buf[i] = float32(softClip(x))
	}
}

// A combLine is one echo of a room: a delay it feeds back into itself, the
// highs gone a little more each pass.
type combLine struct {
	buf  []float64
	at   int
	fb   float64
	damp float64
	low  float64
}

func (c *combLine) run(x float64) float64 {
	y := c.buf[c.at]
	c.low = y*(1-c.damp) + c.low*c.damp
	c.buf[c.at] = x + c.low*c.fb
	if c.at++; c.at == len(c.buf) {
		c.at = 0
	}
	return y
}

// allpassLine smears an echo of a room, as a Schroeder allpass does.
type allpassLine struct {
	buf []float64
	at  int
	g   float64
}

func (a *allpassLine) run(x float64) float64 {
	buf := a.buf[a.at]
	y := buf - a.g*x
	a.buf[a.at] = x + a.g*y
	if a.at++; a.at == len(a.buf) {
		a.at = 0
	}
	return y
}

// roomChannel is one side of a room: its own echoes, allpasses and walls.
type roomChannel struct {
	combs []combLine
	aps   []allpassLine
	line  []float64
	at    int
	taps  []int
}

// reverbUnit is a room, each side of it fed its own channel: the two sides
// share the decay but not the echoes, so the tail is around the song rather
// than summed down its middle.
type reverbUnit struct {
	chans      []roomChannel
	wet, early float64
}

// newReverb builds the room rv asks for, at rate hz, for ch channels.
func newReverb(rv *Reverb, rate float64, ch int) *reverbUnit {
	scale := rate / 44100
	u := &reverbUnit{wet: math.Pow(10, rv.Wet/20), early: math.Pow(10, rv.Early/20)}
	combs := []int{1116, 1188, 1277, 1356}
	if rv.Density < 50 {
		combs = combs[:3]
	}
	g := min(0.2+0.5*rv.Diffusion, 0.7)
	// The walls before the tail: 8 to 31 ms.
	wallMs := []float64{8, 11, 14, 19, 24, 31}
	for c := 0; c < max(ch, 1); c++ {
		// The right side's echoes come a little later, as a room's do.
		offset := 0
		if c == 1 {
			offset = 23
		}
		var room roomChannel
		for _, d := range combs {
			delay := max(int(float64(d+offset)*scale), 8)
			passes := rv.Decay / (float64(delay) / rate)
			fb := min(math.Pow(10, -3/max(passes, 1)), 0.97)
			room.combs = append(room.combs, combLine{buf: make([]float64, delay), fb: fb, damp: rv.Damping})
		}
		for i, d := range []int{556, 441} {
			delay := max(int(float64(d+offset*(i+1))*scale), 8)
			room.aps = append(room.aps, allpassLine{buf: make([]float64, delay), g: g})
		}
		longest := 0
		for i, ms := range wallMs {
			d := int(ms/1000*rate) + offset*(i%3)
			room.taps = append(room.taps, d)
			longest = max(longest, d)
		}
		room.line = make([]float64, longest+1)
		u.chans = append(u.chans, room)
	}
	return u
}

func (u *reverbUnit) run(side int, x float64) float64 {
	c := &u.chans[min(side, len(u.chans)-1)]
	var reflections float64
	for _, d := range c.taps {
		i := c.at - d
		if i < 0 {
			i += len(c.line)
		}
		reflections += c.line[i]
	}
	c.line[c.at] = x
	if c.at++; c.at == len(c.line) {
		c.at = 0
	}
	var tail float64
	for i := range c.combs {
		tail += c.combs[i].run(x)
	}
	tail /= float64(len(c.combs))
	for i := range c.aps {
		tail = c.aps[i].run(tail)
	}
	return u.early*reflections/float64(len(c.taps)) + u.wet*tail
}

// limiterUnit is a feed-forward peak limiter, one envelope per side: it
// follows the peaks and pulls the gain down by the ratio over the threshold,
// then lets go at the release time.
type limiterUnit struct {
	threshold, ratio float64
	release          float64
	env              [2]float64
}

func newLimiter(l *Limiter, rate float64) *limiterUnit {
	u := &limiterUnit{
		threshold: math.Pow(10, l.Threshold/20),
		ratio:     max(l.Ratio, 1),
		release:   1,
	}
	if l.Release > 0 {
		u.release = math.Exp(-1 / (rate * l.Release))
	}
	return u
}

func (l *limiterUnit) run(side int, x float64) float64 {
	side = min(side, 1)
	a := math.Abs(x)
	// Peak follower: the envelope takes the peak at once, then falls at
	// the release time. The attack is what the last soft clip covers.
	l.env[side] *= l.release
	if a > l.env[side] {
		l.env[side] = a
	}
	if l.env[side] <= l.threshold || l.env[side] == 0 {
		return x
	}
	target := l.threshold + (l.env[side]-l.threshold)/l.ratio
	return x * target / l.env[side]
}

// softClip is the last guard at 0 dB: what stays under the rails is untouched,
// and only what a lift pushed over them is bent back.
func softClip(x float64) float64 {
	const knee = 0.98
	if x > knee {
		return knee + (1-knee)*math.Tanh((x-knee)/(1-knee))
	}
	if x < -knee {
		return -knee - (1-knee)*math.Tanh((-x-knee)/(1-knee))
	}
	return x
}

// firUnit is a stereo impulse response run over the frames as they play: each
// channel keeps the last taps of its own past, and the coefficients are the
// impulse's samples, newest first.
type firUnit struct {
	l, r   []float32
	hl, hr []float32
	at     int
	mix    float64
}

// newFIR resamples the model to the rate the song plays at, if it differs.
func newFIR(f *FIR, rate float64) *firUnit {
	l, r := f.L, f.R
	if len(r) == 0 {
		r = l
	}
	if len(l) == 0 {
		return nil
	}
	if f.Rate > 0 && math.Abs(float64(f.Rate)-rate) > 1 {
		l = resampleFIR(l, f.Rate, rate)
		r = resampleFIR(r, f.Rate, rate)
	}
	if len(r) != len(l) {
		r = l
	}
	n := len(l)
	mix := f.Mix
	if mix <= 0 {
		mix = defaultFIRMix
	}
	mix = min(mix, 1)
	return &firUnit{l: l, r: r, hl: make([]float32, n), hr: make([]float32, n), mix: mix}
}

// resampleFIR stretches an impulse to another rate, its shape kept.
func resampleFIR(in []float32, from int, to float64) []float32 {
	if len(in) == 0 || from <= 0 {
		return nil
	}
	n := int(float64(len(in)) * to / float64(from))
	if n < 1 {
		n = 1
	}
	out := make([]float32, n)
	step := float64(len(in)-1) / float64(max(n-1, 1))
	for i := range out {
		x := float64(i) * step
		j := int(x)
		if j >= len(in)-1 {
			out[i] = in[len(in)-1]
			continue
		}
		t := x - float64(j)
		out[i] = float32(float64(in[j])*(1-t) + float64(in[j+1])*t)
	}
	return out
}

func (f *firUnit) run(l, r float64) (float64, float64) {
	n := len(f.l)
	if n == 0 {
		return l, r
	}
	f.hl[f.at], f.hr[f.at] = float32(l), float32(r)
	var yl, yr float64
	j := f.at
	for k := 0; k < n; k++ {
		yl += float64(f.l[k]) * float64(f.hl[j])
		yr += float64(f.r[k]) * float64(f.hr[j])
		if j--; j < 0 {
			j = n - 1
		}
	}
	if f.at++; f.at == n {
		f.at = 0
	}
	return yl, yr
}

// rotateUnit turns the image around the listener, a slow crossfade of the two
// sides: the client's turn is an HRTF, this is the part of it a player can
// make without one.
type rotateUnit struct {
	phase, step float64
}

func newRotate(r *Rotate, rate float64) *rotateUnit {
	return &rotateUnit{step: 2 * math.Pi * r.Velocity / 360 / rate}
}

func (r *rotateUnit) run(l, right float64) (float64, float64) {
	a := 0.5 + 0.5*math.Cos(r.phase)
	l, right = l*a+right*(1-a), right*a+l*(1-a)
	if r.phase += r.step; r.phase >= 2*math.Pi {
		r.phase -= 2 * math.Pi
	}
	return l, right
}
