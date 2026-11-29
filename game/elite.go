package game

import (
	"strconv"
	"strings"

	"hexes/dungeon"
	"hexes/loot"
	"hexes/skill"
)

// Elites. A foe the floor rolled as an elite stands one level above the
// others and carries affixes: one from depth EliteOne, two from
// EliteTwo, three from EliteThree. Each affix shuts down one habit and
// is beaten by at least two schools, so the answer is never more damage:
// it's bringing something else. No set ever blocks every school's
// signature action (the roller checks against all six). The elite leads
// its pack, and its packmates carry a weak copy of one of its affixes.
// Its name plate reads the affixes on sight, and its drops lean toward
// the schools and parts that answer them (keyed drops).
//
// Affixes live on the actor, rolled from the floor's seed when the floor
// is entered, so nothing new goes in the save: a floor read back rolls
// the same elites again.

// Affix is an elite's affixes, one bit each.
type Affix uint16

const (
	Anchored Affix = 1 << iota
	Insulated
	Feedback
	Siphon
	Commander
	Sentinel
	Scavenger
	Jammer
	Splitter
	Tethered
	Overclocked
	Warded
)

// NumAffixes is how many affixes there are.
const NumAffixes = 12

// Elite tuning. Placeholder balance like the rest.
const (
	EliteOne, EliteTwo, EliteThree = 4, 15, 30 // depths that bring one, two, three affixes

	WeakShare     = 0.5 // a packmate's copy, share of the elite's
	KeyChance     = 0.7 // an elite's drop leans to an answer this often
	CommandReach  = 3   // hexes a Commander covers its packmates within
	CommandCover  = 0.5 // share of each hit a covered packmate takes
	CommandCall   = 8   // hexes a Commander's call carries, any pack
	FeedbackHeat  = 2   // Heat on you per hit you land on a Feedback foe
	SiphonRate    = 6   // Power a second a Siphon drains
	SiphonReach   = 3   // hexes it drains you from
	ScavengeReach = 2   // hexes a Scavenger eats a body from
	ScavengeHeal  = 0.2 // share of its hull a body gives back
	ScavengeEvery = 2.5 // seconds between meals
	JamReach      = 4   // hexes a Jammer darkens devices and drones within
	SplitInto     = 3   // skitters a Splitter dies into
	TetherBack    = 3   // seconds before a twin killed alone gets up
	TetherHull    = 0.5 // share of its hull it gets up with
	OverclockPace = 1.4 // speed and attack rate below half hull
	WardShare     = 0.6 // a Warded foe's ward, share of its hull
	WardStrip     = 0.2 // share of the full ward a status landing cracks off
	EliteRoom     = 24  // spare actor slots the arena keeps for elites
)

type affixInfo struct {
	name, does, beats string
	answers           SchoolSet // schools whose kits beat it
	blocks            School    // the signature it shuts down, or NumSchools
	copies            bool      // a packmate can carry a weak copy
	weak              string    // what the weak copy does
}

func schools(ss ...School) SchoolSet {
	var out SchoolSet
	for _, s := range ss {
		out |= s.Bit()
	}
	return out
}

