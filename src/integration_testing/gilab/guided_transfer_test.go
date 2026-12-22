package gilab

import (
	"slices"
	"strconv"
	"testing"
)

func splitTransferFixture(n int) ([]splitFlux, []scalar) {
	r := rng(0x4321fa54)
	src := make([]splitFlux, n)
	weights := make([]scalar, n*n+1)[1:]
	for i := range src {
		src[i] = splitFlux{fluxPair{r.next(), r.next()}, fluxPair{r.next(), r.next()}}
	}
	for i := range weights {
		weights[i] = r.next()
	}
	return src, weights
}

func TestGuidedTransfer(t *testing.T) {
	for n := 0; n <= regionLimit; n++ {
		src, weights := splitTransferFixture(n)
		got := make([]splitFlux, n+2)
		got[0], got[n+1] = splitFlux{a: fluxPair{1, 2}}, splitFlux{b: fluxPair{3, 4}}
		want := slices.Clone(got)
		transferSplitGo(want[1:n+1], src, weights)
		transferSplit(got[1:n+1], src, weights)
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("size %d slot %d got %v want %v", n, i-1, got[i], want[i])
			}
		}
	}
}

func TestGuidedTransferDimensions(t *testing.T) {
	for _, dims := range [][3]int{{1, 2, 4}, {2, 1, 1}, {2, 2, 3}, {2, 2, 5}, {0, 0, 1}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("invalid dimensions %v accepted", dims)
				}
			}()
			transferSplit(make([]splitFlux, dims[0]), make([]splitFlux, dims[1]), make([]scalar, dims[2]))
		}()
	}
}

func BenchmarkGuidedTransfer(b *testing.B) {
	for _, n := range []int{32, 64, 128} {
		src, weights := splitTransferFixture(n)
		dst := make([]splitFlux, n)
		for _, impl := range []struct {
			name string
			run  func([]splitFlux, []splitFlux, []scalar)
		}{{"Go", transferSplitGo}, {"Native", transferSplit}} {
			b.Run(impl.name+"/"+strconv.Itoa(n), func(b *testing.B) {
				for b.Loop() {
					clear(dst)
					impl.run(dst, src, weights)
				}
			})
		}
	}
}
