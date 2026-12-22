package gilab

import "testing"

func TestCorrectionBlend(t *testing.T) {
	r := rng(0x549ae53)
	for i := range 512 {
		// Neighbors serve as guards against overrunning a 72-byte layer set.
		var src [5]layers
		for j := range src {
			for b := range src[j] {
				src[j][b] = vec{r.next(), r.next() * 32, r.next() * .01}
			}
		}
		weights := vec{r.next(), r.next(), r.next()}
		if i < 3 {
			weights = vec{}
			weights[i] = 1
		}
		got, want := src, src
		correctionBlendGo(&want[2], &want[1], &want[3], weights[0], weights[1], weights[2])
		correctionBlend(&got[2], &got[1], &got[3], weights[0], weights[1], weights[2])
		if got != want || got[2][0] != src[2][0] || got[2][1] != src[2][1] {
			t.Fatalf("blend mismatch at trial %d, weights %v, got %v, want %v", i, weights, got[2], want[2])
		}
	}
}

func BenchmarkCorrectionBlend(b *testing.B) {
	for _, impl := range []struct {
		name string
		run  func(*layers, *layers, *layers, scalar, scalar, scalar)
	}{{"Go", correctionBlendGo}, {"Native", correctionBlend}} {
		b.Run(impl.name, func(b *testing.B) {
			var dst, prev, fresh [64]layers
			for i := range dst {
				for n := range dst[i] {
					prev[i][n] = vec{.1, .3, .2}
					fresh[i][n] = vec{.3, .2, .1}
				}
			}
			i := 0
			for b.Loop() {
				impl.run(&dst[i], &prev[i], &fresh[i], .2, .4, .4)
				i = (i + 1) % len(dst)
			}
		})
	}
}