var affixes = [NumAffixes]affixInfo{
	{"ANCHORED", "can't be pushed, pulled or slammed", "statuses, damage over time, minions",
		schools(SchoolMage, SchoolEngineer, SchoolBerserker, SchoolNecro), SchoolWarden, true,
		"pushes carry it one hex less"},
	{"INSULATED", "shrugs off one damage type, shown by its ring's colour", "any second type, walls and pits",
		AllSchools, NumSchools, true, "takes half from that type"},
	{"FEEDBACK", "every hit you land on it puts 2 Heat on you", "slow big hits, damage over time, minions, devices",
		schools(SchoolBerserker, SchoolNecro, SchoolEngineer), NumSchools, true, "1 Heat a hit"},
	{"SIPHON", "drains 6 Power a second from you within 3 hexes", "range, devices, banked charges",
		schools(SchoolEngineer, SchoolMage), NumSchools, true, "2 Power a second, within 2"},
	{"COMMANDER", "packmates within 3 take half damage; its call wakes the whole room", "focus fire, backstabs, chains",
		schools(SchoolRogue, SchoolMage, SchoolEngineer), NumSchools, false, ""},
	{"SENTINEL", "sees through your cloak and can't be hit from behind", "marks, devices, pulls",
		schools(SchoolNecro, SchoolEngineer, SchoolWarden), SchoolRogue, true, "can't be hit from behind"},
	{"SCAVENGER", "eats a body within 2 to heal a fifth, and no body near it gets up", "kill it first, freeze it, push it off",
		schools(SchoolEngineer, SchoolWarden, SchoolRogue), SchoolNecro, true, "heals a tenth a meal"},
	{"JAMMER", "your devices and drones within 4 go dark", "your own hexes, minions",
		AllSchools &^ SchoolEngineer.Bit(), SchoolEngineer, true, "within 2"},
	{"SPLITTER", "dies into three skitters", "areas, chains, on-kill hexes",
		schools(SchoolMage, SchoolBerserker, SchoolNecro), NumSchools, true, "dies into one skitter"},
	{"TETHERED", "comes with a twin; one killed alone gets up in 3 s", "chains, gates, on-kill hexes",
		schools(SchoolMage, SchoolEngineer, SchoolNecro), NumSchools, false, ""},
	{"OVERCLOCKED", "40% faster below half hull", "stuns, freezes, a burst at the line",
		schools(SchoolEngineer, SchoolWarden, SchoolRogue), NumSchools, true, "20% faster"},
	{"WARDED", "a ward only damage over time wears down; hits get a quarter through", "burn, chill, toxin, marks",
		schools(SchoolMage, SchoolEngineer, SchoolBerserker, SchoolNecro), NumSchools, true, "half the ward"},
}

// index is the affix's place in the table; x must be one bit.
func (x Affix) index() int {
	for i := 0; i < NumAffixes; i++ {
		if x == 1<<i {
			return i
		}
	}
	return -1
}

// Name is the affix's name, "ANCHORED".
func (x Affix) Name() string {
	if i := x.index(); i >= 0 {
		return affixes[i].name
	}
	return ""
}

// Each calls fn for every affix in the set, in table order.
func (x Affix) Each(fn func(Affix)) {
	for i := 0; i < NumAffixes; i++ {
		if b := Affix(1 << i); x&b != 0 {
			fn(b)
		}
	}
}

// Count is how many affixes the set holds.
func (x Affix) Count() int {
	n := 0
	x.Each(func(Affix) { n++ })
	return n
}

// Names is the set's names, space between, "ANCHORED FEEDBACK".
func (x Affix) Names() string {
	var out []string
	x.Each(func(b Affix) { out = append(out, b.Name()) })
	return strings.Join(out, " ")
}

// AffixCount is how many affixes an elite carries at depth.
func AffixCount(depth int) int {
	switch {
	case depth >= EliteThree:
		return 3
	case depth >= EliteTwo:
		return 2
	}
	return 1
}

// Blocks is the schools whose signature actions the set shuts down. An
// Insulated set shuts down the school of the type it shrugs off.
func (s *Sim) Blocks(set Affix, insul skill.TypeID) SchoolSet {
	var out SchoolSet
	set.Each(func(b Affix) {
		if b == Insulated {
			if sc := TypeSchool(s.Reg, insul); sc < NumSchools {
				out |= sc.Bit()
			}
			return
		}
		if sc := affixes[b.index()].blocks; sc < NumSchools {
			out |= sc.Bit()
		}
	})
	return out
}

// Answers is the schools that answer every affix in the set, or, when no
// school answers them all, those that answer any.
func (s *Sim) Answers(set Affix, insul skill.TypeID) SchoolSet {
	all, any := AllSchools, SchoolSet(0)
	set.Each(func(b Affix) {
		ans := affixes[b.index()].answers
		if b == Insulated {
			if sc := TypeSchool(s.Reg, insul); sc < NumSchools {
				ans &^= sc.Bit()
			}
		}
		all &= ans
		any |= ans
	})
	if all != 0 {
		return all
	}
	return any
}

