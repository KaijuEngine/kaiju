package gilab

import (
	"slices"
	"strconv"
	"testing"
)

func transferFixture(n int) ([]fluxPair, []scalar) {
	r := rng(0x781a9691)
	src := make([]fluxPair, n+1)[1:]
	weights := make([]scalar, n*n+1)[1:]
	for i := range src {
		src[i] = fluxPair{r.next(), r.next()}
	}
	for i := range weights {
		weights[i] = r.next()
	}
	return src, weights
}

func TestLocalizedTransfer(t *testing.T) {
	for _, n := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 13, 31, 32, 63, 64, 127, 128} {
		src, weights := transferFixture(n)
		buf := make([]fluxPair, n+2)
		buf[0], buf[n+1] = fluxPair{1, 2}, fluxPair{3, 4}
		want := slices.Clone(buf)
		transferPairsGo(want[1:n+1], src, weights)
		transferPairs(buf[1:n+1], src, weights)
		for i := range buf {
			if buf[i] != want[i] {
				t.Fatalf("n=%d slot %d got %v want %v", n, i-1, buf[i], want[i])
			}
		}
	}
}

func BenchmarkLocalizedTransfer(b *testing.B) {
	for _, n := range []int{32, 64, 128} {
		src, weights := transferFixture(n)
		dst := make([]fluxPair, n)
		for _, impl := range []struct {
			name string
			run  func([]fluxPair, []fluxPair, []scalar)
		}{{"Go", transferPairsGo}, {"Native", transferPairs}} {
			b.Run(impl.name+"/"+strconv.Itoa(n), func(b *testing.B) {
				for b.Loop() {
					clear(dst)
					impl.run(dst, src, weights)
				}
			})
		}
	}
}
