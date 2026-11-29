package game

import (
	"testing"

	"hexes/loot"
	"hexes/skill"
)

// eliteAt puts a grunt n steps from the player in direction d and makes it
// an elite with set.
func eliteAt(s *Sim, d, n int, set Affix) skill.EntityID {
	id := foeAt(s, d, n, 1000)
	s.Actors[id].U.MaxHP = 1000
	s.makeElite(id, set, SchoolType(s.Reg, SchoolMage))
	return id
}

func TestEliteFloorsRollAffixesByDepth(t *testing.T) {
	s := NewVeteran(3)
	seen := map[int]int{}
	for _, depth := range []int{6, 20, 34} {
		for deaths := 0; deaths < 12 && seen[depth] == 0; deaths++ {
			s.Deaths = deaths
			s.load(depth, 1)
			for i := range s.Actors {
				a := &s.Actors[i]
				if !a.Elite() {
					if a.U.Level > depth {
						t.Fatalf("depth %d: foe above the floor with no affixes", depth)
					}
					continue
				}
				seen[depth]++
				if a.U.Level != depth+1 {
					t.Fatalf("depth %d: elite at level %d", depth, a.U.Level)
				}
				if n := a.Affix.Count(); n != AffixCount(depth) {
					t.Fatalf("depth %d: elite with %d affixes (%s)", depth, n, a.Affix.Names())
				}
				if s.Blocks(a.Affix, a.Insul) == AllSchools {
					t.Fatalf("depth %d: %s blocks every school", depth, a.Affix.Names())
				}
				if a.Affix&Tethered != 0 && (a.Twin < 0 || !s.Actors[a.Twin].Elite() || s.Actors[a.Twin].Twin != skill.EntityID(i)) {
					t.Fatalf("depth %d: a Tethered elite without its twin", depth)
				}
			}
		}
		if seen[depth] == 0 {
			t.Fatalf("no elite turned up at depth %d", depth)
		}
	}
	// The same floor rolls the same elites again: nothing to save.
	s.Deaths = 0
	s.load(20, 1)
	var first []Affix
	for i := range s.Actors {
		first = append(first, s.Actors[i].Affix)
	}
	s.load(20, 1)
	for i := range s.Actors {
		if i < len(first) && s.Actors[i].Affix != first[i] {
			t.Fatalf("floor 20 rolled actor %d as %s, then %s", i, first[i].Names(), s.Actors[i].Affix.Names())
		}
	}
}

func TestRollNeverBlocksEverySchool(t *testing.T) {
	s := NewVeteran(1)
	counts := map[Affix]int{}
	for k := 0; k < 4000; k++ {
		r := loot.NewRNG(uint64(k) * 7919)
		set, insul := s.RollAffixes(&r, EliteThree)
		if set.Count() != 3 {
			t.Fatalf("deep roll gave %s", set.Names())
		}
		if s.Blocks(set, insul) == AllSchools {
			t.Fatalf("%s blocks every school", set.Names())
		}
		set.Each(func(b Affix) { counts[b]++ })
	}
	if len(counts) != NumAffixes {
		t.Fatalf("only %d affixes ever rolled", len(counts))
	}
	for k := 1; k < EliteTwo; k++ {
		if AffixCount(k) != 1 {
			t.Fatalf("depth %d brings %d affixes", k, AffixCount(k))
		}
	}
	if AffixCount(EliteTwo) != 2 || AffixCount(EliteThree) != 3 {
		t.Fatal("affix counts by depth")
	}
	// Every affix is answered by at least two schools.
	for i := 0; i < NumAffixes; i++ {
		b := Affix(1 << i)
		n := 0
		ans := s.Answers(b, SchoolType(s.Reg, SchoolMage))
		for sc := School(0); sc < NumSchools; sc++ {
			if ans.Has(sc) {
				n++
			}
		}
		if n < 2 {
			t.Fatalf("%s is answered by %d schools", b.Name(), n)
		}
	}
}

func TestAnchoredDoesntBudge(t *testing.T) {
	s := classSim(t, "Warden")
	f := eliteAt(s, 0, 2, Anchored)
	at := s.Actors[f].At
	if r := s.Push(f, s.Player, 3); r != skill.TerrainFloor || s.Actors[f].At != at {
		t.Fatalf("anchored foe pushed to %v (%v)", s.Actors[f].At, r)
	}
	s.pull(f)
	if s.Actors[f].At != at {
		t.Fatal("anchored foe pulled")
	}
	w := foeAt(s, 3, 2, 1000)
	s.Actors[w].Weak = Anchored
	from := s.Actors[w].At
	s.Push(w, s.Player, 2)
	if d := skill.Dist(from, s.Actors[w].At); d != 1 {
		t.Fatalf("weak anchor pushed %d hexes, want 1", d)
	}
}

