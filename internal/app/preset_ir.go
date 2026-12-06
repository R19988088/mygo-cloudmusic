package app

import (
	"embed"
	"encoding/binary"
	"fmt"
	"math"
	"sync"

	"netease-music-mygo/internal/player"
)

// presetIRFS are the impulses the desktop client ships as a convolution and
// nothing else, decrypted from its .ncae presets: the coefficients the presets
// with a dot in this app's list were missing.
//
//go:embed preset_ir/*.wav
var presetIRFS embed.FS

var (
	presetIRMu    sync.Mutex
	presetIRCache = map[string]*player.FIR{}
)

// loadPresetIR reads one impulse out of the bundle, once.
func loadPresetIR(name string) *player.FIR {
	presetIRMu.Lock()
	defer presetIRMu.Unlock()
	if f, ok := presetIRCache[name]; ok {
		return f
	}
	data, err := presetIRFS.ReadFile("preset_ir/" + name)
	if err != nil {
		return nil
	}
	f, err := parseFIRWAV(data)
	if err != nil {
		return nil
	}
	presetIRCache[name] = f
	return f
}

// parseFIRWAV reads the 16-bit or float32 WAV the client stores its impulses
// in, both channels deinterleaved so the convolution can keep each side's
// past apart.
func parseFIRWAV(data []byte) (*player.FIR, error) {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, fmt.Errorf("not a WAV")
	}
	var fmtChunk []byte
	var dataAt, dataLen int
	for at := 12; at+8 <= len(data); {
		id := string(data[at : at+4])
		size := int(binary.LittleEndian.Uint32(data[at+4 : at+8]))
		body := at + 8
		if body+size > len(data) {
			break
		}
		switch id {
		case "fmt ":
			fmtChunk = data[body : body+size]
		case "data":
			dataAt, dataLen = body, size
		}
		at = body + size
		if size%2 == 1 {
			at++
		}
	}
	if len(fmtChunk) < 16 || dataAt == 0 {
		return nil, fmt.Errorf("WAV has no format or data")
	}
	tag := binary.LittleEndian.Uint16(fmtChunk[0:2])
	ch := int(binary.LittleEndian.Uint16(fmtChunk[2:4]))
	rate := int(binary.LittleEndian.Uint32(fmtChunk[4:8]))
	bits := int(binary.LittleEndian.Uint16(fmtChunk[14:16]))
	// WAVE_FORMAT_EXTENSIBLE hides the real format tag in its SubFormat GUID,
	// whose first two bytes are the tag it stands for.
	if tag == 0xfffe && len(fmtChunk) >= 26 {
		tag = binary.LittleEndian.Uint16(fmtChunk[24:26])
	}
	if ch < 1 || rate <= 0 || (bits != 16 && bits != 32) {
		return nil, fmt.Errorf("WAV %d ch, %d bit, %d Hz", ch, bits, rate)
	}
	if ch > 2 {
		return nil, fmt.Errorf("WAV %d channels, want mono or stereo", ch)
	}
	width := bits / 8
	frames := dataLen / (width * ch)
	if frames == 0 {
		return nil, fmt.Errorf("WAV has no frames")
	}
	l := make([]float32, frames)
	r := make([]float32, frames)
	for i := 0; i < frames; i++ {
		for c := 0; c < ch; c++ {
			at := dataAt + (i*ch+c)*width
			var v float32
			if tag == 3 && bits == 32 {
				v = math.Float32frombits(binary.LittleEndian.Uint32(data[at : at+4]))
			} else if tag == 1 && bits == 16 {
				v = float32(int16(binary.LittleEndian.Uint16(data[at:at+2]))) / 32768
			} else {
				return nil, fmt.Errorf("WAV tag %d, %d bit", tag, bits)
			}
			if c == 0 {
				l[i] = v
			} else {
				r[i] = v
			}
		}
	}
	if ch == 1 {
		r = l
	}
	return &player.FIR{L: l, R: r, Rate: rate}, nil
}