// RollAffixes rolls an elite's affixes at depth from r: AffixCount of
// them, all different, and never a set that blocks every school's
// signature. insul is the type an Insulated elite shrugs off.
func (s *Sim) RollAffixes(r *loot.RNG, depth int) (set Affix, insul skill.TypeID) {
	n := AffixCount(depth)
	for try := 0; try < 64; try++ {
		set = 0
		for set.Count() < n {
			set |= 1 << r.Intn(NumAffixes)
		}
		insul = SchoolType(s.Reg, School(r.Intn(int(NumSchools))))
		if s.Blocks(set, insul) != AllSchools {
			return set, insul
		}
	}
	return Anchored, insul // never reached: three affixes block three schools at most
}

// eliteSeed seeds spawn k's affixes on floor f.
func eliteSeed(f *dungeon.Floor, k int) uint64 { return loot.Seed(f.Seed^0xe117e5, k) }

// Elite reports whether a is an elite.
func (a *Actor) Elite() bool { return a.Affix != 0 }

// share is how much of affix x a carries: 1 for an elite's own, WeakShare
// for a packmate's copy, 0 for none.
func (a *Actor) share(x Affix) float32 {
	switch {
	case a.Affix&x != 0:
		return 1
	case a.Weak&x != 0:
		return WeakShare
	}
	return 0
}

// makeElite gives foe id its affixes.
func (s *Sim) makeElite(id skill.EntityID, set Affix, insul skill.TypeID) {
	a := &s.Actors[id]
	a.Affix, a.Insul = set, insul
	s.armAffixes(a)
}

// armAffixes puts the hit-maths side of a's affixes (its own and its
// weak copy) on its unit.
func (s *Sim) armAffixes(a *Actor) {
	u := &a.U
	u.Ignore, u.IgnoreFrac = a.Insul, a.share(Insulated)
	u.Watchful = a.Affix&Sentinel != 0
	a.WardMax = WardShare * a.share(Warded) * u.MaxHP
	u.Ward = a.WardMax
}

// eliteFloor gives the floor's elites their affixes (spawn k is actor
// first+k) and their twins.
func (s *Sim) eliteFloor(f *dungeon.Floor, first int) {
	var twins []skill.EntityID
	for k, sp := range f.Spawns {
		if !sp.Elite {
			continue
		}
		id := skill.EntityID(first + k)
		r := loot.NewRNG(eliteSeed(f, k))
		set, insul := s.RollAffixes(&r, f.Depth)
		s.makeElite(id, set, insul)
		if set&Tethered != 0 {
			twins = append(twins, id)
		}
	}
	for _, id := range twins {
		s.twin(id)
	}
}

// twin stands a Tethered elite's twin next to it: same kind, level and
// affixes. With no room beside it the elite goes untethered.
func (s *Sim) twin(id skill.EntityID) skill.EntityID {
	a := &s.Actors[id]
	spots := s.openAround(a.At, 1)
	if len(spots) == 0 {
		a.Affix &^= Tethered
		return skill.NoEntity
	}
	var tw skill.EntityID
	if s.Arena {
		if tw = s.spawnArena(a.Kind, spots[0], a.U.Level, a.Squad); tw == skill.NoEntity {
			a.Affix &^= Tethered
			return skill.NoEntity
		}
	} else {
		tw = s.spawn(a.Kind, a.U.Team, spots[0], a.U.Level, a.U.MaxHP)
	}
	a = &s.Actors[id] // spawn may have moved the slice
	b := &s.Actors[tw]
	b.Facing, b.Squad, b.Awake = a.Facing, a.Squad, a.Awake
	b.Affix, b.Insul = a.Affix, a.Insul
	s.armAffixes(b)
	a.Twin, b.Twin = tw, id
	return tw
}

// packCopies gives each elite's packmates a weak copy of its first
// affix that copies.
func (s *Sim) packCopies() {
	for i := range s.Actors {
		a := &s.Actors[i]
		if !a.Elite() || a.Squad == 0 || !a.U.Alive {
			continue
		}
		var weak Affix
		a.Affix.Each(func(b Affix) {
			if weak == 0 && affixes[b.index()].copies {
				weak = b
			}
		})
		if weak == 0 {
			continue
		}
		for j := range s.Actors {
			b := &s.Actors[j]
			if j == i || b.Elite() || b.Squad != a.Squad || !b.U.Alive || b.extra() || b.Kind == KindPlayer {
				continue
			}
			b.Weak = weak
			if weak == Insulated {
				b.Insul = a.Insul
			}
			s.armAffixes(b)
		}
	}
}