func TestInsulatedShrugsOffItsType(t *testing.T) {
	s := classSim(t, "Berserker")
	f := eliteAt(s, 0, 2, Insulated)
	u := &s.Actors[f].U
	plasma, cryo := SchoolType(s.Reg, SchoolMage), SchoolType(s.Reg, SchoolEngineer)
	if d, _ := s.Rules.Resolve(u, 50, plasma, 1, false); d != 0 {
		t.Fatalf("insulated took %v plasma", d)
	}
	if d, _ := s.Rules.Resolve(u, 50, cryo, 1, false); d <= 0 {
		t.Fatal("insulated shrugged off cryo too")
	}
	if s.Blocks(Insulated, plasma) != SchoolMage.Bit() || s.Answers(Insulated, plasma).Has(SchoolMage) {
		t.Fatal("insulated against plasma should block and not be answered by the Mage")
	}
}

func TestFeedbackHeatsYou(t *testing.T) {
	s := classSim(t, "Berserker")
	f := eliteAt(s, 0, 2, Feedback)
	cool(s)
	s.Hit(s.Player, f, 10, SchoolType(s.Reg, SchoolMage), false)
	if s.Rig.Heat != FeedbackHeat {
		t.Fatalf("heat %v after a hit on feedback, want %v", s.Rig.Heat, float32(FeedbackHeat))
	}
	g := foeAt(s, 3, 2, 1000)
	s.Hit(s.Player, g, 10, SchoolType(s.Reg, SchoolMage), false)
	if s.Rig.Heat != FeedbackHeat {
		t.Fatal("a plain foe heated you")
	}
}

func TestSiphonDrainsPower(t *testing.T) {
	s := classSim(t, "Berserker")
	f := eliteAt(s, 0, 3, Siphon)
	cool(s)
	full := s.Rig.Power
	s.elites(0.5)
	if s.Rig.Power != full-SiphonRate*0.5 || !s.Siphoning(int(f)) {
		t.Fatalf("power %v after half a second of siphon from %v", s.Rig.Power, full)
	}
	s.Actors[f].At = s.Actors[f].At.Add(skill.HexDirs[0]) // out of reach
	cool(s)
	s.elites(0.5)
	if s.Rig.Power != full {
		t.Fatal("siphon reached past its range")
	}
}

func TestCommanderCoversItsPack(t *testing.T) {
	s := classSim(t, "Berserker")
	c := eliteAt(s, 0, 3, Commander)
	m := foeAt(s, 1, 3, 1000)
	far := foeAt(s, 3, 4, 1000)
	for _, id := range []skill.EntityID{c, m, far} {
		s.Actors[id].Squad = 5
	}
	s.elites(1.0 / 60)
	if s.Actors[m].U.Cover != CommandCover || s.Actors[far].U.Cover != 0 || s.Actors[c].U.Cover != 0 {
		t.Fatalf("cover: near %v far %v commander %v", s.Actors[m].U.Cover, s.Actors[far].U.Cover, s.Actors[c].U.Cover)
	}
	if d, _ := s.Rules.Resolve(&s.Actors[m].U, 40, 1, 1, false); d != 20 {
		t.Fatalf("covered packmate took %v of 40", d)
	}
	// Its call wakes foes of any pack nearby.
	s.Actors[c].Awake = false
	o := foeAt(s, 0, 9, 1000) // six past the commander, out of a plain call
	s.Actors[o].Awake, s.Actors[o].Squad = false, 9
	s.wake(c, true)
	if !s.Actors[o].Awake {
		t.Fatal("commander's call didn't carry")
	}
}

func TestSentinelSeesThroughTheCloak(t *testing.T) {
	s := classSim(t, "Rogue")
	s.refreshField()
	var open []int // directions with reachable ground four steps out
	for d := 0; d < 6; d++ {
		c := s.P().At
		for k := 0; k < 4; k++ {
			c = c.Add(skill.HexDirs[d])
		}
		if s.Floor.In(c) && s.dist[s.Floor.Index(c)] > 0 && !s.occupied(c) {
			open = append(open, d)
		}
	}
	if len(open) < 2 {
		t.Skip("no room round the start")
	}
	f := eliteAt(s, open[0], 4, Sentinel)
	g := foeAt(s, open[1], 4, 1000)
	before, gb := skill.Dist(s.Actors[f].At, s.P().At), s.Actors[g].At
	for k := 0; k < 90; k++ {
		s.P().U.Stealth = 5
		s.Step(1.0 / 60)
	}
	if skill.Dist(s.Actors[f].At, s.P().At) >= before {
		t.Fatal("sentinel lost you in your cloak")
	}
	if s.Actors[g].At != gb {
		t.Fatal("a plain foe saw through the cloak")
	}
	// No back to hit, and no bonus out of stealth.
	a := &s.Actors[f]
	a.Facing = dirTo(a.At, s.P().At)
	behind := a.At.Add(skill.HexDirs[(a.Facing+3)%6])
	standAt(s, behind)
	if s.Behind(s.Player, f) {
		t.Fatal("hit a sentinel from behind")
	}
	if !a.U.Watchful {
		t.Fatal("sentinel isn't watchful")
	}
}

