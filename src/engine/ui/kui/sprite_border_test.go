package kui

import (
	"fmt"
	"testing"
)

func TestBorderAssetsKeepRegionKeys(t *testing.T) {
	source := func(id string) string {
		return fmt.Sprintf(`<kui version="1"><body key="root"><div key="panel" style="border-image-source:url('%s')"></div></body></kui>`, id)
	}
	ids, err := StaticAssets(source("sheet#portrait-frame"), nil)
	if err != nil || len(ids) != 1 || ids[0] != "sheet#portrait-frame" {
		t.Fatal(ids, err)
	}
	for _, bad := range []string{"#bad", "asset#", "asset#../secret", "asset#region#other", "file:///path#id"} {
		if _, err := StaticAssets(source(bad), nil); err == nil {
			t.Errorf("accepted invalid reference %q", bad)
		}
	}
}
