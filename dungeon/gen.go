package dungeon

import (
	"math"

	"hexes/skill"
)

// Params is everything depth decides about a floor. Generate derives it
// from depth with ParamsFor; tests and tools can tweak it and call
// GenerateWith.
type Params struct {
	W, H        int
	Rooms       int     // rooms to try to place
	MinRadius   int     // room size range
	MaxRadius   int     //
	LoopChance  float64 // chance each extra nearby room pair gets its own corridor
	WideChance  float64 // chance a corridor is two hexes wide
	PitClusters int
	PitSize     int // max pits per cluster
	Hazards     int // hazard clusters
	HazardSize  int
	Enemies     int
	EnemyLevel  int     // base level of enemies; also the expected player level
	EliteChance float64 // chance an enemy is an elite, EliteLevels above base
	SafeRadius  int     // no enemy spawns this close to the start

	// Shape of the floor; ParamsFor gives the caverns values and Tune
	// changes them for the other layouts.
	Layout Layout
	Lobes  int // most extra blobs carved off each room
	Gap    int // spare wall hexes kept between rooms
	Jogs   int // bends in a long corridor
}

// Floor growth. Depth 1 is BaseW x BaseH; every floor down adds GrowW
// columns and GrowH rows until MaxW x MaxH (reached around depth 17), so
// each descent is a visibly bigger floor while the deepest ones still
// generate in a few milliseconds and walk across in well under a minute.
const (
	BaseW, BaseH = 36, 26
	GrowW, GrowH = 4, 3
	MaxW, MaxH   = 100, 74
	MaxRooms     = 56
	MaxEnemies   = 100
	// EliteLevels is how far above the floor an elite stands: one level,
	// since its affixes are what make it hard (the design keeps raw
	// numbers from being the answer).
	EliteLevels = 1
)

// ParamsFor returns the tuning for a depth (1 is the first floor). The
// floor grows every depth up to a cap; rooms, pits and hazards scale with
// the floor's area so deeper floors are bigger, not emptier, and enemies
// per room climb with depth, which is the progression.
func ParamsFor(depth int) Params {
	if depth < 1 {
		depth = 1
	}
	w := min(BaseW+GrowW*(depth-1), MaxW)
	h := min(BaseH+GrowH*(depth-1), MaxH)
	area := float64(w*h) / float64(BaseW*BaseH) // 1 at depth 1, about 7.9 at the cap
	rooms := min(int(7*area), MaxRooms)
	p := Params{
		W:           w,
		H:           h,
		Rooms:       rooms,
		MinRadius:   2,
		MaxRadius:   min(3+depth/6, 6),
		LoopChance:  0.25,
		WideChance:  0.35,
		PitClusters: min(int(float64(2+depth/2)*area), 48),
		PitSize:     min(3+depth/4, 9),
		Hazards:     min(int(float64(depth/2)*area), 40),
		HazardSize:  min(2+depth/5, 7),
		Enemies:     min(int(math.Round(float64(rooms)*(0.8+0.05*float64(depth)))), MaxEnemies),
		EnemyLevel:  depth,
		EliteChance: 0,
		SafeRadius:  6,
		Lobes:       2,
		Gap:         3,
		Jogs:        1,
	}
	if depth >= 4 {
		p.EliteChance = min(0.05+0.01*float64(depth), 0.3)
	}
	return p
}

// Generator holds scratch buffers so repeated generation stays cheap. The
// zero value is ready to use; one Generator per goroutine.
type Generator struct {
	dist, queue []int32
	near        []int32
	from, cost  []int32
	deque       []int32
	done        []bool
	// While a mixed floor is built: each layout's params.
	mixed  bool
	kp     [NumLayouts]Params
	order  []int
	inTree []bool
	best   []int
	bestD  []int
}

// Generate makes the floor for a seed and depth.
func Generate(seed uint64, depth int) *Floor {
	var g Generator
	return g.Generate(seed, depth)
}

