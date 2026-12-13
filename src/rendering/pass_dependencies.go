package rendering

import "fmt"

// orderPassDependencies compiles producer -> consumer edges once per change
// to the pass/material topology. Sort is only a priority among ready passes.
// An attachment without a local writer is imported (e.g. a persistent target).
// Layout transitions remain part of the Vulkan render pass declarations.
func orderPassDependencies(plan []passStep, groups []RenderPassGroup) error {
	producers := make(map[string][]int)
	passes := make(map[*RenderPass]int, len(groups))
	for i := range groups {
		rp := groups[i].renderPass
		passes[rp] = i
		for _, a := range rp.construction.AttachmentDescriptions {
			if a.Image.Name != "" && a.Image.ExistingImage == "" {
				producers[a.Image.Name] = append(producers[a.Image.Name], i)
			}
		}
	}
	needs := make([][]int, len(groups))
	for i := range groups {
		for _, a := range groups[i].renderPass.construction.AttachmentDescriptions {
			for _, producer := range producers[a.Image.ExistingImage] {
				if producer != i {
					needs[i] = append(needs[i], producer)
				}
			}
		}
		shadows := false
		for _, draw := range groups[i].draws {
			m := draw.material
			shadows = shadows || m.ReceivesShadows
			if pre := m.PrepassMaterial.Value(); pre != nil {
				if p, ok := passes[pre.renderPass]; ok && p != i {
					needs[i] = append(needs[i], p)
				}
			}
		}
		if shadows {
			for _, s := range plan {
				if s.shadow && s.group != i {
					needs[i] = append(needs[i], s.group)
				}
			}
		}
	}
	done := make([]bool, len(groups))
	for at := range plan {
		next := -1
	candidates:
		for i := at; i < len(plan); i++ {
			for _, p := range needs[plan[i].group] {
				if !done[p] {
					continue candidates
				}
			}
			next = i
			break
		}
		if next < 0 {
			return fmt.Errorf("dependency cycle involving pass %q; keeping priority order for unresolved passes", groups[plan[at].group].renderPass.construction.Name)
		}
		ready := plan[next]
		copy(plan[at+1:next+1], plan[at:next])
		plan[at] = ready
		done[ready.group] = true
	}
	return nil
}
