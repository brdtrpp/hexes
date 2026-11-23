package game

import (
	"bytes"
	"testing"

	"hexes/dungeon"
	"hexes/skill"
)

// arenaSim is a veteran run some floors in, taken into the arena.
func arenaSim(t *testing.T) *Sim {
	t.Helper()
	s := NewVeteran(9)
	s.load(7, 1)
	if err := s.EnterArena(); err != nil {
		t.Fatal(err)
	}
	step(s, 1) // a clock that's run a while, as in play
	return s
}

// standAt puts the player on c.
func standAt(s *Sim, c skill.Coord) {
	p := s.P()
	s.occ[s.Floor.Index(p.At)] = skill.NoEntity
	p.At, p.From, p.MoveT = c, c, 1
	p.X, p.Y = c.Pixel()
	s.occ[s.Floor.Index(c)] = s.Player
	s.arenaOn = -1
	s.refreshSight()
}

// kit loads kit k by its pad, with the player made sturdy.
func kit(t *testing.T, s *Sim, name string) {
	t.Helper()
	for _, pad := range s.ArenaPads {
		if pad.Kit >= 0 && ArenaKits[pad.Kit].Short == name {
			standAt(s, pad.At)
			s.arenaTick(1.0 / 60)
			if s.ArenaKit != pad.Kit {
				t.Fatalf("%s pad loaded kit %d", name, s.ArenaKit)
			}
			for i, eh := range ArenaKits[pad.Kit].Hexes(s.Reg) {
				if s.Load.Names[i] != eh.Name || s.Load.Progs[i] == nil {
					t.Fatalf("%s slot %d holds %q", name, i, s.Load.Names[i])
				}
			}
			return
		}
	}
	t.Fatalf("no %s pad", name)
}

// dummyOf is the live dummy standing for the post of role r and kind k
// nearest c.
func dummyNear(s *Sim, c skill.Coord) skill.EntityID {
	best, bd := skill.NoEntity, 1<<30
	for i := range s.Actors {
		a := &s.Actors[i]
		if a.U.Alive && a.Dummy != DummyNone {
			if d := skill.Dist(a.At, c); d < bd {
				best, bd = skill.EntityID(i), d
			}
		}
	}
	return best
}

func countDummies(s *Sim) int {
	n := 0
	for i := range s.Actors {
		if a := &s.Actors[i]; a.U.Alive && a.Dummy != DummyNone {
			n++
		}
	}
	return n
}

func cast(t *testing.T, s *Sim, slot int, at skill.EntityID) {
	t.Helper()
	cool(s)
	s.stances() // as each frame does before your input
	if o := s.Disp.Cast(s.Player, slot, at); o != skill.Fired {
		t.Fatalf("%s: %s", s.Load.Names[slot], o)
	}
}

// Going in leaves the save alone; coming out puts everything back.
func TestArenaLeavesTheRunAlone(t *testing.T) {
	s := NewVeteran(9)
	s.load(7, 1)
	before, err := s.Save()
	if err != nil {
		t.Fatal(err)
	}
	deaths, depth, names := s.Deaths, s.Depth, s.Load.Names
	if err := s.EnterArena(); err != nil {
		t.Fatal(err)
	}
	if !s.Arena || s.Floor.W != dungeon.ArenaW {
		t.Fatal("not in the arena")
	}
	if n := countDummies(s); n != len(arenaPostsAt()) {
		t.Fatalf("%d dummies, want %d", n, len(arenaPostsAt()))
	}
	if len(s.Locker) < 60 {
		t.Fatalf("the arena locker holds only %d parts", len(s.Locker))
	}
	// Every save while in is the save you came in with.
	in, err := s.Save()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(in, before) {
		t.Fatal("a save in the arena isn't the save from outside")
	}
	// A fall costs nothing and stands you up in the arena again.
	kill(s)
	s.respawn()
	if !s.Arena || s.Deaths != deaths || s.State != Playing {
		t.Fatalf("an arena death: arena %v, deaths %d -> %d", s.Arena, deaths, s.Deaths)
	}
	// Load a kit, then take the stairs home.
	kit(t, s, "MAGE")
	standAt(s, s.Floor.Exit)
	s.Step(1.0 / 60)
	if s.Arena || s.Depth != depth || s.Load.Names != names {
		t.Fatalf("home: arena %v depth %d names %v", s.Arena, s.Depth, s.Load.Names)
	}
	after, _ := s.Save()
	r, q := NewVeteran(1), NewVeteran(1)
	if err := r.LoadSave(before); err != nil {
		t.Fatal(err)
	}
	if err := q.LoadSave(after); err != nil {
		t.Fatal(err)
	}
	if r.Depth != q.Depth || r.DataTotal() != q.DataTotal() || len(r.Locker) != len(q.Locker) || r.Kills != q.Kills {
		t.Fatal("the arena left a mark on the run")
	}
}