// Generate makes the floor for a seed and depth, in the layout the seed
// picks (LayoutFor).
func (g *Generator) Generate(seed uint64, depth int) *Floor {
	if kinds := KindsFor(seed, depth); len(kinds) > 1 {
		return g.GenerateMixed(seed, depth, ParamsFor(depth), kinds)
	}
	return g.GenerateWith(seed, depth, Tune(ParamsFor(depth), LayoutFor(seed, depth)))
}

// GenerateWith makes a floor from explicit params.
func (g *Generator) GenerateWith(seed uint64, depth int, p Params) *Floor {
	f := &Floor{Seed: seed, Depth: depth, W: p.W, H: p.H, Tiles: make([]Tile, p.W*p.H)}
	n := p.W * p.H
	if cap(g.dist) < n {
		g.dist = make([]int32, n)
		g.queue = make([]int32, n)
	}
	g.dist, g.queue = g.dist[:n], g.queue[:n]
	rng := rng{seed ^ 0x9e3779b97f4a7c15*uint64(depth+1)}

	f.Layout = p.Layout
	f.Regions = []Region{{Layout: p.Layout, From: 0, To: p.W}}
	if p.Layout == Reactor {
		g.placeCore(f, p)
	}
	g.placeRooms(f, &rng, p)
	g.connect(f, &rng, p)
	g.shapeLayout(f, &rng, p)
	f.Start = f.Rooms[0].Center

	// The exit is the room farthest from the start on foot.
	f.DistanceField(f.Start, g.dist, g.queue)
	exitRoom, far := 0, int32(-1)
	for i, r := range f.Rooms {
		if d := g.dist[f.Index(r.Center)]; d > far {
			exitRoom, far = i, d
		}
	}
	f.Exit = f.Rooms[exitRoom].Center

	g.clusters(f, &rng, p.PitClusters, p.PitSize, Pit, exitRoom)
	g.clusters(f, &rng, p.Hazards, p.HazardSize, Hazard, exitRoom)
	f.Set(f.Exit, Stairs)
	g.spawn(f, &rng, p, exitRoom)
	g.placePads(f, exitRoom)
	return f
}