func TestScavengerEatsAndDeniesRaises(t *testing.T) {
	s := classSim(t, "Necromancer")
	f := eliteAt(s, 0, 3, Scavenger)
	b := foeAt(s, 0, 2, 100)
	killWith(s, b, SchoolType(s.Reg, SchoolMage))
	if s.Reanimate(b, s.Player, skill.ReanimateBase) {
		t.Fatal("a body beside a scavenger got up")
	}
	a := &s.Actors[f]
	a.U.HP = a.U.MaxHP / 2
	s.elites(1.0 / 60)
	if !s.Actors[b].Used || a.U.HP != a.U.MaxHP*(0.5+ScavengeHeal) {
		t.Fatalf("scavenger at %v of %v, body used %v", a.U.HP, a.U.MaxHP, s.Actors[b].Used)
	}
}

func TestJammerDarkensDevices(t *testing.T) {
	s := classSim(t, "Berserker")
	f := eliteAt(s, 0, 3, Jammer)
	at := s.Actors[f].At
	if !s.jammed(at.Add(skill.HexDirs[1]), 0) {
		t.Fatal("device beside a jammer runs")
	}
	far := at
	for k := 0; k < JamReach+1; k++ {
		far = far.Add(skill.HexDirs[3])
	}
	if s.jammed(far, 0) {
		t.Fatal("jammer reached too far")
	}
	if s.jammed(at, 1) {
		t.Fatal("jammer darkens its own side")
	}
}

func TestSplitterBreaksIntoSkitters(t *testing.T) {
	s := classSim(t, "Berserker")
	f := eliteAt(s, 0, 3, Splitter)
	n := len(s.Actors)
	killWith(s, f, SchoolType(s.Reg, SchoolMage))
	s.Step(1.0 / 60)
	got := 0
	for i := n; i < len(s.Actors); i++ {
		if a := &s.Actors[i]; a.Kind == KindSkitter && a.U.Alive && a.Brood {
			got++
		}
	}
	if got != SplitInto {
		t.Fatalf("splitter broke into %d skitters", got)
	}
}

func TestTetheredTwinGetsUp(t *testing.T) {
	s := classSim(t, "Berserker")
	f := eliteAt(s, 0, 3, Tethered)
	tw := s.twin(f)
	if tw == skill.NoEntity {
		t.Fatal("no twin")
	}
	kills := s.Kills
	killWith(s, f, SchoolType(s.Reg, SchoolMage))
	if s.Kills != kills || s.Actors[f].Revive == 0 {
		t.Fatal("a twin killed alone counted as a kill")
	}
	step(s, TetherBack+0.2)
	if a := &s.Actors[f]; !a.U.Alive || a.U.HP != a.U.MaxHP*TetherHull {
		t.Fatalf("twin didn't get up: alive %v hp %v", a.U.Alive, a.U.HP)
	}
	killWith(s, f, SchoolType(s.Reg, SchoolMage))
	killWith(s, tw, SchoolType(s.Reg, SchoolMage))
	step(s, TetherBack+0.2)
	if s.Actors[f].U.Alive || s.Actors[tw].U.Alive || s.Kills != kills+2 {
		t.Fatalf("both down together: alive %v %v, kills %d", s.Actors[f].U.Alive, s.Actors[tw].U.Alive, s.Kills-kills)
	}
}

func TestOverclockedRunsHot(t *testing.T) {
	s := classSim(t, "Berserker")
	a := &s.Actors[eliteAt(s, 0, 3, Overclocked)]
	if a.pace() != 1 {
		t.Fatal("overclocked at full hull")
	}
	a.U.HP = a.U.MaxHP * 0.4
	if a.pace() != OverclockPace {
		t.Fatalf("pace %v below half", a.pace())
	}
}

func TestWardedTakesStatusesNotHits(t *testing.T) {
	s := classSim(t, "Berserker")
	f := eliteAt(s, 0, 3, Warded)
	u := &s.Actors[f].U
	ward := u.Ward
	if ward != WardShare*u.MaxHP {
		t.Fatalf("ward %v", ward)
	}
	if d, _ := s.Rules.Resolve(u, 100, 1, 1, false); d != 100*skill.WardPass || u.Ward != ward {
		t.Fatalf("direct hit through ward %v, ward %v", d, u.Ward)
	}
	if d, _ := s.Rules.ResolveTick(u, 10, 2, 1); d != 0 || u.Ward != ward-10*skill.WardWear {
		t.Fatalf("tick on ward dealt %v, ward %v", d, u.Ward)
	}
	before := u.Ward
	s.Statused(s.Player, f, 1)
	if u.Ward != before-WardStrip*s.Actors[f].WardMax {
		t.Fatalf("status left ward %v", u.Ward)
	}
}