// Every kit loads and every hex in it fires.
func TestArenaKitsAllFire(t *testing.T) {
	for _, k := range ArenaKits {
		s := arenaSim(t)
		kit(t, s, k.Short)
		standAt(s, oc(10, 10))
		f := dummyNear(s, s.P().At)
		for i, eh := range k.Hexes(s.Reg) {
			tr := eh.Hex.Slots[eh.Hex.TriggerSlot()].Part.Trigger
			cool(s)
			var o skill.Outcome
			switch tr {
			case skill.OnCast, skill.Rage:
				o = s.Disp.Press(s.Player, i, f)
			case skill.Overload, skill.Guard:
				if o = s.Disp.Press(s.Player, i, f); o == skill.Fired {
					o = s.Disp.Release(s.Player, f)
				}
			default:
				continue // runs on its own
			}
			if o != skill.Fired {
				t.Errorf("%s %s: %s", k.Short, eh.Name, o)
			}
			step(s, 0.5)
		}
	}
}

// A fallen dummy stands again; the reset pad brings them all back.
func TestArenaDummiesStandAgain(t *testing.T) {
	s := arenaSim(t)
	all := countDummies(s)
	for k := 0; k < 3; k++ {
		f := dummyNear(s, oc(12, 6))
		killWith(s, f, SchoolType(s.Reg, SchoolMage))
	}
	if countDummies(s) >= all {
		t.Fatal("nothing fell")
	}
	step(s, ArenaBack+0.5)
	if n := countDummies(s); n != all {
		t.Fatalf("%d of %d dummies stood again", n, all)
	}
	// Many rounds of it never run out of room.
	for round := 0; round < 40; round++ {
		for i := range s.arenaPosts {
			if id := s.arenaPosts[i].id; s.Actors[id].U.Alive {
				killWith(s, id, SchoolType(s.Reg, SchoolMage))
			}
		}
		step(s, ArenaBack+0.2)
	}
	if n := countDummies(s); n != all {
		t.Fatalf("after many rounds %d of %d stand", n, all)
	}
	s.ResetArena()
	if n := countDummies(s); n != all {
		t.Fatalf("reset: %d of %d", n, all)
	}
}

