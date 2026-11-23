package main

// Saving, the menu and the salvage cache. Progress saves on its own: the
// sim flags anything worth keeping and autosave writes it, at most once a
// second while playing and at once on floor changes, deaths and edits
// made with the game paused. The menu is the only way to wipe a save, and
// it asks twice. Every control is a tap; nothing is typed.

import (
	"errors"
	"fmt"
	"image/color"
	"log"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"hexes/game"
	"hexes/loot"
)

// toggleMove switches walking between following the finger and the
// thumb stick, and remembers it.
func (g *Game) toggleMove() {
	g.stickMode = !g.stickMode
	g.stick.End()
	mode := "follow"
	if g.stickMode {
		mode = "stick"
	}
	savePref(stickPref, mode)
	g.click(g.stickMode)
}

// saveKey is where progress lives: localStorage in the browser, a file
// in the config folder on desktop.
const saveKey = "hexes.save"

// keptKey holds a save this build couldn't read (one from a newer
// version, or one a format change broke), so it's never overwritten.
// Each start tries it again: once a build reads it, it's back.
const keptKey = "hexes.save.kept"

type menuState uint8

const (
	menuClosed menuState = iota
	menuOpen
	menuConfirm // asking whether to wipe everything
)

// loadSave picks up where the player left off, if there's a save. Old
// saves are upgraded on the way in (game.Upgrade), so an update never
// starts anyone over. A save that still won't load is set aside, not lost.
func (g *Game) loadSave() {
	s, kept := loadPref(saveKey), loadPref(keptKey)
	if kept != "" && kept != s {
		// A save set aside earlier: if this build reads it and it's the
		// deeper run, it's the one to play.
		if kb := game.SaveBest([]byte(kept)); kb >= 0 && kb >= game.SaveBest([]byte(s)) {
			if err := g.sim.LoadSave([]byte(kept)); err == nil {
				savePref(saveKey, kept)
				savePref(keptKey, "")
				g.showHint("Your earlier save is back")
				g.camX, g.camY = g.sim.P().Pos()
				return
			}
		}
	}
	if s == "" {
		return
	}
	err := g.sim.LoadSave([]byte(s))
	if err == nil {
		if kept != "" && game.SaveBest([]byte(kept)) >= 0 {
			// The set-aside save reads now but this one went further.
			savePref(keptKey, "")
		}
		g.camX, g.camY = g.sim.P().Pos()
		return
	}
	log.Printf("hexes: save not loaded: %v", err)
	if kept == "" {
		savePref(keptKey, s)
	}
	if errors.Is(err, game.ErrNewerSave) {
		g.showHint("Your save is from a newer version of the game.\nIt's kept safe and comes back once this page updates")
		return
	}
	g.showHint("Your save couldn't be read, so it's kept safe\nand comes back once an update can read it")
}

// autosave writes progress when the sim says something changed. While
// the game runs it waits a second between writes so a burst of pickups is
// one write; otherwise it writes now.
func (g *Game) autosave() {
	s := g.sim
	if !s.Dirty {
		return
	}
	paused := g.ed.on || g.menu != menuClosed
	if s.State == game.Playing && !paused && g.frame-g.savedAt < 60 {
		return
	}
	b, err := s.Save()
	if err != nil {
		log.Printf("hexes: save failed: %v", err)
		return
	}
	savePref(saveKey, string(b))
	g.savedAt = g.frame
}

func (g *Game) openMenu() {
	if g.ed.on {
		return
	}
	g.menu = menuOpen
	g.stick.End()
}

type menuLayout struct {
	panel, left, right rect
	// The sound row: volume down, sound on/off (shows the level), up.
	vdown, vmid, vup rect
	// move switches walking between follow and the thumb stick.
	move rect
	// arena goes into the arena, or out of it.
	arena rect
}

func (g *Game) menuLayout() menuLayout {
	W, H, k := float64(g.w), float64(g.h), g.k
	pw := math.Min(W-28*k, 440*k)
	ph := math.Min(H-28*k, 480*k)
	px, py := (W-pw)/2, (H-ph)/2
	gap, bh := 12*k, 50*k
	bw := (pw - 3*gap) / 2
	by := py + ph - gap - bh
	rh := 44 * k
	ry := by - gap - rh
	sq := rh * 1.3
	my := ry - gap - rh
	ay := my - gap - rh
	return menuLayout{
		arena: rect{px + gap, ay, pw - 2*gap, rh},
		move:  rect{px + gap, my, pw - 2*gap, rh},
		panel: rect{px, py, pw, ph},
		left:  rect{px + gap, by, bw, bh},
		right: rect{px + 2*gap + bw, by, bw, bh},
		vdown: rect{px + gap, ry, sq, rh},
		vmid:  rect{px + 2*gap + sq, ry, pw - 4*gap - 2*sq, rh},
		vup:   rect{px + pw - gap - sq, ry, sq, rh},
	}
}

