package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"hexes/dungeon"
	"hexes/loot"
	"hexes/skill"
)

// The arena (MENU > ARENA): one lit hall off the run for trying skills
// out. Dummies stand ready: three alone, a pack, a tank that mends,
// two that walk, one that swings back and one that shoots, so the
// skills that need you hurt (a guard, thorns, a dodge) have something to
// work on. A fallen dummy stands again a few seconds later; the RESET
// pad brings them all back at once. The pads down the west wall load a
// kit of four hexes per school (and one of drones), or put your own
// build back; the workbench by the door opens the editor with every
// shape, frame and, in the locker, one of every part.
//
// It's a look, not progress. Going in keeps a copy of your save, every
// save while you're in writes that copy, and the stairs load it back:
// nothing done in the arena lasts, not kills, Data, parts or edits, and
// a fall there costs nothing.

const (
	ArenaLight   = 40   // the lamp lights the whole hall
	ArenaRoom    = 96   // spare actor slots for dummies standing again
	ArenaBack    = 3    // seconds before a fallen dummy stands again
	ArenaTank    = 25   // the tank's hull, times a brute's
	ArenaMend    = 4    // seconds the tank goes unhurt before it's whole
	ArenaSpar    = 0.35 // share of its kind's blow a sparring dummy lands
	ArenaShot    = 2.5  // seconds between the shooting dummy's shots
	ArenaReach   = 8    // hexes the shooting dummy fires across
	ArenaHome    = 1.5  // seconds a shoved dummy waits before walking back
	ArenaWalking = 0.6  // a walker's speed, share of its kind's
)

// DummyRole is what an arena dummy does.
type DummyRole uint8

const (
	DummyNone    DummyRole = iota
	DummyPost              // stands still
	DummyTank              // stands still, and mends when left alone
	DummyWalker            // walks back and forth
	DummySparrer           // swings at you when you're beside it
	DummyShooter           // shoots at you from across the hall
)

// ArenaPad is a pad on the arena floor: stand on it to use it.
type ArenaPad struct {
	At   skill.Coord
	Kit  int // index into ArenaKits, or PadMine or PadReset
	Name string
}

// The pads that aren't kits.
const (
	PadMine  = -1 // your own build back
	PadReset = -2 // every dummy back up, the rig cooled, you whole
)

// ArenaLabel is a word painted on the arena floor.
type ArenaLabel struct {
	At   skill.Coord
	Text string
}

// arenaPost is one dummy's place: what stands there and who it is now.
type arenaPost struct {
	role       DummyRole
	kind       Kind
	at, walk   skill.Coord
	hull       float32 // times its kind's hull
	id         skill.EntityID
	back       float32 // seconds since it fell
	standingID bool    // id is this post's dummy, alive or a fresh body
}

func oc(col, row int) skill.Coord { return dungeon.OffsetCoord(col, row) }

var (
	arenaStart = oc(6, 11)
	arenaExit  = oc(2, 2)
)

// ArenaLabels are the words on the floor, by the dummies they name.
var ArenaLabels = []ArenaLabel{
	{oc(12, 4), "TARGETS"},
	{oc(18, 2), "PACK"},
	{oc(18, 14), "TANK"},
	{oc(24, 7), "WALKERS"},
	{oc(25, 16), "SPARRING"},
	{oc(28, 2), "SHOOTER"},
	{oc(2, 1), "LEAVE"},
}

// arenaPostsAt is where every dummy stands, and what it does.
func arenaPostsAt() []arenaPost {
	posts := []arenaPost{
		{role: DummyPost, kind: KindGrunt, at: oc(12, 6), hull: 1},
		{role: DummyPost, kind: KindGrunt, at: oc(12, 10), hull: 1},
		{role: DummyPost, kind: KindBrute, at: oc(12, 14), hull: 1},
		{role: DummyTank, kind: KindBrute, at: oc(18, 17), hull: ArenaTank},
		{role: DummyWalker, kind: KindSkitter, at: oc(21, 9), walk: oc(28, 9), hull: 1},
		{role: DummyWalker, kind: KindGrunt, at: oc(28, 12), walk: oc(21, 12), hull: 1},
		{role: DummySparrer, kind: KindGrunt, at: oc(25, 18), hull: 4},
		{role: DummyShooter, kind: KindGunner, at: oc(28, 4), hull: 4},
	}
	// The pack: a knot of seven around one middle, for chains, novas
	// and the crowd gates.
	mid := oc(18, 5)
	posts = append(posts, arenaPost{role: DummyPost, kind: KindSkitter, at: mid, hull: 1})
	for _, d := range skill.HexDirs {
		posts = append(posts, arenaPost{role: DummyPost, kind: KindSkitter, at: mid.Add(d), hull: 1})
	}
	return posts
}

