package app

import "netease-music-mygo/internal/player"

// effectPresets are the effects the player puts over a song, from the bands,
// shelves, stereo width, presence, turn and room the client's own presets carry,
// and from the impulse where the preset is a convolution alone. Every preset the
// client lists has its parameters here, so none of them plays plain.

var effectPresets = map[string]*player.Effect{
	"360°环绕": &player.Effect{
		Rotate: &player.Rotate{Velocity: 20},
	},
	"超重低音": &player.Effect{},
	"纯净ACG": &player.Effect{
		Bands: [10]float64{4, 6.19, 1.5, -0.5, -0.8, 2, 5.19, 1, -1.5, 4},
		Bass:  2, BassHz: 120,
		Treble: 3, TrebleHz: 6000,
	},
	"动感电音": &player.Effect{
		Bands:  [10]float64{4, 4, 3, 1, -1, -2, -1, 2, 4, 4},
		Reverb: &player.Reverb{Decay: 2.5, Damping: 0.065, Density: 50, Diffusion: 0.85, Wet: -24, Early: -22},
	},
	"独享立体声": &player.Effect{
		Reverb: ambienceRoom(0),
	},
	"复古收音机": &player.Effect{},
	"高解析人声": &player.Effect{},
	"怀旧卡带机": &player.Effect{},
	"环绕立体声": &player.Effect{
		Reverb: ambienceRoom(1),
	},
	"极重低音": &player.Effect{
		Bands: [10]float64{6, 4.5, 3.2, 2.09, 0, 0, 0, 0, 0, 0},
		Bass:  3, BassHz: 120,
	},
	"教堂混响": &player.Effect{
		Reverb: &player.Reverb{Decay: 2.4, Damping: 0.02, Density: 60, Diffusion: 0.8, Wet: -20, Early: -15},
	},
	"狂嗨LIVE": &player.Effect{
		Bands: [10]float64{-6, -6.5, -3.7, -9.93, -12, -12, -12, -12, -12, -12},
		Bass:  12, BassHz: 120,
		Treble: -12, TrebleHz: 6000,
		Width:    2,
		Presence: 10,
		Reverb:   &player.Reverb{Decay: 3.59, Damping: 0.02, Density: 60, Diffusion: 0.4, Wet: -20, Early: -3},
	},
	"录音棚立体声": &player.Effect{},
	"毛不易《小王》专属音效": &player.Effect{
		Bands:  [10]float64{-5, -4, -2, -0.5, 1.5, 2.5, 0, -3, -5, -5},
		Reverb: &player.Reverb{Decay: 1, Damping: 0.0225, Density: 80, Diffusion: 1, Wet: -80, Early: -14},
	},
	"8D环绕": &player.Effect{
		Width:    1.6,
		Presence: 8,
		Rotate:   &player.Rotate{Velocity: 45},
		Reverb:   ambienceRoom(1),
	},
	"迷幻电音": &player.Effect{
		Bands: [10]float64{5, 6.09, 2.2, 0, -1.6, 1.5, 0, 1, 2.57, 3.77},
		Bass:  3, BassHz: 120,
		Treble: 2, TrebleHz: 6000,
	},
	"民谣音效": &player.Effect{
		Bands:  [10]float64{0, 3, 0, -0.8, 1.5, 4.8, 5.8, 3.2, -0.5, 2},
		Treble: 1, TrebleHz: 6000,
	},
	"清澈人声": &player.Effect{
		// The v2 chain this preset carries: its own ten bands plus the
		// five parametric bands that are on in the JSON.
		Bands: [10]float64{-1, -0.6, -0.4, -0.6, -0.8, -0.2, 1.4, 1.2, 0.2, 0},
		PEQ: []player.PEQBand{
			{Type: 8, Freq: 800, Gain: 4.4, Q: 0.6},
			{Type: 8, Freq: 12000, Gain: -3.2, Q: 1.2},
			{Type: 6, Freq: 10000, Gain: -1.2, Q: 1},
			{Type: 6, Freq: 6000, Gain: 1, Q: 1},
			{Type: 6, Freq: 700, Gain: -1, Q: 2},
		},
		Limiter: &player.Limiter{Threshold: -0.8, Ratio: 4, Attack: 0.005, Release: 0.12},
	},
	"水晶立体声": &player.Effect{
		Reverb: ambienceRoom(6),
	},
	"婉约古风": &player.Effect{
		Bands: [10]float64{4, 2, 0, -0.5, -1, 3.5, 4.5, 1, -1, 3},
		Bass:  2, BassHz: 120,
		Treble: 2, TrebleHz: 6000,
	},
	"嘻哈音效": &player.Effect{
		Bands: [10]float64{5.6, 5.09, 2, 0.5, -2, 1.2, 3.79, 0.5, 1.5, 4},
		Bass:  2, BassHz: 120,
		Treble: 2, TrebleHz: 6000,
	},
	"演唱会现场": &player.Effect{
		Bands: [10]float64{5.59, 5, 3, 0, -1, 0, 3.09, 4.5, 4, 5},
		Bass:  3, BassHz: 120,
		Treble: 2, TrebleHz: 6000,
	},
	"摇滚经典": &player.Effect{
		Bands:    [10]float64{-5.7, 0, 1.5, -3.81, -0.2, -1.1, 0.6, 1.5, 1.91, 1.91},
		Width:    1.5,
		Presence: 2,
		Reverb:   ambienceRoom(3),
	},
	"音乐厅": &player.Effect{
		Reverb: ambienceRoom(3),
	},
	"震撼全景": &player.Effect{},
	"《不完美人生指南》专属音效": &player.Effect{
		Bands:    [10]float64{-1, -1, -2, -3, -2, -2, -1, -1, -1, -1},
		Width:    1.15,
		Presence: 0.5,
		Reverb:   ambienceRoom(2),
	},
	"HiFi电子管": &player.Effect{},
	"HiFi现场":  &player.Effect{},
	"LiveHouse现场": &player.Effect{
		Reverb: &player.Reverb{Decay: 1.5, Damping: 0.0279, Density: 60, Diffusion: 0.8, Wet: -20, Early: -23},
	},
	"NINEONE#专属音效": &player.Effect{
		Bands:  [10]float64{0, 0, -1, -1, -2, 1, 2, 2, 0, 0},
		Reverb: &player.Reverb{Decay: 1.2, Damping: 0.035, Density: 35, Diffusion: 1, Wet: -22, Early: -28},
	},
	"3D环绕": &player.Effect{
		Width:    1.4,
		Presence: 6,
		Reverb:   ambienceRoom(1),
	},
}