// placeRooms drops non-overlapping hex rooms with a lobe or two each, so
// they read as caverns rather than perfect hexagons.
func (g *Generator) placeRooms(f *Floor, rng *rng, p Params) {
	if f.Rooms == nil {
		f.Rooms = make([]Room, 0, p.Rooms)
	}
	margin := p.MaxRadius + 2
	want := p.Rooms + len(f.Rooms)
	for try := 0; try < p.Rooms*40 && len(f.Rooms) < want; try++ {
		rad := p.MinRadius + rng.intn(p.MaxRadius-p.MinRadius+1)
		row := margin + rng.intn(max(1, p.H-2*margin))
		col := margin + rng.intn(max(1, p.W-2*margin))
		c := skill.Coord{Q: col - row>>1, R: row}
		ok := true
		for _, o := range f.Rooms {
			if skill.Dist(c, o.Center) < rad+o.Radius+p.Gap {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		f.Rooms = append(f.Rooms, Room{Center: c, Radius: rad, Kind: p.Layout})
		carveHex(f, c, rad)
		for l := rng.intn(p.Lobes + 1); l > 0; l-- {
			dir := skill.HexDirs[rng.intn(6)]
			lc := c
			for k := 0; k < rad; k++ {
				lc = lc.Add(dir)
			}
			carveHex(f, lc, max(1, rad-1-rng.intn(2)))
		}
	}
	if len(f.Rooms) == 0 { // tiny params: one room in the middle
		c := skill.Coord{Q: p.W/2 - (p.H/2)>>1, R: p.H / 2}
		f.Rooms = append(f.Rooms, Room{Center: c, Radius: 1, Kind: p.Layout})
		carveHex(f, c, 1)
	}
}

// carveHex opens every tile within rad of c, never touching the outer
// ring so the floor is always walled in (pushes off the map hit a wall).
func carveHex(f *Floor, c skill.Coord, rad int) {
	for dr := -rad; dr <= rad; dr++ {
		for dq := max(-rad, -dr-rad); dq <= min(rad, -dr+rad); dq++ {
			t := skill.Coord{Q: c.Q + dq, R: c.R + dr}
			if interior(f, t) {
				f.Tiles[f.Index(t)] = Ground
			}
		}
	}
}

func interior(f *Floor, c skill.Coord) bool {
	if c.R < 1 || c.R >= f.H-1 {
		return false
	}
	col := c.Q + c.R>>1
	return col >= 1 && col < f.W-1
}

// connect links every room with a minimum spanning tree over room centers
// (so the floor is always one piece) and then adds a few extra corridors
// between near rooms so the layout has loops to kite around.
func (g *Generator) connect(f *Floor, rng *rng, p Params) {
	n := len(f.Rooms)
	g.inTree = resize(g.inTree, n)
	g.best = resizeInt(g.best, n)
	g.bestD = resizeInt(g.bestD, n)
	for i := range g.inTree {
		g.inTree[i] = false
		g.best[i] = 0
		g.bestD[i] = math.MaxInt
	}
	// Prim's on hex distance. n is small (MaxRooms), so O(n^2) is fine.
	g.inTree[0] = true
	for i := 1; i < n; i++ {
		g.bestD[i] = skill.Dist(f.Rooms[0].Center, f.Rooms[i].Center)
	}
	for added := 1; added < n; added++ {
		pick := -1
		for i := 0; i < n; i++ {
			if !g.inTree[i] && (pick < 0 || g.bestD[i] < g.bestD[pick]) {
				pick = i
			}
		}
		g.inTree[pick] = true
		pp := g.paramsOf(f, p, pick)
		corridor(f, rng, f.Rooms[g.best[pick]].Center, f.Rooms[pick].Center, pp.WideChance, pp.Jogs)
		for i := 0; i < n; i++ {
			if g.inTree[i] {
				continue
			}
			if d := skill.Dist(f.Rooms[pick].Center, f.Rooms[i].Center); d < g.bestD[i] {
				g.bestD[i], g.best[i] = d, pick
			}
		}
	}
	// Loops: near pairs that the tree didn't join directly.
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if g.best[j] == i || g.best[i] == j {
				continue
			}
			d := skill.Dist(f.Rooms[i].Center, f.Rooms[j].Center)
			if pp := g.paramsOf(f, p, i); d < 16 && rng.float() < pp.LoopChance {
				corridor(f, rng, f.Rooms[i].Center, f.Rooms[j].Center, pp.WideChance, pp.Jogs)
			}
		}
	}
}

// corridor carves a hex line from a to b, sometimes two wide, with a
// mid-point jog so long corridors aren't ruler-straight. More jogs make it
// wander.
func corridor(f *Floor, rng *rng, a, b skill.Coord, wide float64, jogs int) {
	w := rng.float() < wide
	if jogs > 1 && skill.Dist(a, b) > 6 {
		prev := a
		for k := 1; k <= jogs; k++ {
			t := float64(k) / float64(jogs+1)
			at := cubeRound(float64(a.Q)+float64(b.Q-a.Q)*t, float64(a.R)+float64(b.R-a.R)*t)
			j := skill.HexDirs[rng.intn(6)]
			at = at.Add(j).Add(j)
			line(f, prev, at, w)
			prev = at
		}
		line(f, prev, b, w)
		return
	}
	mid := skill.Coord{Q: (a.Q + b.Q) / 2, R: (a.R + b.R) / 2}
	if skill.Dist(a, b) > 8 {
		j := skill.HexDirs[rng.intn(6)]
		mid = mid.Add(j).Add(j)
	}
	line(f, a, mid, w)
	line(f, mid, b, w)
}

