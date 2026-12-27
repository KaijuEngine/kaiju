package rendering

import "testing"

func TestRVTLinkedPassVisibility(t *testing.T) {
	base := newTestDrawInstance()
	early, late := newTestDrawInstance(), newTestDrawInstance()
	LinkDrawInstanceLifecycle(base, early)
	end1 := base.Base().HideForVirtualTexture()
	end2 := base.Base().HideForVirtualTexture()
	LinkDrawInstanceLifecycle(base, late)
	test := func(want bool) {
		t.Helper()
		if base.Base().IsInView() != want || early.Base().IsInView() != want || late.Base().IsInView() != want {
			t.Fatal("inconsistent linked pass visibility", want)
		}
	}
	test(false)
	end1()
	end1()
	test(false)
	base.Base().SetEntityActive(false)
	end2()
	test(false)
	base.Base().SetEntityActive(true)
	test(true)
}