// elites runs every affix that works over time, for a frame: the
// Commander's cover, the Siphon's drain, the Scavenger's meals and the
// Tethered twin getting up.
func (s *Sim) elites(dt float32) {
	p := s.P()
	for i := range s.Actors {
		s.Actors[i].U.Cover = 0
	}
	for i := range s.Actors {
		a := &s.Actors[i]
		if a.Revive > 0 {
			s.tetherTick(skill.EntityID(i), dt)
			continue
		}
		if !a.U.Alive || a.Affix|a.Weak == 0 || a.extra() {
			continue
		}
		a.EatCD = max(0, a.EatCD-dt)
		if a.Affix&Commander != 0 {
			for j := range s.Actors {
				b := &s.Actors[j]
				if j != i && b.U.Alive && b.Squad == a.Squad && a.Squad != 0 && b.U.Team == a.U.Team &&
					!b.extra() && skill.Dist(a.At, b.At) <= CommandReach {
					b.U.Cover = CommandCover
				}
			}
		}
		if k := a.share(Siphon); k > 0 && p.U.Alive && a.Awake && skill.Dist(a.At, p.At) <= s.siphonReach(k) {
			s.Rig.Power = max(0, s.Rig.Power-SiphonRate*k*dt)
		}
		if k := a.share(Scavenger); k > 0 && a.Awake && a.EatCD == 0 && a.U.HP < a.U.MaxHP {
			s.scavenge(skill.EntityID(i), k)
		}
	}
}

func (s *Sim) siphonReach(k float32) int {
	if k < 1 {
		return SiphonReach - 1
	}
	return SiphonReach
}

// Siphoning reports whether foe id is draining you now, for the screen.
func (s *Sim) Siphoning(id int) bool {
	a := &s.Actors[id]
	k := a.share(Siphon)
	p := s.P()
	return k > 0 && a.U.Alive && a.Awake && p.U.Alive && skill.Dist(a.At, p.At) <= s.siphonReach(k)
}

// scavenge has foe id eat the nearest body within ScavengeReach.
func (s *Sim) scavenge(id skill.EntityID, k float32) {
	a := &s.Actors[id]
	best, bestD := -1, ScavengeReach+1
	for j := range s.Actors {
		if !s.wreck(j) {
			continue
		}
		if d := skill.Dist(a.At, s.Actors[j].At); d < bestD {
			best, bestD = j, d
		}
	}
	if best < 0 {
		return
	}
	b := &s.Actors[best]
	b.Used = true
	s.addFX(FX{Kind: FXWreck, At: b.At, Slot: int(b.Kind), Life: 0.6})
	healed := min(a.U.MaxHP-a.U.HP, ScavengeHeal*k*a.U.MaxHP)
	a.U.HP += healed
	s.addFX(FX{Kind: FXMend, At: a.At, Value: healed, Mag: magOf(healed, a.U.MaxHP), Life: 0.9})
	a.EatCD = ScavengeEvery
}

// scavenged reports whether a live Scavenger stands within reach of c,
// which keeps any body there from getting up.
func (s *Sim) scavenged(c skill.Coord) bool {
	for i := range s.Actors {
		a := &s.Actors[i]
		if a.U.Alive && a.share(Scavenger) > 0 && !a.extra() && skill.Dist(a.At, c) <= ScavengeReach {
			return true
		}
	}
	return false
}

// jammed reports whether a live Jammer darkens a device at c.
func (s *Sim) jammed(c skill.Coord, team uint8) bool {
	for i := range s.Actors {
		a := &s.Actors[i]
		k := a.share(Jammer)
		if k == 0 || !a.U.Alive || a.extra() || a.U.Team == team {
			continue
		}
		reach := JamReach
		if k < 1 {
			reach = JamReach - 2
		}
		if skill.Dist(a.At, c) <= reach {
			return true
		}
	}
	return false
}

// anchored is how far a push of hexes carries foe a.
func anchored(a *Actor, hexes int) int {
	switch k := a.share(Anchored); {
	case k >= 1:
		return 0
	case k > 0:
		return max(0, hexes-1)
	}
	return hexes
}