func line(f *Floor, a, b skill.Coord, wide bool) {
	n := skill.Dist(a, b)
	for i := 0; i <= n; i++ {
		t := 0.0
		if n > 0 {
			t = float64(i) / float64(n)
		}
		// Nudge so ties round the same way every time.
		q := float64(a.Q) + (float64(b.Q-a.Q))*t + 1e-6
		r := float64(a.R) + (float64(b.R-a.R))*t + 2e-6
		c := cubeRound(q, r)
		if interior(f, c) {
			f.Tiles[f.Index(c)] = Ground
		}
		if wide {
			if e := c.Add(skill.HexDirs[0]); interior(f, e) {
				f.Tiles[f.Index(e)] = Ground
			}
		}
	}
}

func cubeRound(q, r float64) skill.Coord {
	s := -q - r
	rq, rr, rs := math.Round(q), math.Round(r), math.Round(s)
	dq, dr, ds := math.Abs(rq-q), math.Abs(rr-r), math.Abs(rs-s)
	switch {
	case dq > dr && dq > ds:
		rq = -rr - rs
	case dr > ds:
		rr = -rq - rs
	}
	return skill.Coord{Q: int(rq), R: int(rr)}
}

// clusters scatters random-walk blobs of pits or hazards inside rooms. A
// blob never covers a room center (where corridors meet), and a pit blob
// that would cut a room off from the start is undone, so every floor stays
// fully walkable. Pits favor room edges, next to walls, where a push can
// send a foe in.
func (g *Generator) clusters(f *Floor, rng *rng, count, size int, kind Tile, exitRoom int) {
	if count <= 0 || len(f.Rooms) < 2 {
		return
	}
	var placed [16]int
	for c := 0; c < count; c++ {
		ri := 1 + rng.intn(len(f.Rooms)-1)
		room := f.Rooms[ri]
		at := room.Center
		steps := 1 + rng.intn(room.Radius)
		dir := skill.HexDirs[rng.intn(6)]
		for k := 0; k < steps; k++ {
			at = at.Add(dir)
		}
		want := 1 + rng.intn(max(1, size))
		if want > len(placed) {
			want = len(placed)
		}
		n := 0
		for tries := 0; n < want && tries < want*4; tries++ {
			if f.At(at) == Ground && !g.isRoomCenter(f, at) && skill.Dist(at, f.Start) > 2 && skill.Dist(at, f.Exit) > 1 {
				i := f.Index(at)
				f.Tiles[i] = kind
				placed[n] = i
				n++
			}
			at = at.Add(skill.HexDirs[rng.intn(6)])
		}
		if kind != Pit || n == 0 {
			continue
		}
		if !g.roomsConnected(f, exitRoom) {
			for _, i := range placed[:n] {
				f.Tiles[i] = Ground
			}
		}
	}
}

func (g *Generator) isRoomCenter(f *Floor, c skill.Coord) bool {
	for _, r := range f.Rooms {
		if r.Center == c {
			return true
		}
	}
	return false
}

func (g *Generator) roomsConnected(f *Floor, exitRoom int) bool {
	f.DistanceField(f.Start, g.dist, g.queue)
	for _, r := range f.Rooms {
		if g.dist[f.Index(r.Center)] < 0 {
			return false
		}
	}
	return true
}

// spawn places enemies on reachable open floor away from the start. Deeper
// floors get more of them, tougher kinds, and the odd elite.
func (g *Generator) spawn(f *Floor, rng *rng, p Params, exitRoom int) {
	f.DistanceField(f.Start, g.dist, g.queue)
	f.Spawns = make([]Spawn, 0, p.Enemies)
	if len(f.Rooms) < 2 {
		return
	}
	for tries := 0; len(f.Spawns) < p.Enemies && tries < p.Enemies*20; tries++ {
		ri := 1 + rng.intn(len(f.Rooms)-1)
		room := f.Rooms[ri]
		at := room.Center
		for k := rng.intn(room.Radius + 1); k > 0; k-- {
			at = at.Add(skill.HexDirs[rng.intn(6)])
		}
		if f.At(at) != Ground || g.dist[f.Index(at)] < int32(p.SafeRadius) {
			continue
		}
		taken := false
		for _, s := range f.Spawns {
			if s.At == at {
				taken = true
				break
			}
		}
		if taken {
			continue
		}
		kind := Grunt
		roll := rng.float()
		switch {
		case f.Depth >= 3 && roll < 0.15:
			kind = Brute
		case f.Depth >= 2 && roll < 0.40:
			kind = Skitter
		case f.Depth >= 3 && roll < 0.55:
			kind = Gunner
		}
		lvl, elite := p.EnemyLevel, rng.float() < p.EliteChance
		if elite {
			lvl += EliteLevels
		}
		f.Spawns = append(f.Spawns, Spawn{At: at, Kind: kind, Level: lvl, Room: ri, Elite: elite})
	}
}