// arenaPadsAt is the pads down the west wall: your build, one per kit,
// then reset.
func arenaPadsAt() []ArenaPad {
	pads := []ArenaPad{{At: oc(2, 4), Kit: PadMine, Name: "YOURS"}}
	for k, kit := range ArenaKits {
		pads = append(pads, ArenaPad{At: oc(2, 6+2*k), Kit: k, Name: kit.Short})
	}
	pads = append(pads, ArenaPad{At: oc(5, 20), Kit: PadReset, Name: "RESET"})
	pads = append(pads, ArenaPad{At: oc(10, 20), Kit: PadElite, Name: "ELITE"},
		ArenaPad{At: oc(14, 20), Kit: PadMix, Name: "MIX"})
	return pads
}

// EnterArena takes the player into the arena from wherever they are.
func (s *Sim) EnterArena() error {
	if s.Arena {
		return nil
	}
	if s.State != Playing {
		return errors.New("the arena opens once you're back on your feet")
	}
	home, err := json.Marshal(s.Snapshot())
	if err != nil {
		return err
	}
	own, err := s.snapshotBuild()
	if err != nil {
		return err
	}
	s.arenaHome, s.arenaOwn, s.arenaTest = home, own, s.TestShapes
	s.Arena, s.Visit, s.ArenaKit = true, 0, PadMine
	// Everything the arena has to offer: every shape and frame, every
	// hex online, every part in the locker. None of it goes home.
	s.TestShapes, s.Taught = true, len(Ladder)
	s.Mine, s.Example = nil, ""
	s.Cache = Cache{}
	if err := s.rebuildAll(-1); err != nil {
		s.dropArena()
		return err
	}
	s.enterArena()
	s.ArenaN++
	return nil
}

// enterArena (re)builds the hall with you whole at the door.
func (s *Sim) enterArena() {
	s.Locker = ArenaParts(s.Reg)
	s.resetStash()
	s.enterFloor(dungeon.Arena(max(1, s.Depth), arenaStart, arenaExit), max(1, s.Depth), 1)
}

// arenaSetUp puts the dummies and pads down on a fresh arena floor.
func (s *Sim) arenaSetUp() {
	s.ArenaPads = arenaPadsAt()
	s.arenaPosts = arenaPostsAt()
	s.arenaOn = -1
	for i := range s.arenaPosts {
		s.standDummy(i)
	}
}

// standDummy stands post i's dummy up, whole, in a body slot nobody
// needs (a fresh slot when there's none to spare).
func (s *Sim) standDummy(i int) bool {
	ps := &s.arenaPosts[i]
	slot := -1
	for k := range s.Actors {
		if s.spareBody(k) {
			slot = k
			break
		}
	}
	if slot < 0 {
		if len(s.Actors) == cap(s.Actors) {
			return false // no room this floor without allocating
		}
		s.Actors = s.Actors[:len(s.Actors)+1]
		slot = len(s.Actors) - 1
	}
	at := ps.at
	if s.occupied(at) {
		spots := s.openAround(at, 1)
		if len(spots) == 0 {
			if slot == len(s.Actors)-1 && s.Actors[slot].Kind == KindPlayer {
				s.Actors = s.Actors[:slot]
			}
			return false
		}
		at = spots[0]
	}
	lvl := max(1, s.Depth)
	hp := enemyTable[ps.kind].hp * scale(lvl) * ps.hull
	id := skill.EntityID(slot)
	s.Actors[slot] = Actor{
		U:    skill.Unit{ID: id, Team: 1, Alive: true, HP: hp, MaxHP: hp, Level: lvl, MarkOwner: skill.NoEntity},
		Kind: ps.kind, At: at, From: at, MoveT: 1, Awake: true,
		Facing: 3, Dummy: ps.role, Post: ps.at, Walk: ps.walk, Prey: skill.NoEntity,
	}
	s.occ[s.Floor.Index(at)] = id
	ps.id, ps.back, ps.standingID = id, 0, true
	return true
}

// spareBody reports whether actor slot k can take a new dummy: a body
// long past being a wreck, that no post still counts as its own.
func (s *Sim) spareBody(k int) bool {
	a := &s.Actors[k]
	if a.U.Alive || a.Minion || a.Kind == KindPlayer || a.Kind == KindDevice || skill.EntityID(k) == s.Player || a.Revive > 0 {
		return false
	}
	if a.DeadFor < WreckLife && !a.Used && !a.Fell {
		return false
	}
	for _, ps := range s.arenaPosts {
		if ps.standingID && int(ps.id) == k {
			return false
		}
	}
	return true
}