// The schools' signatures work in the arena.
func TestArenaSchools(t *testing.T) {
	t.Run("necro army", func(t *testing.T) {
		s := arenaSim(t)
		kit(t, s, "NECRO")
		standAt(s, oc(11, 6))
		for k := 0; k < 30 && s.minions(s.Player) == 0; k++ {
			cast(t, s, 0, dummyNear(s, s.P().At))
			step(s, 0.3)
		}
		if s.minions(s.Player) == 0 {
			t.Fatal("no drone kill rose")
		}
	})
	t.Run("engineer devices", func(t *testing.T) {
		s := arenaSim(t)
		kit(t, s, "ENGINEER")
		standAt(s, oc(15, 6))
		f := dummyNear(s, s.P().At)
		for i := 0; i < 3; i++ {
			cast(t, s, i, f)
			step(s, 0.2)
		}
		dev := 0
		for i := range s.Actors {
			if a := &s.Actors[i]; a.U.Alive && a.Kind == KindDevice {
				dev++
			}
		}
		if dev < 3 {
			t.Fatalf("%d devices standing", dev)
		}
	})
	t.Run("warden pull and brace", func(t *testing.T) {
		s := arenaSim(t)
		kit(t, s, "WARDEN")
		f := s.arenaPosts[0].id
		standAt(s, oc(8, 6))
		at := s.Actors[f].At
		cast(t, s, 1, f)
		step(s, 0.2)
		if skill.Dist(s.Actors[f].At, s.P().At) >= skill.Dist(at, s.P().At) {
			t.Fatal("hook didn't drag the dummy in")
		}
		step(s, ArenaHome+2)
		if s.Actors[f].At != s.Actors[f].Post {
			t.Fatal("the dummy didn't walk back to its post")
		}
		// Next to the sparring dummy in the bulwark, Brace fills and goes off.
		sp := -1
		for i, ps := range s.arenaPosts {
			if ps.role == DummySparrer {
				sp = i
			}
		}
		spar := s.arenaPosts[sp]
		standAt(s, spar.at.Add(skill.HexDirs[3]))
		cast(t, s, 3, skill.NoEntity)
		hp := s.Actors[spar.id].U.HP
		went := false
		for k := 0; k < 60*30 && !went; k++ {
			s.Step(1.0 / 60)
			went = s.Actors[spar.id].U.HP < hp || !s.Actors[spar.id].U.Alive
		}
		if !went {
			t.Fatalf("Brace never burst (at %.0f%%)", 100*s.BraceShare())
		}
	})
	t.Run("berserker rage", func(t *testing.T) {
		s := arenaSim(t)
		kit(t, s, "BERSERKER")
		tank := -1
		for i, ps := range s.arenaPosts {
			if ps.role == DummyTank {
				tank = i
			}
		}
		standAt(s, s.arenaPosts[tank].at.Add(skill.HexDirs[3]))
		f := s.arenaPosts[tank].id
		for k := 0; k < 40 && s.RageStage() < 2; k++ {
			cast(t, s, 0, f)
			step(s, 0.4)
		}
		if s.RageStage() < 2 {
			t.Fatalf("rage stuck at %.0f%%", 100*s.RageShare())
		}
	})
	t.Run("mage vent nova", func(t *testing.T) {
		s := arenaSim(t)
		kit(t, s, "MAGE")
		standAt(s, oc(18, 5).Add(skill.HexDirs[0]).Add(skill.HexDirs[0]))
		s.stances()
		if !s.mage {
			t.Fatal("the Mage kit doesn't count as Mage")
		}
		f := dummyNear(s, s.P().At)
		hp := s.Actors[f].U.HP
		s.Rig.Heat = s.Rig.MaxHeat * 0.9
		s.Input.Vent = true
		s.Step(1.0 / 60)
		s.Input.Vent = false
		if s.Actors[f].U.HP >= hp && s.Actors[f].U.Alive {
			t.Fatal("venting hot made no nova")
		}
	})
	t.Run("rogue marks", func(t *testing.T) {
		s := arenaSim(t)
		kit(t, s, "ROGUE")
		f := s.arenaPosts[3].id // the tank: it won't die
		standAt(s, s.arenaPosts[3].at.Add(skill.HexDirs[3]).Add(skill.HexDirs[3]))
		cast(t, s, 0, f)
		step(s, 0.1)
		if s.Actors[f].Exposed == 0 {
			t.Fatal("a cloak hit didn't mark")
		}
		cast(t, s, 0, f)
		step(s, 0.1)
		cast(t, s, 2, skill.NoEntity) // vanish
		step(s, 0.1)
		n := s.Actors[f].Exposed
		cast(t, s, 0, f)
		step(s, 0.1)
		if s.Actors[f].Exposed != 0 || n < 2 {
			t.Fatalf("stealth hit didn't cash %d marks in (left %d)", n, s.Actors[f].Exposed)
		}
	})
	t.Run("drones", func(t *testing.T) {
		s := arenaSim(t)
		kit(t, s, "DRONES")
		standAt(s, oc(10, 10))
		for i := 0; i < 3; i++ {
			cast(t, s, i, skill.NoEntity)
			s.Step(1.0 / 60)
		}
		guard := false
		for i := range s.Actors {
			if a := &s.Actors[i]; a.U.Alive && a.Kind == KindDevice && a.Dev == skill.FormDrone && a.Rule == 2 {
				guard = true
			}
		}
		if n, _ := drones(s); n != 2 || !guard {
			t.Fatalf("%d drones out (an exotic guard among them: %v), want 2", n, guard)
		}
	})
}