// updateMenu runs the menu while it's open and reports whether it took
// the frame. Esc or M opens and closes it.
func (g *Game) updateMenu() bool {
	toggle := inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeyM)
	if g.menu == menuClosed {
		if toggle && !g.ed.on {
			g.openMenu()
			return true
		}
		return false
	}
	if toggle {
		g.menu = menuClosed
		return true
	}
	var taps [][2]float64
	for _, id := range inpututil.AppendJustPressedTouchIDs(nil) {
		x, y := ebiten.TouchPosition(id)
		taps = append(taps, [2]float64{float64(x), float64(y)})
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		x, y := ebiten.CursorPosition()
		taps = append(taps, [2]float64{float64(x), float64(y)})
	}
	l := g.menuLayout()
	for _, t := range taps {
		open := g.menu == menuOpen
		switch {
		case open && l.vdown.hit(t[0], t[1]):
			g.nudgeVolume(-10)
		case open && l.vup.hit(t[0], t[1]):
			g.nudgeVolume(10)
		case open && l.vmid.hit(t[0], t[1]):
			g.toggleMute()
		case open && l.move.hit(t[0], t[1]):
			g.toggleMove()
		case open && l.arena.hit(t[0], t[1]):
			g.toggleArena()
		case l.left.hit(t[0], t[1]) && g.menu == menuOpen:
			g.menu = menuConfirm
		case l.left.hit(t[0], t[1]) && g.menu == menuConfirm:
			g.sim.NewRun(uint64(time.Now().UnixNano()))
			savePref(keptKey, "") // a wipe wipes a set-aside save too
			g.resetTeach()
			g.sim.OfferKits()
			g.camX, g.camY = g.sim.P().Pos()
			g.menu = menuClosed
		case l.right.hit(t[0], t[1]) && g.menu == menuConfirm:
			g.menu = menuOpen
		case l.right.hit(t[0], t[1]), !l.panel.hit(t[0], t[1]):
			g.menu = menuClosed
		}
		break // one tap per frame
	}
	return true
}

func (g *Game) drawMenu(screen *ebiten.Image) {
	sim := g.sim
	l := g.menuLayout()
	k := g.k
	vector.DrawFilledRect(screen, 0, 0, float32(g.w), float32(g.h), color.RGBA{0x05, 0x06, 0x0b, 0xd8}, false)
	g.drawRect(screen, l.panel, color.RGBA{0x14, 0x18, 0x24, 0xff}, color.RGBA{0x3a, 0x42, 0x58, 0xff})
	cx := l.panel.x + l.panel.w/2
	ty := l.panel.y + 30*k
	body := rect{l.panel.x + 8*k, ty + 22*k, l.panel.w - 16*k, l.arena.y - ty - 30*k}
	if g.menu == menuConfirm {
		body.h = l.left.y - ty - 30*k
	}
	if g.menu == menuConfirm {
		g.label(screen, g.big, "START FRESH?", cx, ty, colHot, true)
		g.wrapLabel(screen, "This wipes your rig, level, pack and hexes and starts you over at depth 1. It can't be undone.", body, colText)
		g.drawRect(screen, l.left, fade(colHot, 0.25), colHot)
		g.label(screen, g.face, "WIPE IT", l.left.x+l.left.w/2, l.left.y+l.left.h/2, colText, true)
		g.drawRect(screen, l.right, fade(colStairs, 0.25), colStairs)
		g.label(screen, g.face, "KEEP IT", l.right.x+l.right.w/2, l.right.y+l.right.h/2, colText, true)
		return
	}
	g.label(screen, g.big, "MENU", cx, ty, colText, true)
	data := fmt.Sprintf("Data %d", sim.DataTotal())
	if sim.Unbanked > 0 {
		data += fmt.Sprintf(" (%d unbanked)", sim.Unbanked)
	}
	info := fmt.Sprintf("%s · level %d · pack %d/%d. Deepest %d · deaths %d · kills %d. Progress saves on this device by itself. Every %dth depth is a checkpoint that secures your pack.",
		data, sim.P().U.Level, sim.Stash.Inv.Count(), loot.InventorySize, sim.Best, sim.Deaths, sim.Kills, game.CheckpointEvery)
	if n := sim.Unsecured(); n > 0 {
		info += fmt.Sprintf(" %d new parts are safe once you reach depth %d.", n, sim.NextCheckpoint())
	}
	if c := &sim.Cache; c.Active {
		info += fmt.Sprintf(" Your salvage cache (%d parts) waits on depth %d.", c.N, c.Depth)
	}
	if sim.Arena {
		info = "You're in the arena. The pads on the west wall load a kit for each school; RESET stands every dummy up. The workbench by the door has every part. Nothing here touches your run: the stairs or the button below take you home."
	}
	g.wrapLabel(screen, info, body, colDim)
	g.drawSoundRow(screen, l)
	move, mc := "MOVE: FOLLOW YOUR FINGER", colDim
	if g.stickMode {
		move, mc = "MOVE: THUMB STICK", colPlayer
	}
	g.drawRect(screen, l.move, colPanel, mc)
	g.label(screen, g.face, move, l.move.x+l.move.w/2, l.move.y+l.move.h/2, mc, true)
	arena := "ARENA: TRY EVERY SKILL"
	if sim.Arena {
		arena = "LEAVE THE ARENA"
	}
	g.drawRect(screen, l.arena, fade(colBench, 0.18), colBench)
	g.label(screen, g.face, arena, l.arena.x+l.arena.w/2, l.arena.y+l.arena.h/2, colText, true)
	g.drawRect(screen, l.left, colPanel, colHot)
	g.label(screen, g.face, "START FRESH", l.left.x+l.left.w/2, l.left.y+l.left.h/2, colHot, true)
	g.drawRect(screen, l.right, fade(colStairs, 0.25), colStairs)
	g.label(screen, g.face, "RESUME", l.right.x+l.right.w/2, l.right.y+l.right.h/2, colText, true)
}

