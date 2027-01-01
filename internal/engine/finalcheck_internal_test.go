package engine

import (
	"reflect"
	"testing"
)

func TestParseHunks(t *testing.T) {
	patch := "diff --git a/f b/f\n--- a/f\n+++ b/f\n@@ -2 +2,2 @@ func f\n-old for now\n+new\n+-- more\n@@ -9,0 +11 @@\n+--- added\n\\ No newline at end of file\n"
	want := []hunk{
		{start: 2, removed: []string{"old for now"}, added: []string{"new", "-- more"}},
		{start: 11, added: []string{"--- added"}},
	}
	if got := parseHunks(patch); !reflect.DeepEqual(got, want) {
		t.Fatalf("parseHunks = %+v, want %+v", got, want)
	}
}

func TestPhraseEdit(t *testing.T) {
	for name, tc := range map[string]struct {
		patch string
		want  bool
	}{
		"replaces a for now line":  {"@@ -3 +3 @@\n-// For now, in memory.\n+// On disk.\n", true},
		"removes a not yet line":   {"@@ -3 +2,0 @@\n-not yet done\n", true},
		"replaces other lines too": {"@@ -3,2 +3 @@\n-for now\n-other\n+x\n", false},
		"only adds":                {"@@ -3,0 +4 @@\n+for now\n", false},
		"second hunk without":      {"@@ -1 +1 @@\n-for now\n+x\n@@ -5 +5 @@\n-y\n+z\n", false},
		"no hunk (binary or mode)": {"Binary files a/x and b/x differ\n", false},
	} {
		if got := phraseEdit(tc.patch); got != tc.want {
			t.Errorf("%s: phraseEdit = %v, want %v", name, got, tc.want)
		}
	}
}
