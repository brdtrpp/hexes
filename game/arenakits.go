package game

import "hexes/skill"

// ArenaKit is a set of four hexes the arena loads from a pad, built to
// show one school's signature working.
type ArenaKit struct {
	Short string // the word on its pad
	Name  string
	Blurb string // what to try with it, in a line
	Hexes func(reg *skill.Registry) []ExampleHex
}

// ArenaKits are the arena's kits: one per school, then drones.
var ArenaKits = []ArenaKit{
	{Short: "MAGE", Name: "Mage", Blurb: "hits harder the hotter you run; VENT for a nova",
		Hexes: func(reg *skill.Registry) []ExampleHex {
			ty := reg.MustID
			return []ExampleHex{
				{rungs(exHex("Stormcall", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.Overload),
					1: skill.NewTarget(skill.TargetNearest, 0, 1),
					2: skill.NewDamage(ty("plasma"), 18),
					3: skill.NewTarget(skill.TargetChain, 4, 3),
					4: skill.NewDamage(ty("plasma"), 30),
				}), map[int]uint8{3: 3}), "Stormcall", "tap: a bolt; hold to rung III: lightning through three"},
				{exHex("Scorch", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewForm(skill.FormBeam),
					2: skill.NewDamage(ty("plasma"), 24),
					3: skill.NewStatus(ty("plasma"), 2),
				}), "Scorch", "a burning beam down a line"},
				{exHex("Flare", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewForm(skill.FormNova),
					2: skill.NewDamage(ty("plasma"), 30),
				}), "Flare", "plasma all round you"},
				{exHex("Release", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnVent),
					1: skill.NewForm(skill.FormNova),
					2: skill.NewDamage(ty("plasma"), 40),
				}), "Release", "VENT: the Heat bursts out around you"},
			}
		}},
	{Short: "ENGINEER", Name: "Engineer", Blurb: "a turret, a trap, a drone; Cryo Plan runs on each",
		Hexes: func(reg *skill.Registry) []ExampleHex {
			ty := reg.MustID
			return []ExampleHex{
				{exHex("Sentry", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewForm(skill.FormTurret),
					2: skill.NewDamage(ty("plasma"), 14),
				}), "Sentry", "a turret that shoots the nearest foe"},
				{exHex("Snare", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewForm(skill.FormTrap).WithRarity(skill.Rare),
					2: skill.NewStatus(ty("cryo"), 2.5),
					3: skill.NewDamage(ty("kinetic"), 30),
				}), "Snare", "a trap that freezes eight times"},
				{exHex("Wasp", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: wasp(),
				}), "Wasp", "a drone that hunts with its own cryo gun"},
				{exHex("Cryo Plan", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.Blueprint),
					1: skill.NewTarget(skill.TargetAdjacent, 2, 0),
					2: skill.NewStatus(ty("cryo"), 1.5),
					3: skill.NewDamage(ty("cryo"), 8),
				}), "Cryo Plan", "every device chills all near it each time it fires"},
			}
		}},
	{Short: "WARDEN", Name: "Warden", Blurb: "hits drag foes in; blocking fills Brace till it bursts",
		Hexes: func(reg *skill.Registry) []ExampleHex {
			ty := reg.MustID
			return []ExampleHex{
				{exHex("Bastion", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.Guard),
					1: skill.NewForm(skill.FormNova),
					2: skill.NewDamage(ty("kinetic"), 25),
					3: skill.NewPush(2),
				}), "Bastion", "hold: halve hits; let go: a blast as big as what it took"},
				{exHex("Hook", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewTarget(skill.TargetNearest, 0, 1),
					2: skill.NewDamage(ty("kinetic"), 22),
				}), "Hook", "a kinetic shot that drags its foe a step in"},
				{exHex("Challenge", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewForm(skill.FormNova),
					2: skill.NewTaunt(4),
					3: skill.NewThorns(4),
				}), "Challenge", "taunt and thorns: their hits come back"},
				{exHex("Bulwark", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewStance(skill.StanceBulwark),
					2: skill.NewShield(0.05),
				}), "Bulwark", "a stance: tougher, slower; tap again to drop it"},
			}
		}},
	{Short: "BERSERKER", Name: "Berserker", Blurb: "nanite fills rage; stages II and III hit harder",
		Hexes: func(reg *skill.Registry) []ExampleHex {
			ty := reg.MustID
			return []ExampleHex{
				{exHex("Rend", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewTarget(skill.TargetAdjacent, 2, 0),
					2: skill.NewDamage(ty("nanite"), 26),
					3: skill.NewStatus(ty("nanite"), 3),
				}), "Rend", "a nanite cleave that keeps eating"},
				{rungs(exHex("Bloodrush", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.Rage),
					1: skill.NewTarget(skill.TargetAdjacent, 2, 0),
					2: skill.NewDamage(ty("nanite"), 25),
					3: skill.NewTarget(skill.TargetAdjacent, 3, 0),
					4: skill.NewDamage(ty("nanite"), 70),
				}), map[int]uint8{3: 3}), "Bloodrush", "spends rage: a cleave; at full rage, a huge one"},
				{exHex("Blood Price", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewTarget(skill.TargetNearest, 0, 1),
					2: skill.NewDamage(ty("nanite"), 30),
					3: skill.NewCost(skill.CostBlood),
				}), "Blood Price", "paid in hull, which fills rage"},
				{exHex("Frenzy", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnHurt),
					1: skill.NewTarget(skill.TargetSelf, 0, 0),
					2: skill.NewHurtGate(0.5),
					3: skill.NewHaste(2),
				}), "Frenzy", "under half hull, every hit you take speeds you up"},
			}
		}},
	{Short: "NECRO", Name: "Necromancer", Blurb: "drone kills get up and fight; spend wrecks",
		Hexes: func(reg *skill.Registry) []ExampleHex {
			ty := reg.MustID
			return []ExampleHex{
				{exHex("Bolt", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewTarget(skill.TargetNearest, 0, 1),
					2: skill.NewDamage(ty("drone"), 30),
				}), "Bolt", "drone damage: what it kills rises for you"},
				{exHex("Raise", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnKill),
					1: skill.NewReanimate(12),
				}), "Raise", "every kill gets up and fights for you"},
				{exHex("Corpse Blast", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewForm(skill.FormDetonate),
					2: skill.NewDamage(ty("plasma"), 40),
				}), "Corpse Blast", "blow up the nearest wreck"},
				{exHex("Rot Mind", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.Brain),
					1: skill.NewStatus(ty("nanite"), 3),
					2: skill.NewDamage(ty("nanite"), 8),
				}), "Rot Mind", "your minions' blows corrode"},
			}
		}},
	{Short: "ROGUE", Name: "Rogue", Blurb: "cloak hits mark; backstab or strike from stealth to cash in",
		Hexes: func(reg *skill.Registry) []ExampleHex {
			ty := reg.MustID
			return []ExampleHex{
				{exHex("Jab", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewTarget(skill.TargetNearest, 0, 1),
					2: skill.NewDamage(ty("plasma"), 14),
				}), "Jab", "each hit marks its foe a stack deeper"},
				{exHex("Riposte", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.FollowUp),
					1: skill.NewDamage(ty("nanite"), 26),
					2: skill.NewStatus(ty("nanite"), 2),
				}), "Riposte", "after Jab: lands on Jab's foe, harder"},
				{exHex("Vanish", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewTarget(skill.TargetSelf, 0, 0),
					2: skill.NewStatus(ty("cloak"), 3),
					3: skill.NewHaste(3),
				}), "Vanish", "unseen and quick; your next hit cashes the marks"},
				{exHex("Backstab", kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: skill.NewForm(skill.FormDash).WithRarity(skill.Rare),
					2: skill.NewBehindGate(),
					3: skill.NewDamage(ty("kinetic"), 45),
					4: skill.NewDamage(ty("kinetic"), 18),
				}), "Backstab", "dash through, then back; heavy from behind"},
			}
		}},
	{Short: "DRONES", Name: "Drones", Blurb: "three drone guns; two drones fly at once, the oldest makes room",
		Hexes: func(reg *skill.Registry) []ExampleHex {
			ty := reg.MustID
			hexes := []ExampleHex{}
			for _, d := range []struct {
				r    skill.Rarity
				g    skill.DroneGun
				name string
			}{{skill.Common, skill.GunPulse, "Hunter"}, {skill.Rare, skill.GunArc, "Pair"}, {skill.Exotic, skill.GunFlak, "Guard"}} {
				p, _ := droneWith(d.g, d.r)
				hexes = append(hexes, ExampleHex{exHex(d.name, kitRing, false, map[int]skill.Part{
					0: skill.NewTrigger(skill.OnCast),
					1: p,
				}), d.name, d.r.String() + " drone: " + p.DroneKit().Title()})
			}
			hexes = append(hexes, ExampleHex{exHex("Spark", kitRing, false, map[int]skill.Part{
				0: skill.NewTrigger(skill.OnCast),
				1: skill.NewTarget(skill.TargetNearest, 0, 1),
				2: skill.NewDamage(ty("plasma"), 20),
			}), "Spark", "a plain shot of your own"})
			return hexes
		}},
}

var kitRing = skill.Shape{Kind: skill.ShapeRing}
