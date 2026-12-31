package graph

import (
	"reflect"
	"testing"

	"github.com/gxmas/conflux/internal/model"
)

const okSpec = "Do the thing.\n\n## Acceptance\n\n- it works\n"

// item builds a valid item in repo "app".
func item(id string, deps ...string) *model.Item {
	return &model.Item{ID: id, Repo: "app", Spec: okSpec, DependsOn: deps}
}

// unit builds a valid ready unit with one repo "app" holding items.
func unit(items ...*model.Item) *model.Unit {
	u := &model.Unit{
		Name:   "u",
		Status: "ready",
		Repos:  map[string]model.RepoRef{"app": {Name: "app", Path: "~/src/app"}},
		Items:  map[string]*model.Item{},
	}
	for _, it := range items {
		u.Items[it.ID] = it
	}
	return u
}

// aToE is the example graph of docs/design/AUTOMATE-WORK-LOCAL.md.
func aToE() *model.Unit {
	return unit(
		item("A"),
		item("B"),
		item("C", "A", "B"),
		item("D", "B"),
		item("E", "C", "D"),
	)
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name string
		unit func() *model.Unit
		want []Problem
	}{
		{
			name: "valid A to E",
			unit: aToE,
			want: nil,
		},
		{
			name: "draft status is valid",
			unit: func() *model.Unit { u := aToE(); u.Status = "draft"; return u },
			want: nil,
		},
		{
			name: "remote-only repo is valid",
			unit: func() *model.Unit {
				u := aToE()
				u.Repos["lib"] = model.RepoRef{Name: "lib", Remote: "git@example.com:o/lib.git"}
				return u
			},
			want: nil,
		},
		{
			name: "bad status",
			unit: func() *model.Unit { u := aToE(); u.Status = "go"; return u },
			want: []Problem{{Field: "status", Message: `status "go" is not "draft" or "ready"`}},
		},
		{
			name: "empty status",
			unit: func() *model.Unit { u := aToE(); u.Status = ""; return u },
			want: []Problem{{Field: "status", Message: `status "" is not "draft" or "ready"`}},
		},
		{
			name: "repo without path or remote",
			unit: func() *model.Unit {
				u := aToE()
				u.Repos["lib"] = model.RepoRef{Name: "lib", Base: "main"}
				return u
			},
			want: []Problem{{Field: "repos.lib", Message: `repo "lib" has neither path nor remote`}},
		},
		{
			name: "unknown repo",
			unit: func() *model.Unit { u := aToE(); u.Items["C"].Repo = "web"; return u },
			want: []Problem{{Item: "C", Field: "repo", Message: `repo "web" is not in the unit's repos`}},
		},
		{
			name: "no repo",
			unit: func() *model.Unit { u := aToE(); u.Items["C"].Repo = ""; return u },
			want: []Problem{{Item: "C", Field: "repo", Message: "no repo set"}},
		},
		{
			name: "unknown dependency",
			unit: func() *model.Unit { return unit(item("A", "Z")) },
			want: []Problem{{Item: "A", Field: "depends_on", Message: `unknown item "Z"`}},
		},
		{
			name: "unknown serial_with",
			unit: func() *model.Unit {
				u := aToE()
				u.Items["A"].SerialWith = []string{"B", "Q"}
				return u
			},
			want: []Problem{{Item: "A", Field: "serial_with", Message: `unknown item "Q"`}},
		},
		{
			name: "missing acceptance",
			unit: func() *model.Unit { u := aToE(); u.Items["D"].Spec = "## Goal\n\nno acceptance\n"; return u },
			want: []Problem{{Item: "D", Field: "spec", Message: `no "## Acceptance" heading`}},
		},
		{
			name: "missing acceptance skipped when done",
			unit: func() *model.Unit {
				u := aToE()
				u.Items["D"].Spec = ""
				u.Items["D"].Done = true
				return u
			},
			want: nil,
		},
		{
			name: "duplicate IDs",
			unit: func() *model.Unit {
				u := aToE()
				dup := item("A")
				u.Items["A2"] = dup
				return u
			},
			want: []Problem{{Item: "A", Field: "id", Message: `duplicate item ID "A" (entries A, A2)`}},
		},
		{
			name: "self cycle",
			unit: func() *model.Unit { return unit(item("A", "A")) },
			want: []Problem{{Item: "A", Field: "depends_on", Message: "dependency cycle: A -> A"}},
		},
		{
			name: "three-item cycle",
			unit: func() *model.Unit {
				return unit(item("A", "C"), item("B", "A"), item("C", "B"), item("D", "C"))
			},
			want: []Problem{{Item: "A", Field: "depends_on", Message: "dependency cycle: A -> C -> B -> A"}},
		},
		{
			name: "two separate cycles",
			unit: func() *model.Unit {
				return unit(item("A", "B"), item("B", "A"), item("X", "Y"), item("Y", "X"))
			},
			want: []Problem{
				{Item: "A", Field: "depends_on", Message: "dependency cycle: A -> B -> A"},
				{Item: "X", Field: "depends_on", Message: "dependency cycle: X -> Y -> X"},
			},
		},
		{
			name: "three problems returned together and sorted",
			unit: func() *model.Unit {
				u := aToE()
				u.Status = "started"
				u.Items["E"].DependsOn = append(u.Items["E"].DependsOn, "F")
				u.Items["B"].Spec = "nothing"
				return u
			},
			want: []Problem{
				{Field: "status", Message: `status "started" is not "draft" or "ready"`},
				{Item: "B", Field: "spec", Message: `no "## Acceptance" heading`},
				{Item: "E", Field: "depends_on", Message: `unknown item "F"`},
			},
		},
		{
			name: "same item sorted by field",
			unit: func() *model.Unit {
				u := unit(&model.Item{ID: "A", Repo: "x", DependsOn: []string{"Z"}, SerialWith: []string{"Y"}})
				return u
			},
			want: []Problem{
				{Item: "A", Field: "depends_on", Message: `unknown item "Z"`},
				{Item: "A", Field: "repo", Message: `repo "x" is not in the unit's repos`},
				{Item: "A", Field: "serial_with", Message: `unknown item "Y"`},
				{Item: "A", Field: "spec", Message: `no "## Acceptance" heading`},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := tt.unit()
			got := Check(u)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Check() =\n  %#v\nwant\n  %#v", got, tt.want)
			}
			// Deterministic across runs despite map iteration order.
			for range 20 {
				if again := Check(u); !reflect.DeepEqual(again, got) {
					t.Fatalf("Check() not deterministic: %#v then %#v", got, again)
				}
			}
		})
	}
}

