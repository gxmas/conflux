// Package graph checks a work unit's item graph and computes the
// scheduling data derived from it. Every function is pure: no I/O.
package graph

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/gxmas/conflux/internal/model"
)

// Problem is one thing wrong with a unit. Item is empty for problems that
// belong to the unit itself (status, repos).
type Problem struct {
	Item, Field, Message string
}

// String formats the problem for a one-message list of problems.
func (p Problem) String() string {
	switch {
	case p.Item != "" && p.Field != "":
		return fmt.Sprintf("item %s: %s: %s", p.Item, p.Field, p.Message)
	case p.Item != "":
		return fmt.Sprintf("item %s: %s", p.Item, p.Message)
	case p.Field != "":
		return fmt.Sprintf("%s: %s", p.Field, p.Message)
	}
	return p.Message
}

// Check returns every problem in u at once, sorted by item ID, then field,
// then message. Unit-level problems (empty Item) come first. A nil or empty
// result means the unit can start.
func Check(u *model.Unit) []Problem {
	if u == nil {
		return []Problem{{Field: "unit", Message: "no unit"}}
	}
	var ps []Problem
	add := func(item, field, format string, args ...any) {
		ps = append(ps, Problem{Item: item, Field: field, Message: fmt.Sprintf(format, args...)})
	}

	if u.Status != "draft" && u.Status != "ready" {
		add("", "status", "status %q is not \"draft\" or \"ready\"", u.Status)
	}

	for _, name := range sortedKeys(u.Repos) {
		r := u.Repos[name]
		if r.Path == "" && r.Remote == "" {
			add("", "repos."+name, "repo %q has neither path nor remote", name)
		}
	}

	ids := sortedKeys(u.Items)

	// Duplicate IDs: two entries of the map carrying the same Item.ID.
	byID := map[string][]string{}
	for _, key := range ids {
		if it := u.Items[key]; it != nil {
			byID[it.ID] = append(byID[it.ID], key)
		}
	}
	for _, id := range sortedKeys(byID) {
		if keys := byID[id]; len(keys) > 1 {
			add(id, "id", "duplicate item ID %q (entries %s)", id, strings.Join(keys, ", "))
		}
	}

	for _, id := range ids {
		it := u.Items[id]
		if it == nil {
			add(id, "id", "item has no content")
			continue
		}
		if it.Repo == "" {
			add(id, "repo", "no repo set")
		} else if _, ok := u.Repos[it.Repo]; !ok {
			add(id, "repo", "repo %q is not in the unit's repos", it.Repo)
		}
		for _, dep := range it.DependsOn {
			if _, ok := u.Items[dep]; !ok {
				add(id, "depends_on", "unknown item %q", dep)
			}
		}
		for _, s := range it.SerialWith {
			if _, ok := u.Items[s]; !ok {
				add(id, "serial_with", "unknown item %q", s)
			}
		}
		if !it.Done && !hasAcceptance(it.Spec) {
			add(id, "spec", "no \"## Acceptance\" heading")
		}
	}

	for _, cycle := range cycles(u) {
		add(cycle[0], "depends_on", "dependency cycle: %s", strings.Join(append(cycle, cycle[0]), " -> "))
	}

	SortProblems(ps)
	return ps
}

// SortProblems sorts ps in place by item ID, then field, then message, so
// unit-level problems (empty Item) come first. The sort is stable.
func SortProblems(ps []Problem) {
	sort.SliceStable(ps, func(i, j int) bool {
		a, b := ps[i], ps[j]
		if a.Item != b.Item {
			return a.Item < b.Item
		}
		if a.Field != b.Field {
			return a.Field < b.Field
		}
		return a.Message < b.Message
	})
}

