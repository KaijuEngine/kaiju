package gi29

var Blocks = [...]string{"still", "lights", "rigid", "deform", "mixed", "direct", "rebuild", "broad", "repeat"}

func Benchmark(block string, index int) Pose {
	p := Start()
	p.Phase = scalar(index) * .04
	const fixed = Gem | Shutter | Second | Emissive | Sun | Sky
	switch block {
	case "still":
		p.Phase = 0
		p.Flags = fixed
	case "lights":
		p.Flags = fixed | MoveLamp
	case "rigid":
		p.Flags = fixed | MoveGem
	case "deform":
		p.Flags = fixed | Bend
	case "direct":
		p.Mode = 1
	case "rebuild":
		p.Flags |= Rebuild
	case "broad":
		if index%2 == 1 {
			p.Flags = fixed&^(Gem|Shutter) | Paint
		}
	case "mixed", "repeat":
	default:
		panic("unknown GI benchmark")
	}
	return p
}

type Shot struct {
	Name string
	Pose Pose
}

func Shots() []Shot {
	result := []Shot{}
	add := func(name string, change func(*Pose)) {
		p := Start()
		if change != nil {
			change(&p)
		}
		result = append(result, Shot{name, p})
	}
	add("combined", nil)
	add("direct", func(p *Pose) { p.Mode = 1 })
	add("indirect", func(p *Pose) { p.Mode = 2 })
	add("motion", func(p *Pose) { p.Phase = 1.48 })
	add("uncovered", func(p *Pose) { p.Flags &^= Gem | Shutter })
	add("emission", func(p *Pose) { p.Flags = Emissive | Gem | NoPrimary })
	add("daylight", func(p *Pose) { p.Flags = Gem | Sun | Sky | NoPrimary })
	add("paint", func(p *Pose) { p.Flags |= Paint })
	add("cut", func(p *Pose) { p.Yaw = 34; p.Phase = 2.2 })
	add("black", func(p *Pose) { p.Flags = Gem | Shutter | NoPrimary })
	add("return", nil)
	return result
}
