package engine

import (
	"reflect"
	"testing"
)

func TestOverlapItems(t *testing.T) {
	cases := []struct {
		name, report string
		want         []string
	}{
		{"no section", "## Built\n\n- x\n", nil},
		{"none", "## Overlap\n\nnone\n", nil},
		{
			name:   "named items in order, each once",
			report: "## Built\n\n- b: not the overlap section\n\n## Overlap\n\n- c: shares the parser\n- a: shares cmd/main.go\n  - d: nested, skipped\n* e: other bullet, skipped\n- c: again\nno bullet\n\n## Risks\n\n- f: after the section\n",
			want:   []string{"c", "a"},
		},
		{"heading case ignored", "## overlap\n- a: x\n", []string{"a"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := overlapItems(c.report); !reflect.DeepEqual(got, c.want) {
				t.Errorf("overlapItems = %q, want %q", got, c.want)
			}
		})
	}
}