// presetIRFiles are the impulses the presets that are a convolution alone
// carry, the .ncae payloads the Mac client decrypts as a WAV.
var presetIRFiles = map[string]string{
	"超重低音":    "chaozhongdiyin.wav",
	"复古收音机":   "fugushouyinji.wav",
	"高解析人声":   "gaojiexirensheng.wav",
	"怀旧卡带机":   "huaijiukataiji.wav",
	"录音棚立体声":  "luyinpeng.wav",
	"震撼全景":    "zhenhanquanjing.wav",
	"HiFi电子管": "hifidianziguan.wav",
	"HiFi现场":  "hifixianchang.wav",
}

func init() {
	for name, file := range presetIRFiles {
		if e := effectPresets[name]; e != nil {
			e.FIR = loadPresetIR(file)
		}
	}
}

// ambienceRoom is the room the client's stereo enhancer picks for an
// ambience setting: it has no impulse of its own, so the player builds the
// closest room it can from the same numbers.
func ambienceRoom(a float64) *player.Reverb {
	switch a {
	case 0:
		return &player.Reverb{Decay: 0.8, Damping: 0.05, Density: 40, Diffusion: 0.6, Wet: -20, Early: -14}
	case 1:
		return &player.Reverb{Decay: 1.2, Damping: 0.05, Density: 50, Diffusion: 0.7, Wet: -20, Early: -15}
	case 2:
		return &player.Reverb{Decay: 1.6, Damping: 0.04, Density: 60, Diffusion: 0.8, Wet: -21, Early: -16}
	case 3:
		return &player.Reverb{Decay: 2.4, Damping: 0.03, Density: 60, Diffusion: 0.85, Wet: -22, Early: -18}
	case 6:
		return &player.Reverb{Decay: 1, Damping: 0.02, Density: 70, Diffusion: 0.9, Wet: -20, Early: -16}
	}
	return nil
}

// effectPreset is the effect a preset applies. It returns the same one for
// the same name, so picking it again builds nothing.
func effectPreset(name string) *player.Effect {
	return effectPresets[name]
}