// feedback puts Heat on you for a hit you landed on foe id.
func (s *Sim) feedback(id skill.EntityID) {
	if k := s.Actors[id].share(Feedback); k > 0 {
		s.Rig.AddHeat(FeedbackHeat * k)
	}
}

// pace is how much faster foe a goes now: an Overclocked foe below half
// hull runs hot.
func (a *Actor) pace() float32 {
	k := a.share(Overclocked)
	if k == 0 || a.U.HP >= a.U.MaxHP/2 {
		return 1
	}
	return 1 + (OverclockPace-1)*k
}

// Overclocking reports whether a runs hot now, for the screen.
func (a *Actor) Overclocking() bool { return a.pace() > 1 }

// guarded reports whether foe a can't be hit from behind.
func (a *Actor) guarded() bool { return a.share(Sentinel) > 0 }

// held reports whether foe id's death waits on its twin: a Tethered foe
// killed while its twin stands gets up again unless the twin follows.
func (s *Sim) held(id skill.EntityID) bool {
	a := &s.Actors[id]
	if a.Affix&Tethered == 0 || a.Fell || int(a.Twin) >= len(s.Actors) || a.Twin < 0 {
		return false
	}
	if !s.Actors[a.Twin].U.Alive {
		return false
	}
	a.Revive = TetherBack
	return true
}

// tetherTick runs a held twin's death for a frame: it gets up once the
// time's out, unless its twin fell meanwhile or its body went.
func (s *Sim) tetherTick(id skill.EntityID, dt float32) {
	a := &s.Actors[id]
	tw := &s.Actors[a.Twin]
	if !tw.U.Alive || a.Fell || a.Used {
		a.Revive = 0
		s.payOut(id)
		return
	}
	if a.Revive -= dt; a.Revive > 0 {
		return
	}
	a.Revive = 0
	at := a.At
	if s.occupied(at) {
		spots := s.openAround(at, 1)
		if len(spots) == 0 {
			s.payOut(id) // nowhere to stand
			return
		}
		at = spots[0]
	}
	a.At, a.From, a.MoveT = at, at, 1
	a.U.Alive, a.U.HP, a.DeadFor = true, a.U.MaxHP*TetherHull, 0
	a.U.Dots = [skill.MaxDots]skill.Dot{}
	a.U.StunLeft, a.U.SlowLeft, a.U.Frozen, a.U.Chill = 0, 0, false, 0
	a.Exposed, a.ExposedT = 0, 0
	s.occ[s.Floor.Index(at)] = id
	s.addFX(FX{Kind: FXRaise, At: at, Slot: int(a.Kind), Life: 0.7})
}

// brood is a skitter waiting to break out of a Splitter.
type brood struct {
	at    skill.Coord
	level int
	squad uint8
}

// split queues the skitters a Splitter breaks into. They come out at the
// end of the frame (hatch), so no hit in flight sees the actors move.
func (s *Sim) split(id skill.EntityID) {
	a := &s.Actors[id]
	k := a.share(Splitter)
	if k == 0 || a.Fell {
		return
	}
	n := SplitInto
	if k < 1 {
		n = 1
	}
	lvl := a.U.Level
	if a.Elite() {
		lvl -= dungeon.EliteLevels
	}
	for i := 0; i < n; i++ {
		s.broods = append(s.broods, brood{at: a.At, level: max(1, lvl), squad: a.Squad})
	}
}

// hatch lets the queued skitters out next to where their Splitter fell.
func (s *Sim) hatch() {
	for _, b := range s.broods {
		spots := s.openAround(b.at, 1)
		if len(spots) == 0 {
			continue
		}
		var id skill.EntityID
		if s.Arena {
			if id = s.spawnArena(KindSkitter, spots[0], b.level, b.squad); id == skill.NoEntity {
				continue
			}
		} else {
			id = s.spawn(KindSkitter, 1, spots[0], b.level, enemyTable[KindSkitter].hp*scale(b.level))
		}
		c := &s.Actors[id]
		c.Brood, c.Squad, c.Awake, c.Prey = true, b.squad, true, skill.NoEntity
		c.Facing = dirTo(c.At, s.P().At)
		s.addFX(FX{Kind: FXPush, From: b.at, At: c.At, Life: 0.35})
	}
	s.broods = s.broods[:0]
}