// The dummies that do things do them: walkers walk, the sparring one
// swings back, the shooter shoots, the tank mends.
func TestArenaDummiesAct(t *testing.T) {
	s := arenaSim(t)
	post := func(r DummyRole) *arenaPost {
		for i := range s.arenaPosts {
			if s.arenaPosts[i].role == r {
				return &s.arenaPosts[i]
			}
		}
		t.Fatalf("no dummy of role %d", r)
		return nil
	}
	w := post(DummyWalker)
	from := s.Actors[w.id].At
	step(s, 3)
	if s.Actors[w.id].At == from {
		t.Fatal("the walker stood still")
	}
	// Beside the sparring dummy you get hit; across from the shooter too.
	for _, r := range []DummyRole{DummySparrer, DummyShooter} {
		ps := post(r)
		at := ps.at.Add(skill.HexDirs[3])
		if r == DummyShooter {
			at = ps.at.Add(skill.HexDirs[3]).Add(skill.HexDirs[3]).Add(skill.HexDirs[3])
		}
		standAt(s, at)
		p := s.P()
		p.U.HP = p.U.MaxHP
		step(s, 4)
		if p.U.HP >= p.U.MaxHP {
			t.Fatalf("dummy role %d never hit you", r)
		}
	}
	// The tank mends once left alone.
	tk := post(DummyTank)
	a := &s.Actors[tk.id]
	a.U.HP = a.U.MaxHP / 2
	step(s, ArenaMend+0.5)
	if a.U.HP != a.U.MaxHP {
		t.Fatal("the tank didn't mend")
	}
}

// The arena's locker never runs out.
func TestArenaLockerKeeps(t *testing.T) {
	s := arenaSim(t)
	n := len(s.Locker)
	for i, p := range s.Locker {
		if p.Kind == skill.KindEffect && p.Effect == skill.EffectDamage {
			if err := s.LockerIn(0, 2, i); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if len(s.Locker) < n {
		t.Fatalf("locker went from %d to %d", n, len(s.Locker))
	}
}

// Pads, benches, posts, start and stairs each have a tile of their own,
// on open ground.
func TestArenaLayoutClear(t *testing.T) {
	s := arenaSim(t)
	used := map[skill.Coord]string{s.Floor.Start: "start", s.Floor.Exit: "stairs"}
	put := func(c skill.Coord, what string) {
		if prev, ok := used[c]; ok {
			t.Errorf("%s and %s share %v", what, prev, c)
		}
		used[c] = what
		if c != s.Floor.Exit && s.Floor.At(c) != dungeon.Ground {
			t.Errorf("%s at %v isn't on open ground", what, c)
		}
	}
	for _, b := range s.Benches {
		put(b, "bench")
	}
	for _, p := range s.ArenaPads {
		put(p.At, "pad "+p.Name)
	}
	for _, ps := range s.arenaPosts {
		put(ps.at, "post")
		if ps.role == DummyWalker {
			put(ps.walk, "walk end")
		}
	}
}
