package main

import (
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"hexes/game"
)

// The arena on screen: the MENU row that goes in and out, the pads and
// words on its floor, and a line saying what each pad just did.

// toggleArena goes into the arena from the menu, or back out.
func (g *Game) toggleArena() {
	sim := g.sim
	if sim.Arena {
		if err := sim.LeaveArena(); err != nil {
			g.showHint("Couldn't leave the arena: " + err.Error())
			return
		}
		g.arenaN, g.inArena = sim.ArenaN, false
		g.showHint("Back on your own run. Nothing from the arena came with you.")
	} else {
		if err := sim.EnterArena(); err != nil {
			msg := err.Error()
			g.showHint(strings.ToUpper(msg[:1]) + msg[1:] + ".")
			return
		}
		g.arenaN, g.inArena = sim.ArenaN, true
		g.showHint("ARENA: step on a pad to load a kit; RESET stands the dummies up.\nThe workbench has every part. The stairs take you home, untouched.")
	}
	g.menu = menuClosed
	g.camX, g.camY = sim.P().Pos()
	g.fxs.parts.Clear()
	g.decals.clear()
}

// arenaNews says what a pad just did, once.
func (g *Game) arenaNews() {
	sim := g.sim
	if g.inArena && !sim.Arena { // the stairs took you home
		g.inArena = false
		g.showHint("Back on your own run. Nothing from the arena came with you.")
		return
	}
	if !sim.Arena || sim.ArenaN == g.arenaN {
		return
	}
	g.arenaN = sim.ArenaN
	under := -99
	if i := sim.ArenaPadAt(sim.P().At); i >= 0 {
		under = sim.ArenaPads[i].Kit
	}
	switch k := sim.ArenaKit; {
	case (under == game.PadElite || under == game.PadMix) && sim.ArenaElite != 0:
		g.showHint(sim.ArenaElite.Names() + " brute up in the pen with its pack. Tap its name for what beats it.")
	case under == game.PadReset:
		g.showHint("Reset: every dummy up, your rig cool, your hull full.")
	case k == game.PadMine:
		g.showHint("Your own build is back in.")
	case k >= 0 && k < len(game.ArenaKits):
		g.showHint(game.ArenaKits[k].Name + " kit loaded: " + game.ArenaKits[k].Blurb + ".")
	}
}

// drawArena draws the arena's pads and the words on its floor.
func (g *Game) drawArena(screen *ebiten.Image) {
	sim := g.sim
	if !sim.Arena {
		return
	}
	s := g.size
	for _, l := range game.ArenaLabels {
		x, y := l.At.Pixel()
		sx, sy := g.toScreen(x, y)
		g.outlined(screen, g.small, l.Text, sx, sy, fade(colDim, 0.9), 0.9)
	}
	on := sim.ArenaPadAt(sim.P().At)
	for i, p := range sim.ArenaPads {
		x, y := p.At.Pixel()
		sx, sy := g.toScreen(x, y)
		if sx < -s*3 || sy < -s || sx > float64(g.w)+s*3 || sy > float64(g.h)+s {
			continue
		}
		c := colBench
		switch {
		case p.Kit == game.PadReset:
			c = colStairs
		case p.Kit == game.PadMine:
			c = colPlayer
		case p.Kit == game.PadElite || p.Kit == game.PadMix:
			c = colPlate
		case p.Kit >= 0 && p.Kit < int(game.NumSchools):
			c = typeColor(game.SchoolType(sim.Reg, game.School(p.Kit)))
		}
		lit := p.Kit == sim.ArenaKit && p.Kit != game.PadReset
		a := float32(0.5)
		if lit || i == on {
			a = 0.75 + 0.2*float32(math.Sin(float64(g.frame)*0.1))
		}
		cr, cg, cb := colorF(c)
		g.glow(screen, sx, sy, s*1.1, cr, cg, cb, 0.18*a)
		drawHex(screen, sx, sy, s*0.42, false, fade(c, 0.22*a), fade(c, a), g.u(2))
		if lit {
			vector.DrawFilledCircle(screen, float32(sx), float32(sy), float32(s*0.1), fade(c, 1), true)
		}
		// Names go to the right of the pads, out of the way of the wall.
		g.outlinedLeft(screen, p.Name, sx+s*0.55, sy, fade(c, 0.95))
	}
}

// outlinedLeft is outlined small text that starts at x.
func (g *Game) outlinedLeft(dst *ebiten.Image, s string, x, y float64, c color.RGBA) {
	d := float64(g.u(1.5))
	sh := color.RGBA{0x05, 0x06, 0x0a, 0xe6}
	for _, o := range [][2]float64{{-d, 0}, {d, 0}, {0, -d}, {0, d}, {d, d}} {
		g.label(dst, g.small, s, x+o[0], y+o[1], sh, false)
	}
	g.label(dst, g.small, s, x, y, c, false)
}
