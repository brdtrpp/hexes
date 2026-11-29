package game

import (
	"fmt"
	"testing"

	"hexes/skill"
)

// partTwins is two arena runs set up alike: a wreck down, you hurt and
// running warm beside the pack.
func partTwins(t *testing.T) (*Sim, *Sim) {
	var out [2]*Sim
	for k := range out {
		s := arenaSim(t)
		killWith(s, s.arenaPosts[0].id, SchoolType(s.Reg, SchoolMage))
		standAt(s, oc(12, 8))
		p := s.P()
		p.U.HP = p.U.MaxHP / 2
		out[k] = s
	}
	return out[0], out[1]
}

// world is everything the actors are, to tell whether a cast changed it.
func world(s *Sim) string {
	return fmt.Sprint(len(s.Actors), s.Actors, s.Stance)
}

// Every effect, form and stance part in the arena's locker does
// something when cast: a run that casts it ends up unlike one that
// doesn't.
func TestArenaEveryPartDoesSomething(t *testing.T) {
	reg := NewVeteran(1).Reg
	pl := reg.MustID("plasma")
	for _, part := range ArenaParts(reg) {
		var parts map[int]skill.Part
		switch part.Kind {
		case skill.KindEffect:
			tgt := skill.NewTarget(skill.TargetNearest, 0, 1)
			switch part.Effect {
			case skill.EffectMend, skill.EffectPurge, skill.EffectShield, skill.EffectHaste, skill.EffectThorns:
				tgt = skill.NewTarget(skill.TargetSelf, 0, 0)
			}
			parts = map[int]skill.Part{0: skill.NewTrigger(skill.OnCast), 1: tgt, 2: part}
			if part.Effect == skill.EffectBlink || part.Effect == skill.EffectReanimate {
				// Alone they find their own way: away from the nearest
				// foe, the nearest wreck.
				parts = map[int]skill.Part{0: skill.NewTrigger(skill.OnCast), 1: part}
			}
		case skill.KindForm:
			parts = map[int]skill.Part{0: skill.NewTrigger(skill.OnCast), 1: part, 2: skill.NewDamage(pl, 20)}
		case skill.KindStance:
			parts = map[int]skill.Part{0: skill.NewTrigger(skill.OnCast), 1: part}
		default:
			continue
		}
		name := part.String() + " " + partKey(part)
		a, b := partTwins(t)
		h := exHex("Try", kitRing, false, parts)
		a.Load.Hexes[0], a.Load.Names[0] = h, "Try"
		if err := a.rebuildAll(-1); err != nil {
			t.Errorf("%s: won't build: %v", name, err)
			continue
		}
		b.Load.Hexes[0], b.Load.Names[0] = exHex("Try", kitRing, false, parts), "Try"
		if err := b.rebuildAll(-1); err != nil {
			t.Fatal(err)
		}
		heat := a.Rig.Heat
		cool(a)
		cool(b)
		a.Rig.Heat, b.Rig.Heat = 50, 50
		heat = a.Rig.Heat
		a.stances()
		if o := a.Disp.Cast(a.Player, 0, a.nearestFoe(a.P().At, NearestRange)); o != skill.Fired {
			t.Errorf("%s: %s", name, o)
			continue
		}
		if part.Kind == skill.KindEffect && part.Effect == skill.EffectPurge {
			if a.Rig.Heat >= heat {
				t.Errorf("%s: purged nothing", name)
			}
			continue
		}
		// Soon after: a shoved dummy walks back to its post.
		step(a, 0.6)
		step(b, 0.6)
		if world(a) == world(b) {
			t.Errorf("%s: casting it changed nothing", name)
		}
	}
}
