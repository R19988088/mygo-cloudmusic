package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/player"
)

// applyEffect puts the effect the listener chose over what plays, or takes it
// off.
func (a *app) applyEffect() {
	var e *player.Effect
	if a.settings.EffectsOn && !svipEffects[a.settings.Effect] {
		e = effectPreset(a.settings.Effect)
	}
	a.pl.SetEffect(e)
}

// audioEffects are the effects the player offers, in the order the logged-in
// Mac client's "更多音效" panel lists them: two columns, row by row. The
// client's curated row above this list is a recommendation, not another set of
// presets, so it is not repeated here.
var audioEffects = []string{
	"3D环绕", "怀旧卡带机", "HiFi电子管", "演唱会现场", "360°环绕", "高解析人声",
	"8D环绕", "震撼全景", "教堂混响", "清澈人声", "摇滚经典", "HiFi现场",
	"动感电音", "环绕立体声", "水晶立体声", "《不完美人生指南》专属音效", "婉约古风", "独享立体声",
	"嘻哈音效", "毛不易《小王》专属音效", "纯净ACG", "NINEONE#专属音效", "录音棚立体声", "极重低音",
	"复古收音机", "狂嗨LIVE", "音乐厅", "超重低音", "LiveHouse现场", "民谣音效", "迷幻电音",
}

// cvipEffects are the presets the logged-in Mac client puts its black CVIP
// pill beside: the ten that need black vinyl membership.
var cvipEffects = map[string]bool{
	"怀旧卡带机":        true,
	"HiFi电子管":      true,
	"360°环绕":       true,
	"高解析人声":        true,
	"摇滚经典":         true,
	"HiFi现场":       true,
	"动感电音":         true,
	"毛不易《小王》专属音效":  true,
	"NINEONE#专属音效": true,
	"复古收音机":        true,
}

// svipEffects are the presets the client puts behind SVIP instead: today only
// 8D环绕, whose badge is gold rather than black.
var svipEffects = map[string]bool{
	"8D环绕": true,
}

// effectBadge is the membership pill the client shows beside a preset. CVIP
// uses its own bitmap so the C's red dot and the letter shapes survive at
// badge size; SVIP is drawn as a gold pill.
func (a *app) effectBadge(c *ui.Context, name string, faded bool) {
	switch {
	case svipEffects[name]:
		b := ui.Box(c).Height(16).PaddingX(4).Radius(8).Background(ui.RGBA(212, 165, 86, 0.18)).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, "SVIP").FontSize(7.5).FontWeight(800).TextColor(ui.RGB(176, 120, 32))
		})
		if faded {
			b.Opacity(0.55)
		}
	case cvipEffects[name]:
		b := ui.Image(c, cvipBadge).Size(22.2, 9.6)
		if faded {
			b.Opacity(0.55)
		}
	}
}

// effectNow says which effect plays, as the popover shows it beside its switch.
func (a *app) effectNow() string {
	switch {
	case !a.settings.EffectsOn:
		return "已关闭"
	case a.settings.Effect == "":
		return "未选择"
	case svipEffects[a.settings.Effect]:
		return a.settings.Effect + "（SVIP 未解锁）"
	}
	return a.settings.Effect
}

// effectsButton is the whale tail, which opens the effects in a popover beside
// it: the switch that turns them on, and the presets to pick from.
func (a *app) effectsButton(c *ui.Context, color ui.Color) {
	lit := color
	if a.settings.EffectsOn && a.settings.Effect != "" {
		lit = a.pal.accent
	}
	b := iconButton(c.Key("effects-button"), iconWhale, 16, lit, "音效")
	if b.Clicked() {
		a.fxOpen = !a.fxOpen
	}
	pop := popoverColors(a.pal.dark)
	ui.PopoverBase(c.Key("effects-popover"), b, &a.fxOpen, func(panel ui.Element) {
		panel.AttachTo(b, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, 11, 0).
			Width(420).Padding(13, 14, 14, 14).Radius(14).Background(pop.fill).Border(0.5, pop.edge).
			Shadow(0, 8, 24, -4, ui.RGBA(0, 0, 0, 0.2)).Gap(11).Label("音效")
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			sw := ui.Switch(c, &a.settings.EffectsOn).Label("音效开关")
			if sw.Changed() {
				a.settings.save()
				a.applyEffect()
			}
			ui.Text(c, "音效").FontSize(13).FontWeight(700).TextColor(a.pal.text)
			ui.Box(c).Grow(1)
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.effectNow()).FontSize(12).TextColor(a.pal.muted).SingleLine()
				if a.settings.EffectsOn {
					a.effectBadge(c, a.settings.Effect, false)
				}
			})
		})
		ui.Grid(c).Columns(2).GapX(8).GapY(6).Children(func() {
			for _, name := range audioEffects {
				a.effectsCell(c, name)
			}
		})
	})
}

// effectsCell is one preset in the effects popover: the chosen one carries the
// accent, the others only show it under the pointer, and all of them fade
// while the effects are off.
func (a *app) effectsCell(c *ui.Context, name string) {
	// The presets all carry their parameters now; a missing one would still
	// show its name, greyed, rather than pretend to play.
	label := name
	if effectPreset(name) == nil {
		label += "·"
	}
	cell := ui.ButtonBase(c.Key("fx-" + name)).Height(30).PaddingX(8).Radius(8).Center().Label(name)
	locked := svipEffects[name]
	cell.Disabled(locked)
	on := a.settings.EffectsOn
	sel := a.settings.Effect == name
	fill, fg := ui.Transparent, a.pal.text
	if locked || effectPreset(name) == nil {
		fg = a.pal.muted
	}
	if !on && !sel {
		fg = a.pal.faint
	}
	switch {
	case sel && on:
		fill, fg = a.pal.accent.Alpha(0.13), a.pal.accent
	case sel:
		fill, fg = a.pal.accent.Alpha(0.13), a.pal.muted
	case !locked && cell.Hovered():
		fill = a.pal.hover
	}
	if locked {
		fill, fg = ui.Transparent, a.pal.muted
	}
	cell.Background(cell.AnimateColor("bg", fill, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := ui.Pose{}
	if cell.Pressed() {
		pose.Scale = 0.97
	}
	cell.AnimatePose(pose, ui.Snappy)
	cell.Children(func() {
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(fg).SingleLine()
			a.effectBadge(c, name, !on)
		})
	})
	// Picking a preset turns the effects on, as the client does: one that
	// leaves them off would take the click and change nothing.
	if !locked && cell.Clicked() {
		a.settings.Effect, a.settings.EffectsOn = name, true
		a.settings.save()
		a.applyEffect()
	}
}
