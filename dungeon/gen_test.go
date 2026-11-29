package dungeon

import (
	"hash/fnv"
	"testing"

	"hexes/skill"
)

func hashFloor(f *Floor) uint64 {
	h := fnv.New64a()
	for _, t := range f.Tiles {
		h.Write([]byte{byte(t)})
	}
	for _, s := range f.Spawns {
		h.Write([]byte{byte(s.At.Q), byte(s.At.R), byte(s.Kind), byte(s.Level)})
	}
	return h.Sum64()
}

func TestDeterministic(t *testing.T) {
	var g Generator
	for depth := 1; depth <= 40; depth += 3 {
		a := Generate(42, depth)
		b := g.Generate(42, depth) // reused buffers must not change the result
		c := g.Generate(42, depth)
		if hashFloor(a) != hashFloor(b) || hashFloor(b) != hashFloor(c) {
			t.Fatalf("depth %d: same seed gave different floors", depth)
		}
		if hashFloor(a) == hashFloor(Generate(43, depth)) {
			t.Fatalf("depth %d: seeds 42 and 43 gave the same floor", depth)
		}
	}
}

// TestFloorsAreValid checks the guarantees the game relies on across many
// seeds and depths: walled border, start and stairs connected, every room
// reachable, spawns on reachable open floor away from the start.
func TestFloorsAreValid(t *testing.T) {
	var g Generator
	for depth := 1; depth <= 60; depth++ {
		for seed := uint64(1); seed <= 60; seed++ {
			f := g.Generate(seed*7919, depth)
			check(t, f)
		}
	}
}

func check(t *testing.T, f *Floor) {
	t.Helper()
	where := func() string { return "seed " + itoa(int(f.Seed)) + " depth " + itoa(f.Depth) }
	for i, tile := range f.Tiles {
		c := f.CoordOf(i)
		if !interior(f, c) && tile != Wall {
			t.Fatalf("%s: border tile %v is %s", where(), c, tile)
		}
		if f.Index(c) != i {
			t.Fatalf("%s: index round trip broke at %d", where(), i)
		}
	}
	if f.At(f.Exit) != Stairs {
		t.Fatalf("%s: exit is %s", where(), f.At(f.Exit))
	}
	if f.At(f.Start) != Ground {
		t.Fatalf("%s: start is %s", where(), f.At(f.Start))
	}
	dist := make([]int32, len(f.Tiles))
	q := make([]int32, len(f.Tiles))
	f.DistanceField(f.Start, dist, q)
	if dist[f.Index(f.Exit)] < 0 {
		t.Fatalf("%s: stairs unreachable", where())
	}
	if len(f.Rooms) > 1 && f.Start == f.Exit {
		t.Fatalf("%s: stairs on the start", where())
	}
	for _, r := range f.Rooms {
		if dist[f.Index(r.Center)] < 0 {
			t.Fatalf("%s: room at %v unreachable", where(), r.Center)
		}
	}
	p := ParamsFor(f.Depth)
	seen := map[skill.Coord]bool{}
	for _, s := range f.Spawns {
		if f.At(s.At) != Ground {
			t.Fatalf("%s: spawn on %s", where(), f.At(s.At))
		}
		if d := dist[f.Index(s.At)]; d < int32(p.SafeRadius) {
			t.Fatalf("%s: spawn %d steps from start", where(), d)
		}
		if seen[s.At] {
			t.Fatalf("%s: two spawns on %v", where(), s.At)
		}
		seen[s.At] = true
		if s.Level != p.EnemyLevel && s.Level != p.EnemyLevel+EliteLevels || s.Elite != (s.Level > p.EnemyLevel) {
			t.Fatalf("%s: spawn level %d", where(), s.Level)
		}
	}
}

func TestDepthScales(t *testing.T) {
	avg := func(depth int) (size, enemies, pits float64) {
		for seed := uint64(1); seed <= 30; seed++ {
			f := Generate(seed, depth)
			size += float64(len(f.Tiles))
			enemies += float64(len(f.Spawns))
			pits += float64(f.Count(Pit))
		}
		return size / 30, enemies / 30, pits / 30
	}
	s1, e1, p1 := avg(1)
	s20, e20, p20 := avg(20)
	if !(s20 > s1 && e20 > 2*e1 && p20 > p1) {
		t.Fatalf("depth 20 should be bigger and busier: size %.0f->%.0f enemies %.1f->%.1f pits %.1f->%.1f",
			s1, s20, e1, e20, p1, p20)
	}
	if Generate(1, 1).Count(Hazard) != 0 {
		t.Fatal("depth 1 should have no hazards")
	}
	if Generate(1, 12).Count(Hazard) == 0 {
		t.Fatal("depth 12 should have hazards")
	}
}

