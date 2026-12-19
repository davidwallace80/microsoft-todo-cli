// Package output renders results for humans or as JSON for agents.
// Data goes to Out (stdout); errors and diagnostics go to Err (stderr).
package output

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
)

// Printer writes command output.
type Printer struct {
	JSON  bool
	Out   io.Writer
	Err   io.Writer
	Style Style // colour for human output; off for JSON and non-terminals
}

// Result prints v as JSON in JSON mode, otherwise calls human to print text.
func (p *Printer) Result(v any, human func(w io.Writer)) error {
	if p.JSON {
		enc := json.NewEncoder(p.Out)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(v)
	}
	human(p.Out)
	return nil
}

// Event writes a JSON line to stderr in JSON mode, or text otherwise. It is
// for things an agent may need to act on mid-command, such as a device code.
func (p *Printer) Event(name string, v any, text string) {
	if p.JSON {
		b, _ := json.Marshal(map[string]any{"event": name, "data": v})
		fmt.Fprintln(p.Err, string(b))
		return
	}
	fmt.Fprintln(p.Err, text)
}

type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// Error prints err to stderr and returns the process exit code.
func (p *Printer) Error(err error) int {
	e := apperr.From(err)
	if p.JSON {
		var env errorEnvelope
		env.Error.Code = e.Code
		env.Error.Message = e.Error()
		enc := json.NewEncoder(p.Err)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(env)
	} else {
		fmt.Fprintln(p.Err, "error:", e.Error())
	}
	return e.Exit()
}
