// Copyright (c) 2015-present Brent Farris. MIT License.
package main

import (
	"fmt"
	"unsafe"
)

type partitionGroup struct {
	guideScore
	extra                               partitionWork
	wholeFalse, falsePanel, added, lost int
}

type partitionComparison struct {
	original, fixed, moving, held partitionGroup
}

// Only registered in the isolated diffuse donor overlay.
var donorDiagnostic interface {
	check(*glossyWorld)
	add(*glossyWorld, trialPoint, bool, samples, workload)
	report()
}

func (s *partitionGroup) record(t trialPoint, vals, whole samples, work workload) {
	s.accumulate(t.ref, vals, work)
	for i, v := range vals {
		if t.ref.panel == 0 {
			if whole[i].panel > 0 {
				s.wholeFalse++
			}
			if v.panel > 0 {
				s.falsePanel++
				if whole[i].panel == 0 {
					s.added++
				}
			}
		} else if whole[i].panel > 0 && v.panel == 0 {
			s.lost++
		}
	}
}

func (s *partitionComparison) add(g *glossyWorld, t trialPoint, held bool, whole samples) {
	group := &s.original
	if held {
		group = &s.held
	}
	var work, repeat workload
	before := group.extra
	check := before
	values := g.partitioned(t, &work, &group.extra)
	must(values == g.partitioned(t, &repeat, &check) && work == repeat && group.extra == check, "partition replay mismatch")
	if t.l.power > 0 {
		must(work.proposals == proposalCount*batches && group.extra.builds-before.builds == batches, "partition path or build count")
	} else {
		must(work == (workload{}) && group.extra == before, "blackout did work")
	}
	group.record(t, values, whole, work)
	if !held {
		switch t.q.name {
		case "fixed":
			s.fixed.record(t, values, whole, work)
		case "tour":
			s.moving.record(t, values, whole, work)
		}
	}
	var point partitionGroup
	point.record(t, values, whole, work)
	mean, _ := values.stats()
	fmt.Printf("partition %-9s %3d %-9s meanY=%.8g MAE=%.8g panelY=%.8g panelMAE=%.8g missing=%d/%d zeroRefPositives=%d added=%d\n",
		t.q.name, t.tick, t.finish, point.estimated, point.sumError, mean.panel, point.panelError,
		point.missing, point.observed, point.falsePanel, point.added)
	if donorDiagnostic != nil {
		donorDiagnostic.add(g, t, held, values, work)
	}
}

func (s *partitionComparison) report(control *guideComparison) {
	fmt.Printf("partition sideCap=%d cellsPerFaceCap=%d guideBytes=%d candidateBytes=%d cutsBytes=%d persistentBytes=0\n",
		partitionSide, partitionSide*partitionSide, unsafe.Sizeof(partitionGuide{}), unsafe.Sizeof(donorGuide{}), 2*unsafe.Sizeof(cuts{}))
	for i, a := range []*partitionGroup{&s.original, &s.fixed, &s.moving, &s.held} {
		name := [...]string{"original", "fixed", "moving", "held"}[i]
		fmt.Printf("%s partition %+v belowHorizon=%d noLitDonor=%d sumY=%.8g meanRatio=%.5f normalizedMAE=%.5f%% worstAbsY=%.8g panelY=%.8g panelAbsError=%.8g missingPanel=%d/%d zeroRefPositives=%d whole=%d added=%d lost=%d\n",
			name, a.work, a.rejected, a.unlit, a.sumY, a.estimated/a.sumY, 100*a.sumError/a.sumY, a.maxError,
			a.panelY, a.panelError, a.missing, a.observed, a.falsePanel, a.wholeFalse, a.added, a.lost)
		if a.extra.builds != 0 {
			fmt.Printf("%s auxiliary %+v\n", name, a.extra)
		}
	}
	moving := control.original[1].missing - control.fixed[1].missing
	originalOK := s.original.sumError <= control.original[1].sumError
	heldOK := s.held.sumError <= control.held[1].sumError
	detectionOK := s.fixed.lost == 0 && s.moving.missing < moving
	noNew := s.original.added+s.held.added == 0
	fmt.Printf("partition criteria originalY=%t heldY=%t fixedAndMoving=%t noNewZeroRefPositives=%t pass=%t\n",
		originalOK, heldOK, detectionOK, noNew, originalOK && heldOK && detectionOK && noNew)
	if donorDiagnostic != nil {
		donorDiagnostic.report()
	}
}