// Every floor down is bigger than the one above until the cap, and the
// cap holds.
func TestFloorsGrow(t *testing.T) {
	prev := ParamsFor(1)
	for d := 2; d <= 60; d++ {
		p := ParamsFor(d)
		if p.W*p.H < prev.W*prev.H || p.W > MaxW || p.H > MaxH || p.Rooms > MaxRooms || p.Enemies > MaxEnemies {
			t.Fatalf("depth %d: %dx%d after %dx%d", d, p.W, p.H, prev.W, prev.H)
		}
		if p.W < MaxW && p.W*p.H <= prev.W*prev.H {
			t.Fatalf("depth %d didn't grow: %dx%d", d, p.W, p.H)
		}
		prev = p
	}
	if p := ParamsFor(10); p.W*p.H < 3*BaseW*BaseH {
		t.Fatalf("depth 10 is only %dx%d", p.W, p.H)
	}
}

// Pits matter in combat because they sit next to where foes stand: most
// pits should border open floor.
func TestPitsAreReachable(t *testing.T) {
	f := Generate(9, 10)
	edge := 0
	total := 0
	for i, tile := range f.Tiles {
		if tile != Pit {
			continue
		}
		total++
		c := f.CoordOf(i)
		for _, d := range skill.HexDirs {
			if f.At(c.Add(d)).Walkable() {
				edge++
				break
			}
		}
	}
	if total == 0 || edge*10 < total*9 {
		t.Fatalf("%d of %d pits border walkable ground", edge, total)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func BenchmarkGenerate(b *testing.B) {
	for _, depth := range []int{1, 10, 50, 200} {
		b.Run("depth"+itoa(depth), func(b *testing.B) {
			var g Generator
			g.Generate(1, depth) // warm the scratch buffers
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				g.Generate(uint64(i), depth)
			}
		})
	}
}

func BenchmarkDistanceField(b *testing.B) {
	f := Generate(1, 20)
	dist := make([]int32, len(f.Tiles))
	q := make([]int32, len(f.Tiles))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		f.DistanceField(f.Start, dist, q)
	}
}

// Repair pads sit on plain reachable floor, well away from the start and
// the stairs on foot, apart from each other, and nearly every floor has
// its full count.
func TestPads(t *testing.T) {
	var g Generator
	n := len(make([]int32, MaxW*MaxH))
	dist, queue := make([]int32, n), make([]int32, n)
	floors, full := 0, 0
	for depth := 1; depth <= 40; depth++ {
		for seed := uint64(1); seed <= 30; seed++ {
			f := g.Generate(seed*104729, depth)
			floors++
			want := PadsFor(f.Open())
			if len(f.Pads) == want {
				full++
			}
			if len(f.Pads) > want || len(f.Pads) == 0 {
				t.Fatalf("depth %d seed %d (%s): %d pads, want 1 to %d", depth, seed, f.Layout, len(f.Pads), want)
			}
			for i, p := range f.Pads {
				if f.At(p) != Ground {
					t.Fatalf("depth %d seed %d: pad on %s", depth, seed, f.At(p))
				}
				for _, from := range []skill.Coord{f.Start, f.Exit} {
					f.DistanceField(from, dist, queue)
					if d := dist[f.Index(p)]; d < PadMinSteps {
						t.Fatalf("depth %d seed %d: pad %d is %d steps from %v", depth, seed, i, d, from)
					}
				}
				for _, q := range f.Pads[:i] {
					if q == p {
						t.Fatalf("depth %d seed %d: two pads on %v", depth, seed, p)
					}
				}
			}
		}
	}
	if full*100 < floors*95 {
		t.Fatalf("only %d of %d floors got their full pads", full, floors)
	}
	// Same seed, same pads; and the floor around them is unchanged by them.
	a, b := Generate(9, 12), g.Generate(9, 12)
	if len(a.Pads) != len(b.Pads) || hashFloor(a) != hashFloor(b) {
		t.Fatal("pads aren't deterministic")
	}
	for i := range a.Pads {
		if a.Pads[i] != b.Pads[i] {
			t.Fatal("pads moved between runs")
		}
	}
}

