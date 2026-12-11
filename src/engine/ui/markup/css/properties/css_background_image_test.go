/******************************************************************************/
/* css_background_image_test.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func TestURLPathFromValue(t *testing.T) {
	tests := []struct {
		name    string
		value   style.Value
		want    string
		wantErr bool
	}{
		{
			name:  "quoted URL",
			value: style.ParseValues(`url("input_atlas.png")`)[0],
			want:  "input_atlas.png",
		},
		{
			name:  "raw unquoted url token",
			value: style.ParseValues("url(input_atlas.png)")[0],
			want:  "input_atlas.png",
		},
		{
			name:  "raw single-quoted url token",
			value: style.ParseValues(`url('input_atlas.png')`)[0],
			want:  "input_atlas.png",
		},
		{
			name:  "raw url token with spaces",
			value: style.ParseValues(`url( "input_atlas.png" )`)[0],
			want:  "input_atlas.png",
		},
		{
			name:  "function value from a serialized style attribute",
			value: style.ParseValues("url(\"input_atlas.png\")")[0],
			want:  "input_atlas.png",
		},
		{
			name:    "wrong function",
			value:   style.ParseValues("rgb(1,2,3)")[0],
			wantErr: true,
		},
		{
			name:    "no url in raw string",
			value:   style.ParseValues("none")[0],
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.value.URL()
			if tt.wantErr {
				if err == nil {
					t.Fatalf("urlPathFromValue(%#v) expected an error, got %q", tt.value, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("urlPathFromValue(%#v) unexpected error: %v", tt.value, err)
			}
			if got != tt.want {
				t.Fatalf("urlPathFromValue(%#v) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}