// called wakes every foe within CommandCall of a Commander that spotted
// you, whatever their pack.
func (s *Sim) called(id skill.EntityID) {
	a := &s.Actors[id]
	if a.Affix&Commander == 0 {
		return
	}
	for i := range s.Actors {
		b := &s.Actors[i]
		if skill.EntityID(i) == s.Player || !b.U.Alive || b.Awake || b.U.Team != a.U.Team || b.extra() {
			continue
		}
		if skill.Dist(a.At, b.At) <= CommandCall {
			b.Awake, b.Alert = true, AlertShow
			b.WakeIn = CallDelay + CallStagger*float32(skill.Dist(a.At, b.At))
			b.Facing = dirTo(b.At, a.At)
		}
	}
}

// keyed narrows the schools an elite's drop may come from to those that
// answer its affixes (when you have any of them open), KeyChance of the
// time, and for the affixes a status beats, keeps to status parts.
func (s *Sim) keyed(r *loot.RNG, a *Actor, open SchoolSet) (SchoolSet, func(skill.Part) bool) {
	if !a.Elite() || r.Float() >= KeyChance {
		return open, nil
	}
	if ans := s.Answers(a.Affix, a.Insul) & open; ans != 0 {
		open = ans
	}
	if a.Affix&(Anchored|Warded) != 0 {
		return open, func(p skill.Part) bool { return p.Kind == skill.KindEffect && p.Effect == skill.EffectStatus }
	}
	return open, nil
}

// Plate is an elite's name plate: its affixes, then its kind,
// "ANCHORED FEEDBACK BRUTE".
func (s *Sim) Plate(id int) string {
	a := &s.Actors[id]
	return a.Affix.Names() + " " + KindName(a.Kind)
}

// KindName is a foe kind's name, "BRUTE".
func KindName(k Kind) string {
	switch k {
	case KindGrunt:
		return "GRUNT"
	case KindSkitter:
		return "SKITTER"
	case KindBrute:
		return "BRUTE"
	case KindGunner:
		return "GUNNER"
	}
	return "FOE"
}

// EliteSheet is an elite's card: what each affix does, what beats it,
// what its pack carries and where its drops lean.
func (s *Sim) EliteSheet(id int) loot.Sheet {
	a := &s.Actors[id]
	rar := skill.Rare
	if a.Affix.Count() >= 3 {
		rar = skill.Exotic
	}
	sh := loot.Sheet{
		Name:   s.Plate(id),
		Rarity: rar,
		Sub:    "elite " + strings.ToLower(KindName(a.Kind)) + ", level " + strconv.Itoa(a.U.Level),
		Desc:   "Leads its pack. Bring what answers it; more damage won't.",
	}
	a.Affix.Each(func(b Affix) {
		in := affixes[b.index()]
		does := in.does
		if b == Insulated {
			does = "shrugs off " + s.Reg.Get(a.Insul).Name + " (its ring's colour)"
		}
		sh.Lines = append(sh.Lines, loot.Line{Label: in.name + ": " + does + ".", Math: "Beaten by " + in.beats + ".", Tone: loot.ToneRule})
	})
	var weak Affix
	a.Affix.Each(func(b Affix) {
		if weak == 0 && affixes[b.index()].copies {
			weak = b
		}
	})
	if weak != 0 {
		sh.Lines = append(sh.Lines, loot.Line{Label: "Pack", Value: "weak " + strings.ToLower(weak.Name()),
			Math: "Its packmates: " + affixes[weak.index()].weak + ".", Tone: loot.ToneStat})
	}
	sh.Lines = append(sh.Lines, loot.Line{Label: "Drops lean to", Value: titleSchools(s.Answers(a.Affix, a.Insul)), Tone: loot.ToneStat})
	return sh
}