// LongestChain returns, for each item, the number of items on the longest
// path of dependents below it: 0 for an item nothing depends on. Unknown
// dependencies are ignored. On a cycle the result is finite but not
// meaningful; Check reports the cycle.
func LongestChain(u *model.Unit) map[string]int {
	out := map[string]int{}
	if u == nil {
		return out
	}
	dependents := dependentsOf(u)
	const (
		unseen = iota
		visiting
		finished
	)
	state := map[string]int{}
	var visit func(id string) int
	visit = func(id string) int {
		switch state[id] {
		case finished:
			return out[id]
		case visiting:
			return 0 // cycle: cut it here
		}
		state[id] = visiting
		best := 0
		for _, d := range dependents[id] {
			if n := 1 + visit(d); n > best {
				best = n
			}
		}
		state[id] = finished
		out[id] = best
		return best
	}
	for _, id := range sortedKeys(u.Items) {
		visit(id)
	}
	return out
}

// dependentsOf maps each item ID to the sorted IDs of the items that depend
// on it. Dependencies on unknown items are dropped.
func dependentsOf(u *model.Unit) map[string][]string {
	m := map[string][]string{}
	for _, id := range sortedKeys(u.Items) {
		it := u.Items[id]
		if it == nil {
			continue
		}
		for _, dep := range uniq(it.DependsOn) {
			if _, ok := u.Items[dep]; ok {
				m[dep] = append(m[dep], id)
			}
		}
	}
	return m
}

// cycles returns one dependency cycle per strongly connected component that
// has a cycle (including an item depending on itself). Each cycle starts at
// its smallest ID; cycles are sorted by that ID.
func cycles(u *model.Unit) [][]string {
	deps := map[string][]string{}
	for id, it := range u.Items {
		if it == nil {
			continue
		}
		var known []string
		for _, d := range uniq(it.DependsOn) {
			if _, ok := u.Items[d]; ok {
				known = append(known, d)
			}
		}
		sort.Strings(known)
		deps[id] = known
	}

	// Tarjan's strongly connected components.
	index := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var comps [][]string
	next := 0
	var strong func(v string)
	strong = func(v string) {
		index[v], low[v] = next, next
		next++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range deps[v] {
			if _, seen := index[w]; !seen {
				strong(w)
				low[v] = min(low[v], low[w])
			} else if onStack[w] {
				low[v] = min(low[v], index[w])
			}
		}
		if low[v] == index[v] {
			var comp []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				comp = append(comp, w)
				if w == v {
					break
				}
			}
			comps = append(comps, comp)
		}
	}
	for _, id := range sortedKeys(u.Items) {
		if _, seen := index[id]; !seen {
			strong(id)
		}
	}

	var out [][]string
	for _, comp := range comps {
		sort.Strings(comp)
		start := comp[0]
		if len(comp) == 1 && !slices.Contains(deps[start], start) {
			continue
		}
		in := map[string]bool{}
		for _, c := range comp {
			in[c] = true
		}
		out = append(out, findCycle(start, deps, in))
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// findCycle returns a path start -> ... that leads back to start, staying
// inside the component in. Neighbours are tried in sorted order, so the
// result is deterministic.
func findCycle(start string, deps map[string][]string, in map[string]bool) []string {
	seen := map[string]bool{}
	var path []string
	var walk func(v string) bool
	walk = func(v string) bool {
		path = append(path, v)
		seen[v] = true
		for _, w := range deps[v] {
			if w == start {
				return true
			}
			if in[w] && !seen[w] && walk(w) {
				return true
			}
		}
		path = path[:len(path)-1]
		return false
	}
	walk(start)
	return path
}

// hasAcceptance reports whether spec has a level-2 heading "Acceptance",
// outside fenced code blocks.
func hasAcceptance(spec string) bool {
	fence := ""
	for _, line := range strings.Split(spec, "\n") {
		t := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:3]
			continue
		}
		rest, ok := strings.CutPrefix(t, "##")
		if !ok || rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		// A closing sequence of #s is allowed: "## Acceptance ##".
		if strings.TrimSpace(strings.TrimRight(rest, "# \t")) == "Acceptance" {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func uniq(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}