// arenaTick runs the arena's own rules for a frame: pads under you, and
// dummies standing again.
func (s *Sim) arenaTick(dt float32) {
	p := s.P()
	on := -1
	for i, pad := range s.ArenaPads {
		if pad.At == p.At {
			on = i
			break
		}
	}
	if on != s.arenaOn {
		s.arenaOn = on
		if on >= 0 {
			s.useArenaPad(s.ArenaPads[on].Kit)
		}
	}
	for i := range s.arenaPosts {
		ps := &s.arenaPosts[i]
		a := &s.Actors[ps.id]
		if ps.standingID && a.U.Alive && a.Dummy == ps.role {
			continue
		}
		// It fell, or got up for your army: it's no longer this post's.
		ps.standingID = ps.standingID && !a.U.Alive && !a.Minion
		ps.back += dt
		if ps.back >= ArenaBack {
			if !s.standDummy(i) {
				ps.back = ArenaBack // try again next frame
			}
		}
	}
}

// useArenaPad loads a kit, puts your build back or resets the hall.
func (s *Sim) useArenaPad(kit int) {
	switch {
	case kit == PadReset:
		s.ResetArena()
		return
	case kit == PadElite || kit == PadMix:
		s.arenaElite(kit == PadMix) // elite.go
		return
	case kit == PadMine:
		if s.arenaOwn == nil {
			return
		}
		b, err := copyBuild(s.arenaOwn)
		if err == nil {
			err = s.loadBuild(b.Hexes[:], b.Names[:], b.Blurb[:], b.Edited[:], b.Mods, b.Spots, b.Keys)
		}
		if err != nil {
			return
		}
	case kit >= 0 && kit < len(ArenaKits):
		k := ArenaKits[kit]
		var hexes [MaxSlots]*skill.Hex
		var names, blurbs [MaxSlots]string
		for i, eh := range k.Hexes(s.Reg) {
			if i < MaxSlots {
				hexes[i], names[i], blurbs[i] = eh.Hex, eh.Name, eh.Blurb
			}
		}
		if err := s.loadBuild(hexes[:], names[:], blurbs[:], make([]bool, MaxSlots), nil, nil, [MaxSlots]uint8{}); err != nil {
			return
		}
	default:
		return
	}
	s.ArenaKit = kit
	s.ArenaN++
	// A new kit starts clean: cool rig, empty banks and meters.
	s.coolRig()
}

// loadBuild swaps in a set of hexes. A slot left nil keeps what it held.
func (s *Sim) loadBuild(hexes []*skill.Hex, names, blurbs []string, edited []bool, mods []*skill.Hex, spots []Spot, keys [MaxSlots]uint8) error {
	old, err := s.snapshotBuild()
	if err != nil {
		return err
	}
	l := &s.Load
	for i := 0; i < MaxSlots && i < len(hexes); i++ {
		if hexes[i] == nil {
			continue
		}
		l.Hexes[i], l.Names[i], l.Blurb[i], l.Edited[i] = hexes[i], names[i], blurbs[i], edited[i]
	}
	l.Mods, l.Spots, l.Keys = mods, spots, keys
	l.FixSpots()
	if err := s.rebuildAll(-1); err != nil {
		l.Hexes, l.Names, l.Blurb, l.Edited = old.Hexes, old.Names, old.Blurb, old.Edited
		l.Mods, l.Spots, l.Keys = old.Mods, old.Spots, old.Keys
		l.FixSpots()
		_ = s.rebuildAll(-1)
		return err
	}
	return nil
}

// ResetArena stands every dummy back up whole on its post, clears what
// your hexes left standing, refills the locker and puts you right.
func (s *Sim) ResetArena() {
	if !s.Arena {
		return
	}
	s.clearArenaElites()
	for i := range s.Actors {
		a := &s.Actors[i]
		a.Revive = 0
		if skill.EntityID(i) == s.Player || !a.U.Alive {
			continue
		}
		if a.extra() {
			s.expire(i)
			continue
		}
		// The dummies standing go too; they stand again just below.
		a.U.Alive, a.U.HP, a.Used, a.DeadFor = false, 0, true, WreckLife
		if k := s.Floor.Index(a.At); s.occ[k] == skill.EntityID(i) {
			s.occ[k] = skill.NoEntity
		}
	}
	for i := range s.arenaPosts {
		s.arenaPosts[i].standingID = false
		s.standDummy(i)
	}
	s.NShots = 0
	s.Locker = ArenaParts(s.Reg)
	p := s.P()
	p.U.HP = p.U.MaxHP
	p.U.Dots = [len(p.U.Dots)]skill.Dot{}
	s.coolRig()
	s.ArenaN++
}