func TestHasAcceptance(t *testing.T) {
	tests := []struct {
		spec string
		want bool
	}{
		{"## Acceptance", true},
		{"intro\n## Acceptance\n- x", true},
		{"intro\r\n## Acceptance\r\n- x", true},
		{"## Acceptance ##", true},
		{"  ## Acceptance  ", true},
		{"", false},
		{"# Acceptance", false},
		{"### Acceptance", false},
		{"##Acceptance", false},
		{"## Acceptance criteria", false},
		{"Acceptance", false},
		{"```\n## Acceptance\n```", false},
		{"~~~md\n## Acceptance\n~~~\n", false},
		{"```\ncode\n```\n## Acceptance", true},
	}
	for _, tt := range tests {
		if got := hasAcceptance(tt.spec); got != tt.want {
			t.Errorf("hasAcceptance(%q) = %v, want %v", tt.spec, got, tt.want)
		}
	}
}

func TestLongestChain(t *testing.T) {
	tests := []struct {
		name string
		unit *model.Unit
		want map[string]int
	}{
		{
			name: "A to E",
			unit: aToE(),
			want: map[string]int{"A": 2, "B": 2, "C": 1, "D": 1, "E": 0},
		},
		{
			name: "chain with shortcut",
			unit: unit(item("A"), item("B", "A"), item("C", "B", "A"), item("D", "C")),
			want: map[string]int{"A": 3, "B": 2, "C": 1, "D": 0},
		},
		{
			name: "unknown dependency ignored",
			unit: unit(item("A", "Z"), item("B", "A")),
			want: map[string]int{"A": 1, "B": 0},
		},
		{
			name: "empty unit",
			unit: unit(),
			want: map[string]int{},
		},
		{
			name: "nil unit",
			unit: nil,
			want: map[string]int{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LongestChain(tt.unit); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("LongestChain() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLongestChainCycleTerminates(t *testing.T) {
	u := unit(item("A", "B"), item("B", "A"), item("C", "A"))
	got := LongestChain(u)
	if len(got) != 3 {
		t.Fatalf("LongestChain() = %v, want an entry per item", got)
	}
}

func TestCheckNilUnit(t *testing.T) {
	if got := Check(nil); len(got) != 1 {
		t.Fatalf("Check(nil) = %v, want one problem", got)
	}
}

func TestProblemString(t *testing.T) {
	tests := []struct {
		p    Problem
		want string
	}{
		{Problem{Item: "A", Field: "spec", Message: "m"}, "item A: spec: m"},
		{Problem{Item: "A", Message: "m"}, "item A: m"},
		{Problem{Field: "status", Message: "m"}, "status: m"},
		{Problem{Message: "m"}, "m"},
	}
	for _, tt := range tests {
		if got := tt.p.String(); got != tt.want {
			t.Errorf("String() = %q, want %q", got, tt.want)
		}
	}
}