// drawSalvage draws the salvage cache when it's on this floor: a gold
// crate with a ring that breathes, or an arrow at the screen edge pointing
// to it when it's out of view.
func (g *Game) drawSalvage(screen *ebiten.Image) {
	c := &g.sim.Cache
	if !c.Active || c.Depth != g.sim.Depth {
		return
	}
	s := g.size
	x, y := c.At.Pixel()
	sx, sy := g.toScreen(x, y)
	pulse := 0.5 + 0.5*math.Sin(float64(g.frame)*0.1)
	margin := s * 1.5
	if sx >= -s && sy >= -s && sx <= float64(g.w)+s && sy <= float64(g.h)+s {
		vector.StrokeCircle(screen, float32(sx), float32(sy), float32(s*(0.75+0.25*pulse)), g.u(2.5), fade(colSalvage, float32(0.5+0.5*pulse)), true)
		drawHex(screen, sx, sy, s*0.45, false, fade(colSalvage, 0.85), color.RGBA{0xff, 0xf0, 0xc0, 0xff}, g.u(2))
		g.label(screen, g.small, fmt.Sprintf("SALVAGE %d", c.N), sx, sy-s*1.2, colSalvage, true)
		return
	}
	// Off screen: an arrow on the edge, toward the cache.
	cx, cy := float64(g.w)/2, float64(g.h)/2
	dx, dy := sx-cx, sy-cy
	l := math.Hypot(dx, dy)
	if l < 1 {
		return
	}
	dx, dy = dx/l, dy/l
	t := math.Min((cx-margin)/math.Max(1e-6, math.Abs(dx)), (cy-margin)/math.Max(1e-6, math.Abs(dy)))
	ax, ay := cx+dx*t, cy+dy*t
	r := s * 0.55
	var p vector.Path
	p.MoveTo(float32(ax+dx*r), float32(ay+dy*r))
	p.LineTo(float32(ax-dx*r*0.6-dy*r*0.7), float32(ay-dy*r*0.6+dx*r*0.7))
	p.LineTo(float32(ax-dx*r*0.6+dy*r*0.7), float32(ay-dy*r*0.6-dx*r*0.7))
	p.Close()
	vs, is := p.AppendVerticesAndIndicesForFilling(nil, nil)
	paint(vs, fade(colSalvage, float32(0.6+0.4*pulse)))
	screen.DrawTriangles(vs, is, whiteSub(), &ebiten.DrawTrianglesOptions{AntiAlias: true})
	g.label(screen, g.small, "SALVAGE", ax-dx*r*2, ay-dy*r*2, colSalvage, true)
}

// drawSoundRow draws the menu's volume controls.
func (g *Game) drawSoundRow(screen *ebiten.Image, l menuLayout) {
	s := &g.snd
	c := colStairs
	label := fmt.Sprintf("SOUND %d%%", s.vol)
	switch {
	case s.player == nil:
		c, label = colDim, "NO SOUND HERE"
	case !s.on():
		c, label = colDim, "SOUND OFF"
	}
	for _, r := range []rect{l.vdown, l.vup} {
		g.drawRect(screen, r, colPanel, colDim)
	}
	g.label(screen, g.big, "-", l.vdown.x+l.vdown.w/2, l.vdown.y+l.vdown.h/2, colText, true)
	g.label(screen, g.big, "+", l.vup.x+l.vup.w/2, l.vup.y+l.vup.h/2, colText, true)
	g.drawRect(screen, l.vmid, fade(c, 0.18), c)
	if s.on() { // the level as a bar along the bottom
		m := l.vmid
		vector.DrawFilledRect(screen, float32(m.x+4*g.k), float32(m.y+m.h-6*g.k), float32((m.w-8*g.k)*float64(s.vol)/100), float32(3*g.k), c, false)
	}
	g.label(screen, g.face, label, l.vmid.x+l.vmid.w/2, l.vmid.y+l.vmid.h/2-2*g.k, colText, true)
}