// coolRig empties the rig's Heat, fills its Power and clears the charge
// banks and the school meters.
func (s *Sim) coolRig() {
	s.Rig.Heat, s.Rig.Power, s.Rig.ShutdownLeft = 0, s.Rig.MaxPower, 0
	s.Banks = [skill.MaxEquip]skill.Bank{}
	s.BoardBanks = skill.BoardBank{}
	s.Brace, s.braceT, s.furyStreak = 0, 0, 0
	if l := s.Disp.Loadout(s.Player); l != nil {
		l.Rage = 0
	}
}

// LeaveArena takes the player home: the save as it was on the way in.
func (s *Sim) LeaveArena() error {
	if !s.Arena {
		return nil
	}
	var sv Save
	if err := json.Unmarshal(s.arenaHome, &sv); err != nil {
		return err
	}
	test := s.arenaTest
	s.dropArena()
	if err := s.Restore(sv); err != nil {
		return fmt.Errorf("back from the arena: %w", err)
	}
	s.TestShapes = test
	s.Dirty = true
	return nil
}

// dropArena forgets the arena: what NewRun and LeaveArena start from.
func (s *Sim) dropArena() {
	if s.Arena {
		s.TestShapes = s.arenaTest
	}
	s.Arena, s.arenaHome, s.arenaOwn = false, nil, nil
	s.ArenaPads, s.arenaPosts, s.ArenaKit = nil, nil, PadMine
}

// arenaSave is the save to write while in the arena: the one you came
// in with.
func (s *Sim) arenaSave() (Save, bool) {
	if !s.Arena || s.arenaHome == nil {
		return Save{}, false
	}
	var sv Save
	if err := json.Unmarshal(s.arenaHome, &sv); err != nil {
		return Save{}, false
	}
	return sv, true
}

// ArenaPadAt is the pad at c, or -1.
func (s *Sim) ArenaPadAt(c skill.Coord) int {
	for i, p := range s.ArenaPads {
		if p.At == c {
			return i
		}
	}
	return -1
}

// dummy runs an arena dummy for a frame. None of them chase you: the
// sparring one swings when you come to it, the shooter fires from its
// post, walkers walk, and anything shoved off its post walks back.
func (s *Sim) dummy(id skill.EntityID, dt float32) {
	a := &s.Actors[id]
	p := s.P()
	st := enemyTable[a.Kind]
	a.AtkCD -= dt
	if a.Dummy == DummyTank {
		if a.Flash > 0 || a.U.HP >= a.U.MaxHP {
			a.Clock = 0
		} else if a.Clock += dt; a.Clock >= ArenaMend {
			a.U.HP, a.Clock = a.U.MaxHP, 0
		}
	}
	if a.U.StunLeft > 0 || !a.Arrived() {
		a.Aim = 0
		return
	}
	unseen := p.U.Stealth > 0 && a.U.TauntLeft == 0
	switch a.Dummy {
	case DummySparrer:
		if !unseen && p.U.Alive && skill.Dist(a.At, p.At) == 1 {
			a.Facing = dirTo(a.At, p.At)
			if a.AtkCD <= 0 {
				s.claw(id, st.dmg*scale(a.U.Level)*ArenaSpar)
				a.AtkCD = st.cd * 1.5
			}
			return
		}
	case DummyShooter:
		if a.Aim > 0 {
			a.Facing = dirTo(a.At, p.At)
			if a.Aim -= dt; a.Aim <= 0 {
				a.Aim = 0
				if !unseen && p.U.Alive && clearLine(s.Floor, a.At, p.At) {
					s.fire(id, st.dmg*scale(a.U.Level)*ArenaSpar)
				}
			}
			return
		}
		if !unseen && p.U.Alive && a.AtkCD <= 0 && skill.Dist(a.At, p.At) <= ArenaReach && clearLine(s.Floor, a.At, p.At) {
			a.Aim, a.AtkCD = GunAim, ArenaShot
			a.Facing = dirTo(a.At, p.At)
			return
		}
	case DummyWalker:
		to := a.Walk
		if a.Leg == 1 {
			to = a.Post
		}
		if a.At == to {
			a.Leg ^= 1
			return
		}
		s.dummyStep(id, to, st.speed*ArenaWalking)
		return
	}
	// Shoved or pulled off its post: it waits a beat, then walks back.
	if a.At == a.Post {
		a.Idle = 0
		return
	}
	if a.Idle += dt; a.Idle >= ArenaHome {
		s.dummyStep(id, a.Post, st.speed*ArenaWalking)
	}
}