func TestPackmatesCarryAWeakCopy(t *testing.T) {
	s := classSim(t, "Berserker")
	e := eliteAt(s, 0, 3, Commander|Feedback)
	m := foeAt(s, 1, 3, 1000)
	s.Actors[e].Squad, s.Actors[m].Squad = 4, 4
	s.packCopies()
	if s.Actors[m].Weak != Feedback || s.Actors[m].Elite() {
		t.Fatalf("packmate carries %s", s.Actors[m].Weak.Names())
	}
	cool(s)
	s.Hit(s.Player, m, 10, SchoolType(s.Reg, SchoolMage), false)
	if s.Rig.Heat != FeedbackHeat*WeakShare {
		t.Fatalf("weak feedback put %v heat on", s.Rig.Heat)
	}
	s.formSquads()
	if s.leaderOf(&s.Actors[m]) != e {
		t.Fatal("the elite doesn't lead its pack")
	}
}

func TestKeyedDropsLeanToAnswers(t *testing.T) {
	s := classSim(t, "Berserker")
	a := &s.Actors[eliteAt(s, 0, 3, Anchored)]
	keyed, status := 0, 0
	for k := 0; k < 1000; k++ {
		r := loot.NewRNG(uint64(k)*31 + 7)
		open, ok := s.keyed(&r, a, AllSchools)
		if open != AllSchools {
			keyed++
			if open.Has(SchoolWarden) {
				t.Fatal("anchored drop leaned to the Warden")
			}
		}
		if ok != nil {
			status++
			st := skill.Part{Kind: skill.KindEffect, Effect: skill.EffectStatus}
			if !ok(st) || ok(skill.Part{Kind: skill.KindEffect, Effect: skill.EffectDamage}) {
				t.Fatal("anchored key should keep to status parts")
			}
		}
	}
	if keyed < 600 || keyed > 800 || status != keyed {
		t.Fatalf("keyed %d of 1000, status %d", keyed, status)
	}
	plain := &s.Actors[foeAt(s, 3, 3, 10)]
	r := loot.NewRNG(1)
	if open, ok := s.keyed(&r, plain, AllSchools); open != AllSchools || ok != nil {
		t.Fatal("a plain foe's drop was keyed")
	}
}

func TestEliteCardAndPlate(t *testing.T) {
	s := classSim(t, "Berserker")
	f := eliteAt(s, 0, 3, Anchored|Feedback)
	if p := s.Plate(int(f)); p != "ANCHORED FEEDBACK GRUNT" {
		t.Fatalf("plate %q", p)
	}
	sh := s.EliteSheet(int(f))
	if sh.Name != s.Plate(int(f)) || len(sh.Lines) < 4 {
		t.Fatalf("card %+v", sh)
	}
}

func TestArenaElitePads(t *testing.T) {
	s := arenaSim(t)
	var elite, mix ArenaPad
	for _, pad := range s.ArenaPads {
		switch pad.Kit {
		case PadElite:
			elite = pad
		case PadMix:
			mix = pad
		}
	}
	if elite.Name == "" || mix.Name == "" {
		t.Fatal("no elite pads")
	}
	for k := 0; k < NumAffixes; k++ {
		standAt(s, elite.At)
		s.arenaTick(1.0 / 60)
		want := Affix(1 << k)
		if s.ArenaElite != want {
			t.Fatalf("pad %d stood up %s", k, s.ArenaElite.Names())
		}
		elites, foes := 0, 0
		for i := range s.Actors {
			a := &s.Actors[i]
			if !a.U.Alive || !a.ArenaFoe {
				continue
			}
			foes++
			if a.Elite() {
				elites++
				if a.Affix != want {
					t.Fatalf("pad %d: elite with %s", k, a.Affix.Names())
				}
			}
		}
		wantElites := 1
		if want == Tethered {
			wantElites = 2
		}
		if elites != wantElites || foes != wantElites+2 {
			t.Fatalf("%s: %d elites in %d foes", want.Name(), elites, foes)
		}
		step(s, 0.2)
	}
	standAt(s, mix.At)
	s.arenaTick(1.0 / 60)
	if s.ArenaElite.Count() != 3 {
		t.Fatalf("mix stood up %s", s.ArenaElite.Names())
	}
	s.ResetArena()
	for i := range s.Actors {
		if a := &s.Actors[i]; a.U.Alive && (a.ArenaFoe || a.Elite()) {
			t.Fatal("reset left an elite standing")
		}
	}
}
