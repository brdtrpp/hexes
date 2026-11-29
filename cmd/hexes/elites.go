package main

import (
	"image/color"
	"math"
	"sort"

	"hexes/fx"
	"hexes/game"
	"hexes/skill"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Elites on the field: a turning ring (tinted by the type an Insulated
// one shrugs off, flickering hot while Overclocked), a faint ring on
// packmates that carry a weak copy, a ward bar, the tether between twins
// and the siphon line to you. Only the few nearest elites get a name
// plate, so a crowded room stays readable on a phone; tap one for its
// card.

const maxPlates = 3

var (
	colWard   = color.RGBA{0x9f, 0xe8, 0xff, 0xff}
	colTether = color.RGBA{0xc8, 0x9b, 0xff, 0xff}
	colSiphon = color.RGBA{0x3d, 0x9b, 0xff, 0xff}
	colPlate  = color.RGBA{0xff, 0xd0, 0x6a, 0xff}
)

// plateBox is a drawn name plate, kept so a tap can find it.
type plateBox struct {
	r  rect
	id int
}

// drawEliteMarks draws the ring and ward bar on one foe. top is the
// screen height of the foe's head, where the bars stack.
func (g *Game) drawEliteMarks(screen *ebiten.Image, a *game.Actor, i int, l *actorLook) {
	sim := g.sim
	t := float64(g.frame) / 60
	R, alpha := l.R, l.alpha
	switch {
	case a.Elite():
		c := colText
		if a.Affix&game.Insulated != 0 {
			c = typeColor(a.Insul)
		}
		spin := float32(0.4)
		if a.Overclocking() {
			spin = 1.6
			if int(t*10)%2 == 0 {
				c = colHot
			}
		}
		g.ringPath(l.gx, l.gy, R*1.3, fx.RingStyle{Sides: 40, Dash: 0.6, Spin: spin}, t, 0, 0, 2*math.Pi, true)
		g.strokePath(screen, c, 0.75*alpha, g.u(1.8))
	case a.Weak != 0:
		g.ringPath(l.gx, l.gy, R*1.25, fx.RingStyle{Sides: 24, Dash: 0.8, Spin: 0.2}, t, 0, 0, 2*math.Pi, true)
		g.strokePath(screen, colText, 0.3*alpha, g.u(1.2))
	}
	// Tether: a line to a live twin, drawn once per pair.
	if a.Twin != skill.NoEntity && int(a.Twin) > i {
		if b := &sim.Actors[a.Twin]; b.U.Alive {
			bx, by := b.Pos()
			sx, sy, _ := g.project(bx, by)
			g.dashLine(screen, l.gx, l.gy, sx, sy, colTether, 0.55*alpha, t)
		}
	}
	if sim.Siphoning(i) {
		px, py := sim.P().Pos()
		sx, sy, _ := g.project(px, py)
		g.dashLine(screen, l.gx, l.gy, sx, sy, colSiphon, 0.5*alpha, -t*2)
	}
	if a.WardMax > 0 && a.U.Ward > 0 && alpha > 0.5 {
		s := g.size
		bw := float32(s * 1.3 * l.p)
		bh := g.u(2.5)
		bx0, by0 := float32(l.tx)-bw/2, float32(l.ty-R*viewCos*l.p*l.p)-g.u(13)
		vector.DrawFilledRect(screen, bx0-g.u(1), by0-g.u(1), bw+g.u(2), bh+g.u(2), color.RGBA{0, 0, 0, 0xd0}, false)
		vector.DrawFilledRect(screen, bx0, by0, bw*a.U.Ward/a.WardMax, bh, colWard, false)
	}
}

// drawRevives marks a tethered body waiting on its twin: a shrinking
// ring where it lies and the tether still running to the twin.
func (g *Game) drawRevives(screen *ebiten.Image) {
	sim := g.sim
	t := float64(g.frame) / 60
	for i := range sim.Actors {
		a := &sim.Actors[i]
		if a.U.Alive || a.Revive <= 0 {
			continue
		}
		x, y := a.Pos()
		al := g.seeAt(x, y)
		if al < 0.05 {
			continue
		}
		gx, gy, _ := g.project(x, y)
		R := g.look.bodyR[a.Kind] * g.spriteK()
		k := float64(a.Revive / game.TetherBack)
		g.ringPath(gx, gy, R*(0.6+0.9*k), fx.RingStyle{Sides: 30, Dash: 0.5, Spin: 0.8}, t, 0, 0, 2*math.Pi, true)
		g.strokePath(screen, colTether, 0.8*al, g.u(1.8))
		if a.Twin != skill.NoEntity {
			if b := &sim.Actors[a.Twin]; b.U.Alive {
				bx, by := b.Pos()
				sx, sy, _ := g.project(bx, by)
				g.dashLine(screen, gx, gy, sx, sy, colTether, 0.7*al, t*2)
			}
		}
	}
}

// dashLine strokes a marching dashed line; t moves the dashes.
func (g *Game) dashLine(screen *ebiten.Image, x0, y0, x1, y1 float64, c color.RGBA, a float32, t float64) {
	d := math.Hypot(x1-x0, y1-y0)
	if d < 1 {
		return
	}
	step := float64(g.u(10))
	ux, uy := (x1-x0)/d, (y1-y0)/d
	p := &g.fxs.path
	*p = vector.Path{}
	off := math.Mod(t*step*2, step)
	if off < 0 {
		off += step
	}
	for s := off - step; s < d; s += step {
		a0, a1 := max(0, s), min(d, s+step*0.55)
		if a1 <= a0 {
			continue
		}
		p.MoveTo(float32(x0+ux*a0), float32(y0+uy*a0))
		p.LineTo(float32(x0+ux*a1), float32(y0+uy*a1))
	}
	g.strokePath(screen, c, a, g.u(1.6))
}

// drawPlates names the nearest elites in sight and keeps their boxes for
// taps.
func (g *Game) drawPlates(screen *ebiten.Image) {
	sim := g.sim
	g.plates = g.plates[:0]
	px, py := sim.P().Pos()
	type cand struct {
		id int
		d  float64
		l  actorLook
	}
	var cs []cand
	for i := range sim.Actors {
		a := &sim.Actors[i]
		if !a.U.Alive || !a.Elite() || a.Extra() {
			continue
		}
		l := g.actorLookOf(i)
		if !l.visible || l.alpha < 0.5 {
			continue
		}
		x, y := a.Pos()
		cs = append(cs, cand{i, math.Hypot(x-px, y-py), l})
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].d < cs[j].d })
	if len(cs) > maxPlates {
		cs = cs[:maxPlates]
	}
	for _, c := range cs {
		a := &sim.Actors[c.id]
		l := c.l
		y := l.ty - l.R*viewCos*l.p*l.p - float64(g.u(24))
		if a.Exposed > 0 {
			y -= float64(g.u(12))
		}
		name := sim.Plate(c.id)
		w, _ := text.Measure(name, g.small, 0)
		h := g.small.Size * 1.3
		g.outlined(screen, g.small, name, l.tx, y, fade(colPlate, l.alpha), l.alpha)
		pad := float64(g.u(6))
		g.plates = append(g.plates, plateBox{rect{l.tx - w/2 - pad, y - h/2 - pad, w + 2*pad, h + 2*pad}, c.id})
	}
}

// plateHit is the elite whose plate is under x, y, or -1.
func (g *Game) plateHit(x, y float64) int {
	for _, p := range g.plates {
		if p.r.hit(x, y) && g.sim.Actors[p.id].U.Alive {
			return p.id
		}
	}
	return -1
}
