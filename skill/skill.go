// Package skill holds the conflux agent skill, SKILL.md, embedded in the
// binary so `conflux skill install` can write it without the source tree.
package skill

import _ "embed"

// FileName is the name of the skill file, in the source tree and once
// installed.
const FileName = "SKILL.md"

// Content is the text of SKILL.md.
//
//go:embed SKILL.md
var Content []byte
