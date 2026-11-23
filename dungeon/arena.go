package dungeon

import "hexes/skill"

// The arena: one walled hall with nothing in it, for trying skills out
// (game/arena.go puts the dummies and pads in). It's a Halls floor so it
// draws like one, rows of open ground inside a wall one hex thick.

// ArenaW and ArenaH are the arena's size in columns and rows.
const (
	ArenaW = 31
	ArenaH = 23
)

// OffsetCoord is column col, row row of a floor, as an axial coord.
func OffsetCoord(col, row int) skill.Coord { return skill.Coord{Q: col - row>>1, R: row} }

// Arena builds the arena at depth: open ground, a wall round the edge,
// start and stairs where the caller says.
func Arena(depth int, start, exit skill.Coord) *Floor {
	f := &Floor{Seed: 0xa7e7a, Depth: depth, W: ArenaW, H: ArenaH, Layout: Halls,
		Tiles: make([]Tile, ArenaW*ArenaH)}
	f.Regions = []Region{{Layout: Halls, From: 0, To: ArenaW}}
	for r := 0; r < ArenaH; r++ {
		for c := 0; c < ArenaW; c++ {
			t := Ground
			if r == 0 || c == 0 || r == ArenaH-1 || c == ArenaW-1 {
				t = Wall
			}
			f.Tiles[r*ArenaW+c] = t
		}
	}
	mid := OffsetCoord(ArenaW/2, ArenaH/2)
	f.Rooms = []Room{{Center: mid, Radius: ArenaH / 2, Kind: Halls}}
	f.Start, f.Exit = start, exit
	f.Set(exit, Stairs)
	return f
}