// Repair pads. A floor gets one pad for every PadOpen tiles you can walk
// on, at least one and at most PadsMax, so the count follows the floor's
// size (a big open reactor gets more than a tight hall of the same depth)
// and the walk to the nearest pad stays about the same however deep you
// go. Each goes in the room whose middle is farthest on foot from the
// nearest of the start, the stairs and any pad already placed, so a pad
// is a detour into the floor, never a stop on the way in or out. Placing
// them draws nothing from the floor's random stream, so every other part
// of a floor is the same with or without them.
const (
	PadOpen = 400
	PadsMax = 6
	// PadMinSteps is how far on foot a pad must be from the start and
	// the stairs; a floor with no room that far gets fewer pads.
	PadMinSteps = 6
)

// PadsFor is how many pads a floor with this many walkable tiles gets.
func PadsFor(open int) int {
	return max(1, min(PadsMax, (open+PadOpen/2)/PadOpen))
}

// Open counts the tiles you can stand on.
func (f *Floor) Open() int {
	n := 0
	for _, t := range f.Tiles {
		if t.Walkable() {
			n++
		}
	}
	return n
}

func (g *Generator) placePads(f *Floor, exitRoom int) {
	f.Pads = f.Pads[:0]
	n := len(f.Tiles)
	if cap(g.near) < n {
		g.near = make([]int32, n)
	}
	near := g.near[:n]
	// near is the walking distance to the closest of start, stairs and
	// pads so far.
	merge := func(from skill.Coord, first bool) {
		f.DistanceField(from, g.dist, g.queue)
		for i, d := range g.dist {
			if first || (d >= 0 && (near[i] < 0 || d < near[i])) {
				near[i] = d
			}
		}
	}
	merge(f.Start, true)
	merge(f.Exit, false)
	for k := PadsFor(f.Open()); k > 0; k-- {
		best, bestD := skill.Coord{}, int32(PadMinSteps-1)
		for ri, r := range f.Rooms {
			if ri == 0 || ri == exitRoom {
				continue
			}
			at, ok := padSpot(f, r)
			if !ok {
				continue
			}
			if d := near[f.Index(at)]; d > bestD {
				best, bestD = at, d
			}
		}
		if bestD < PadMinSteps {
			return
		}
		f.Pads = append(f.Pads, best)
		merge(best, false)
	}
}

// padSpot is where a pad goes in room r: its middle, or the first open
// ground next to it when the middle isn't plain floor.
func padSpot(f *Floor, r Room) (skill.Coord, bool) {
	if f.At(r.Center) == Ground {
		return r.Center, true
	}
	for _, d := range skill.HexDirs {
		if n := r.Center.Add(d); f.At(n) == Ground {
			return n, true
		}
	}
	return skill.Coord{}, false
}

func resize(b []bool, n int) []bool {
	if cap(b) < n {
		return make([]bool, n)
	}
	return b[:n]
}

func resizeInt(b []int, n int) []int {
	if cap(b) < n {
		return make([]int, n)
	}
	return b[:n]
}

// rng is SplitMix64, the same generator the skill package uses: identical
// on every platform and Go version.
type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s += 0x9e3779b97f4a7c15
	z := r.s
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *rng) intn(n int) int { return int(r.next() % uint64(n)) }

func (r *rng) float() float64 { return float64(r.next()>>11) / (1 << 53) }
