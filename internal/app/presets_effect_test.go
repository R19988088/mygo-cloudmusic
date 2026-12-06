package app

import (
	"math"
	"testing"
)

// Every preset the popover lists has an effect; the ones the client ships as
// a convolution alone carry its impulse at the length it shipped.
func TestEveryPresetHasEffect(t *testing.T) {
	for _, name := range audioEffects {
		if e := effectPreset(name); e == nil {
			t.Errorf("%s has no effect", name)
		}
	}
}

// No preset may be a name that changes nothing: it has to have at least one
// unit the player can run, or picking it would sound exactly like turning the
// effects off.
func TestEveryPresetDoesSomething(t *testing.T) {
	for name, e := range effectPresets {
		active := e.FIR != nil || e.Rotate != nil || e.Reverb != nil ||
			e.Width > 1 || e.Presence != 0 || e.Bass != 0 || e.Treble != 0
		for _, db := range e.Bands {
			if db != 0 {
				active = true
			}
		}
		if !active {
			t.Errorf("%s has no active unit", name)
		}
	}
}

func TestConvolutionPresetsCarryImpulse(t *testing.T) {
	want := map[string]int{
		"超重低音":    356,
		"复古收音机":   2048,
		"高解析人声":   512,
		"怀旧卡带机":   1835,
		"录音棚立体声":  1810,
		"震撼全景":    933,
		"HiFi电子管": 1093,
		"HiFi现场":  4096,
	}
	for name, frames := range want {
		e := effectPresets[name]
		if e == nil || e.FIR == nil {
			t.Errorf("%s has no impulse", name)
			continue
		}
		if len(e.FIR.L) != frames || len(e.FIR.R) != frames {
			t.Errorf("%s has %d/%d frames, want %d", name, len(e.FIR.L), len(e.FIR.R), frames)
		}
		if e.FIR.Rate != 44100 {
			t.Errorf("%s impulse at %d Hz, want 44100", name, e.FIR.Rate)
		}
		var energy float64
		for i := 0; i < frames; i++ {
			l, r := float64(e.FIR.L[i]), float64(e.FIR.R[i])
			if math.IsNaN(l) || math.IsNaN(r) || math.IsInf(l, 0) || math.IsInf(r, 0) {
				t.Fatalf("%s impulse has a non-finite sample at %d", name, i)
			}
			energy += l*l + r*r
		}
		if energy == 0 {
			t.Errorf("%s impulse is silent", name)
		}
	}
}

// The one preset that carries the client's v2 chain keeps both its ten bands
// and the five parametric bands that are on in its JSON.
func TestClearVocalCarriesV2Chain(t *testing.T) {
	e := effectPresets["清澈人声"]
	if e == nil {
		t.Fatal("清澈人声 has no effect")
	}
	if len(e.PEQ) != 5 {
		t.Fatalf("清澈人声 has %d parametric bands, want 5", len(e.PEQ))
	}
	freqs := []float64{800, 12000, 10000, 6000, 700}
	for i, want := range freqs {
		if e.PEQ[i].Freq != want {
			t.Errorf("band %d at %.0f Hz, want %.0f", i, e.PEQ[i].Freq, want)
		}
	}
	wantBands := [10]float64{-1, -0.6, -0.4, -0.6, -0.8, -0.2, 1.4, 1.2, 0.2, 0}
	if e.Bands != wantBands {
		t.Errorf("bands %v, want %v", e.Bands, wantBands)
	}
}
