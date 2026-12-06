package player

import (
	"io"
	"math"
	"testing"
	"time"
)

// tone feeds a sine of hz at the gain given for frames frames, then silence,
// then nothing: a decoder with no download behind it.
type tone struct {
	hz      float64
	rate    int
	frames  int // the frames of the tone
	silence int // the frames of silence after them
	at      int
	gain    float64
}

func (t *tone) SampleRate() int           { return t.rate }
func (t *tone) Channels() int             { return 2 }
func (t *tone) Len() int64                { return int64(t.frames + t.silence) }
func (t *tone) SetPosition(f int64) error { t.at = int(f); return nil }

func (t *tone) Read(buf []float32) (int, error) {
	n := 0
	for ; n+2 <= len(buf); n += 2 {
		if t.at >= t.frames+t.silence {
			return n, io.EOF
		}
		v := 0.0
		if t.at < t.frames {
			v = t.gain * math.Sin(2*math.Pi*t.hz*float64(t.at)/float64(t.rate))
		}
		buf[n], buf[n+1] = float32(v), float32(v)
		t.at++
	}
	return n, nil
}

// rms is the level the chain settles at over the tone's first d, after a
// quarter of it.
func rms(t *testing.T, c *effectChain, d time.Duration) float64 {
	t.Helper()
	const rate = 44100
	buf := make([]float32, 1024)
	settled := int(0.25 * rate * d.Seconds())
	total := int(rate * d.Seconds())
	var sum float64
	var count, elapsed int
	for elapsed < total {
		n, _ := c.Read(buf)
		if n == 0 {
			break
		}
		for i := 0; i+1 < n; i += 2 {
			if elapsed+i/2 >= settled {
				sum += float64(buf[i]) * float64(buf[i])
				count++
			}
		}
		elapsed += n / 2
	}
	if count == 0 {
		return 0
	}
	return math.Sqrt(sum / float64(count))
}

// The lift a preset puts on its bands is heard: 40 Hz comes out louder than it
// went in, while 10 kHz, which the preset leaves alone, comes out as loud.
func TestGraphLift(t *testing.T) {
	const rate, frames = 44100, 44100
	effect := &Effect{Bands: [10]float64{6, 4.5, 3.2, 2.1}}
	level := func(hz float64, e *Effect) float64 {
		c := newEffectChain(&tone{hz: hz, rate: rate, frames: frames * 2, gain: 0.2}, e)
		return rms(t, c, time.Second)
	}
	low, lowPlain := level(40, effect), level(40, nil)
	high, highPlain := level(10000, effect), level(10000, nil)
	if low < lowPlain*1.5 {
		t.Fatalf("40 Hz at %.4f, %.4f without the effect", low, lowPlain)
	}
	if math.Abs(high-highPlain) > highPlain*0.1 {
		t.Fatalf("10 kHz at %.4f, %.4f without the effect", high, highPlain)
	}
}

// A preset that only fills a room with reverb still changes what plays: the
// sound rings on after the song stops.
func TestReverbRings(t *testing.T) {
	const rate = 44100
	e := &Effect{Reverb: &Reverb{Decay: 2.4, Damping: 0.02, Density: 60, Diffusion: 0.8, Wet: -20, Early: -15}}
	src := &tone{hz: 500, rate: rate, frames: rate / 4, silence: rate / 2, gain: 0.3}
	c := newEffectChain(src, e)
	buf := make([]float32, 1024)
	var rang bool
	for {
		n, _ := c.Read(buf)
		if n == 0 {
			break
		}
		if src.at > src.frames {
			for i := 0; i < n; i++ {
				if math.Abs(float64(buf[i])) > 1e-3 {
					rang = true
				}
			}
		}
	}
	if !rang {
		t.Fatal("nothing rang on after the song")
	}
}

// A preset whose whole voice is an impulse still plays the song, and a one
// tap impulse at unity leaves it exactly as loud as it went in.
func TestFIRDeltaKeepsLevel(t *testing.T) {
	const rate = 44100
	src := func() *tone {
		return &tone{hz: 500, rate: rate, frames: rate * 2, gain: 0.2}
	}
	plain := newEffectChain(src(), nil)
	delta := newEffectChain(src(), &Effect{FIR: &FIR{
		L: []float32{1}, R: []float32{1}, Rate: rate,
	}})
	got, want := rms(t, delta, time.Second), rms(t, plain, time.Second)
	if math.Abs(got-want) > want*0.02 {
		t.Fatalf("delta FIR at %.4f, %.4f without it", got, want)
	}
}