// WeakSheet is a packmate's card: the weak copy it carries.
func (s *Sim) WeakSheet(id int) loot.Sheet {
	a := &s.Actors[id]
	in := affixes[a.Weak.index()]
	return loot.Sheet{
		Name:   "WEAK " + in.name + " " + KindName(a.Kind),
		Rarity: skill.Common,
		Sub:    "packmate of an elite, level " + strconv.Itoa(a.U.Level),
		Desc:   strings.ToUpper(in.weak[:1]) + in.weak[1:] + ".",
		Lines:  []loot.Line{{Label: "Beaten by " + in.beats + ".", Tone: loot.ToneRule}},
	}
}

func titleSchools(ss SchoolSet) string {
	if ss == AllSchools {
		return "any school"
	}
	var out []string
	for sc := School(0); sc < NumSchools; sc++ {
		if ss.Has(sc) {
			n := sc.String()
			out = append(out, n[:1]+strings.ToLower(n[1:]))
		}
	}
	return strings.Join(out, ", ")
}

// Elites in the arena (arena.go): the ELITE pad stands up the next
// affix alone on an elite brute with two grunts at its side, so each one
// can be tried in turn; the MIX pad rolls a deep elite of three.
const (
	PadElite = -3
	PadMix   = -4
)

// arenaElitePen is where the elite pads' foes stand up.
var arenaElitePen = oc(16, 19)

// arenaElite clears what the elite pads stood up before and stands up
// the next: one affix in turn, or (mix) a deep elite of three.
func (s *Sim) arenaElite(mix bool) {
	s.clearArenaElites()
	lvl := max(1, s.Depth)
	var set Affix
	insul := SchoolType(s.Reg, School(s.arenaNext%int(NumSchools)))
	if mix {
		r := loot.NewRNG(hash(uint64(s.ArenaN) + 0x31e7e))
		set, insul = s.RollAffixes(&r, EliteThree)
	} else {
		set = 1 << (s.arenaNext % NumAffixes)
		s.arenaNext++
	}
	spots := s.openAround(arenaElitePen, 3)
	if len(spots) == 0 {
		return
	}
	squad := uint8(MaxSquads - 1)
	elvl := lvl + dungeon.EliteLevels
	id := s.spawnArena(KindBrute, spots[0], elvl, squad)
	if id == skill.NoEntity {
		return
	}
	s.makeElite(id, set, insul)
	for _, at := range spots[1:] {
		s.spawnArena(KindGrunt, at, lvl, squad)
	}
	if set&Tethered != 0 {
		s.twin(id)
	}
	s.formSquads()
	s.packCopies()
	s.ArenaElite = set
	s.ArenaN++
}

// spawnArena stands a live foe in the arena in a spare body slot, or a
// fresh one while there's room.
func (s *Sim) spawnArena(k Kind, at skill.Coord, lvl int, squad uint8) skill.EntityID {
	slot := -1
	for i := range s.Actors {
		if s.spareBody(i) {
			slot = i
			break
		}
	}
	if slot < 0 {
		if len(s.Actors) == cap(s.Actors) {
			return skill.NoEntity
		}
		s.Actors = s.Actors[:len(s.Actors)+1]
		slot = len(s.Actors) - 1
	}
	hp := enemyTable[k].hp * scale(lvl)
	id := skill.EntityID(slot)
	s.Actors[slot] = Actor{
		U:    skill.Unit{ID: id, Team: 1, Alive: true, HP: hp, MaxHP: hp, Level: lvl, MarkOwner: skill.NoEntity},
		Kind: k, At: at, From: at, MoveT: 1, Awake: true, Squad: squad, Prey: skill.NoEntity,
		Facing: dirTo(at, s.P().At), ArenaFoe: true,
	}
	s.occ[s.Floor.Index(at)] = id
	return id
}

// clearArenaElites takes the elite pads' foes off the floor.
func (s *Sim) clearArenaElites() {
	for i := range s.Actors {
		a := &s.Actors[i]
		if !a.ArenaFoe && !a.Brood {
			continue
		}
		a.Revive = 0
		if a.U.Alive {
			a.U.Alive, a.U.HP = false, 0
			if k := s.Floor.Index(a.At); s.occ[k] == skill.EntityID(i) {
				s.occ[k] = skill.NoEntity
			}
		}
		a.Used, a.DeadFor, a.ArenaFoe, a.Brood = true, WreckLife, false, false
	}
	s.broods = s.broods[:0]
}