// dummyStep takes one step toward to: straight if it can, else the
// open neighbour that gets closest.
func (s *Sim) dummyStep(id skill.EntityID, to skill.Coord, speed float32) {
	a := &s.Actors[id]
	best, bestD := -1, skill.Dist(a.At, to)
	for k, d := range skill.HexDirs {
		n := a.At.Add(d)
		if !s.Floor.At(n).Walkable() || s.Floor.At(n) == dungeon.Stairs || s.occupied(n) {
			continue
		}
		if nd := skill.Dist(n, to); nd < bestD {
			best, bestD = k, nd
		}
	}
	if best >= 0 {
		s.startMove(id, uint8(best), speed, false)
	}
}

// ArenaParts is one of every part there is, for the arena's locker: the
// drop tables rolled until every kind of part has come up, at rare so
// riders and quirks show, sorted school by school.
func ArenaParts(reg *skill.Registry) []skill.Part {
	tab := loot.NewTable(reg)
	r := loot.NewRNG(0xa7e7a)
	seen := map[string]bool{}
	var out []skill.Part
	add := func(p skill.Part) {
		k := partKey(p)
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, p)
	}
	for n := 0; n < 4000; n++ {
		add(tab.RollAt(&r, skill.Rare))
		for f := 0; f < loot.NumFams; f++ {
			add(tab.RollFam(&r, f, skill.Rare))
		}
	}
	// The shared basics the tables keep back, so the locker has them too.
	for _, tr := range []skill.TriggerKind{skill.OnCast, skill.OnHit, skill.OnKill, skill.Watch} {
		add(skill.NewTrigger(tr).WithRarity(skill.Rare))
	}
	add(skill.NewBehindGate().WithRarity(skill.Rare))
	add(skill.NewGate(skill.GateCond, 0).WithRarity(skill.Rare))
	// One drone per gun, so every gun can be tried.
	for g := skill.DroneGun(0); g < skill.NumGuns; g++ {
		if p, ok := droneWith(g, skill.Rare); ok {
			add(p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		si, sj := firstSchool(SchoolOf(out[i], reg)), firstSchool(SchoolOf(out[j], reg))
		if si != sj {
			return si < sj
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

// firstSchool is the lowest school in a set: shared parts sort last.
func firstSchool(ss SchoolSet) School {
	if ss == AllSchools {
		return NumSchools
	}
	for sc := School(0); sc < NumSchools; sc++ {
		if ss.Has(sc) {
			return sc
		}
	}
	return NumSchools
}

// partKey is what makes two parts different kinds of part.
func partKey(p skill.Part) string {
	k := fmt.Sprintf("%d", p.Kind)
	switch p.Kind {
	case skill.KindTrigger:
		k += fmt.Sprintf("t%d", p.Trigger)
	case skill.KindTarget:
		k += fmt.Sprintf("g%d", p.Target)
	case skill.KindEffect:
		k += fmt.Sprintf("e%d", p.Effect)
		if Typed(p) {
			k += fmt.Sprintf(".%d", p.Type)
		}
	case skill.KindMult:
		k += fmt.Sprintf("v%d", p.Verb)
	case skill.KindGate:
		k += fmt.Sprintf("a%d", p.Gate)
		if Typed(p) {
			k += fmt.Sprintf(".%d", p.Type)
		}
	case skill.KindCharge:
		k += fmt.Sprintf("c%d", p.Charge)
	case skill.KindForm:
		k += fmt.Sprintf("f%d", p.Form)
		if p.Form == skill.FormDrone {
			k += fmt.Sprintf(".%d", skill.DroneKitOf(p.Seed, p.Rarity).Gun)
		}
	case skill.KindCost:
		k += fmt.Sprintf("o%d", p.Cost)
	case skill.KindStance:
		k += fmt.Sprintf("s%d", p.Stance)
	}
	return k
}

// droneWith is a drone part of rarity r whose gun is g.
func droneWith(g skill.DroneGun, r skill.Rarity) (skill.Part, bool) {
	for x := uint64(1); x < 4096; x++ {
		seed := skill.DroneSeed(x)
		if skill.DroneKitOf(seed, r).Gun == g {
			p := skill.NewForm(skill.FormDrone).WithRarity(r)
			p.Seed = seed
			return p, true
		}
	}
	return skill.Part{}, false
}