// Pads follow the floor's size, not its depth: more walkable floor, more
// pads, so the walk to one stays about the same. Every floor has one; the
// biggest top out at PadsMax.
func TestPadsScaleWithSize(t *testing.T) {
	for open := 0; open < 20*PadOpen; open += 37 {
		if a, b := PadsFor(open), PadsFor(open+37); b < a || a < 1 || b > PadsMax {
			t.Fatalf("PadsFor(%d)=%d, PadsFor(%d)=%d", open, a, open+37, b)
		}
	}
	var g Generator
	avg := func(depth int) (pads, open float64) {
		for seed := uint64(1); seed <= 40; seed++ {
			f := g.Generate(seed*7919, depth)
			pads += float64(len(f.Pads))
			open += float64(f.Open())
		}
		return pads / 40, open / 40
	}
	p1, o1 := avg(1)
	p10, o10 := avg(10)
	p17, o17 := avg(17)
	if p1 != 1 {
		t.Fatalf("the first floor should have one pad, has %.2f on average", p1)
	}
	if !(p10 > 2 && p17 > p10) {
		t.Fatalf("pads per floor: depth 1 %.2f, 10 %.2f, 17 %.2f; want them to grow with size", p1, p10, p17)
	}
	// Walkable tiles per pad stays within a factor of two from the first
	// floor to the biggest.
	r1, r17 := o1/p1, o17/p17
	if r17 > 2*r1 || r17 < r1/2 {
		t.Fatalf("open tiles per pad: %.0f at depth 1, %.0f at depth 17", r1, r17)
	}
	_ = o10
}

// Variety: below the first floor every layout turns up about as often as
// the others, each one is measurably its own kind of floor (room count,
// room size, pits), and every one is still a single walkable piece with
// the stairs in reach. This is the guard against floors going samey.
func TestLayoutVariety(t *testing.T) {
	var g Generator
	n := MaxW * MaxH
	dist, queue := make([]int32, n), make([]int32, n)
	for seed := uint64(1); seed <= 50; seed++ {
		if l := LayoutFor(seed*31, 1); l != Caverns {
			t.Fatalf("the first floor is %s, want caverns", l)
		}
	}
	type sig struct{ floors, rooms, radius, pits, open float64 }
	at := map[Layout]*sig{}
	count := map[Layout]int{}
	total := 0
	seen := map[uint64]bool{}
	for depth := 2; depth <= 30; depth++ {
		for seed := uint64(1); seed <= 40; seed++ {
			f := g.Generate(seed*2654435761, depth)
			h := hashFloor(f)
			if seen[h] {
				t.Fatalf("depth %d seed %d: a floor repeated", depth, seed)
			}
			seen[h] = true
			if depth >= 3 {
				count[f.Layout]++
				total++
			}
			f.DistanceField(f.Start, dist, queue)
			for i, r := range f.Rooms {
				if dist[f.Index(r.Center)] < 0 {
					t.Fatalf("depth %d seed %d (%s): room %d cut off", depth, seed, f.Layout, i)
				}
			}
			if dist[f.Index(f.Exit)] < 0 {
				t.Fatalf("depth %d seed %d (%s): stairs cut off", depth, seed, f.Layout)
			}
			if depth != 8 {
				continue
			}
			s := at[f.Layout]
			if s == nil {
				s = &sig{}
				at[f.Layout] = s
			}
			s.floors++
			s.rooms += float64(len(f.Rooms))
			for _, r := range f.Rooms {
				s.radius += float64(r.Radius) / float64(len(f.Rooms))
			}
			s.pits += float64(f.Count(Pit))
			s.open += float64(f.Open())
		}
	}
	for l := Layout(0); l < NumLayouts; l++ {
		share := float64(count[l]) / float64(total)
		if share < 0.12 || share > 0.30 {
			t.Errorf("%s is %.0f%% of floors from depth 3 down, want about a fifth", l, 100*share)
		}
	}
	avg := func(l Layout) sig {
		s := at[l]
		if s == nil || s.floors == 0 {
			t.Fatalf("no %s floor at depth 8 in the sample", l)
		}
		return sig{1, s.rooms / s.floors, s.radius / s.floors, s.pits / s.floors, s.open / s.floors}
	}
	c, h, w, r, x := avg(Caverns), avg(Halls), avg(Warrens), avg(Reactor), avg(Rift)
	if !(w.rooms > 1.3*c.rooms && c.rooms > 1.5*h.rooms) {
		t.Errorf("rooms per floor: warrens %.1f, caverns %.1f, halls %.1f", w.rooms, c.rooms, h.rooms)
	}
	if !(h.radius > c.radius+1 && c.radius > w.radius+0.5) {
		t.Errorf("room size: halls %.1f, caverns %.1f, warrens %.1f", h.radius, c.radius, w.radius)
	}
	if !(r.pits > 1.3*c.pits && x.pits > 1.3*c.pits) {
		t.Errorf("pits: reactor %.0f, rift %.0f, caverns %.0f", r.pits, x.pits, c.pits)
	}
}