// The convolution is a wet layer over the dry voice, not a replacement: a
// unity-gain impulse leaves the level alone, and a 2x impulse only lifts it
// by the wet share.
func TestFIRDefaultMixLeavesTheDryVoice(t *testing.T) {
	const rate = 44100
	src := func() *tone {
		return &tone{hz: 500, rate: rate, frames: rate * 2, gain: 0.2}
	}
	plain := newEffectChain(src(), nil)
	lifted := newEffectChain(src(), &Effect{FIR: &FIR{
		L: []float32{2}, R: []float32{2}, Rate: rate,
	}})
	got, want := rms(t, lifted, time.Second), rms(t, plain, time.Second)
	if math.Abs(got-want*1.2) > want*0.02 {
		t.Fatalf("2x FIR at %.4f, %.4f without it, want 1.2x", got, want)
	}
}

// A two tap average is a low pass: it takes the top off a high tone.
func TestFIRTakesTheTopOff(t *testing.T) {
	const rate = 44100
	ir := &FIR{L: []float32{0.5, 0.5}, R: []float32{0.5, 0.5}, Rate: rate, Mix: 1}
	high := newEffectChain(&tone{hz: 10000, rate: rate, frames: rate * 2, gain: 0.2}, &Effect{FIR: ir})
	plain := newEffectChain(&tone{hz: 10000, rate: rate, frames: rate * 2, gain: 0.2}, nil)
	got, want := rms(t, high, time.Second), rms(t, plain, time.Second)
	if got >= want*0.9 {
		t.Fatalf("10 kHz at %.4f, %.4f without the impulse", got, want)
	}
}

// The longest impulse the client ships is 4096 taps; this says how much of a
// second's song the convolution spends to play it.
func BenchmarkFIR4096(b *testing.B) {
	const rate = 44100
	ir := make([]float32, 4096)
	for i := range ir {
		ir[i] = float32(math.Sin(float64(i)*0.01) * 0.01)
	}
	e := &Effect{FIR: &FIR{L: ir, R: ir, Rate: rate}}
	for i := 0; i < b.N; i++ {
		c := newEffectChain(&tone{hz: 500, rate: rate, frames: rate * 2, gain: 0.2}, e)
		buf := make([]float32, 1024)
		for {
			n, err := c.Read(buf)
			if n == 0 || err != nil {
				break
			}
		}
	}
}

// A parametric band lifts the tone at its centre, as the v2 chain of the
// clear-vocal preset does.
func TestParametricEQLiftsItsBand(t *testing.T) {
	const rate, frames = 44100, 44100
	e := &Effect{PEQ: []PEQBand{{Type: 8, Freq: 1000, Gain: 6, Q: 1}}}
	lifted := newEffectChain(&tone{hz: 1000, rate: rate, frames: frames * 2, gain: 0.2}, e)
	plain := newEffectChain(&tone{hz: 1000, rate: rate, frames: frames * 2, gain: 0.2}, nil)
	got, want := rms(t, lifted, time.Second), rms(t, plain, time.Second)
	if got < want*1.5 {
		t.Fatalf("1 kHz at %.4f, %.4f without the parametric band", got, want)
	}
}

// The limiter pulls a loud tone under its threshold instead of letting the
// last soft clip do all the work.
func TestLimiterPullsPeaksDown(t *testing.T) {
	const rate, frames = 44100, 44100
	e := &Effect{Limiter: &Limiter{Threshold: -0.8, Ratio: 4, Attack: 0.005, Release: 0.12}}
	limited := newEffectChain(&tone{hz: 500, rate: rate, frames: frames * 2, gain: 1}, e)
	plain := newEffectChain(&tone{hz: 500, rate: rate, frames: frames * 2, gain: 1}, nil)
	got, want := rms(t, limited, time.Second), rms(t, plain, time.Second)
	if got >= want*0.95 {
		t.Fatalf("limited tone at %.4f, %.4f without the limiter", got, want)
	}
}
