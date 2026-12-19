// Package skills embeds the Claude Code skill shipped with todo, so the
// binary can install a copy that matches its own version.
package skills

import _ "embed"

// Name is the skill's directory name under a skills folder.
const Name = "microsoft-todo"

// SKILL is the content of microsoft-todo/SKILL.md.
//
//go:embed microsoft-todo/SKILL.md
var SKILL string
