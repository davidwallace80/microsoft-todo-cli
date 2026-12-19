package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/skills"
)

// skillMarker marks a SKILL.md written by `todo skill install`, so install and
// uninstall never overwrite or delete a file the user wrote or edited by hand.
const skillMarker = "<!-- installed by `todo skill install`; reinstall to update -->"

// SkillResult is the JSON result of skill install/uninstall.
type SkillResult struct {
	Path   string `json:"path"`
	Action string `json:"action"` // installed | updated | unchanged | removed | absent
}

func newSkillCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Install the Claude Code skill for this CLI",
		Long: "Manage the Claude Code skill that teaches Claude to use todo.\n" +
			"The skill is built into this binary, so reinstalling after an upgrade keeps it in step.",
	}
	var dir string
	var project, force bool
	target := func() (string, error) {
		d, err := skillsDir(dir, project)
		if err != nil {
			return "", err
		}
		return filepath.Join(d, skills.Name, "SKILL.md"), nil
	}
	addFlags := func(c *cobra.Command) {
		c.Flags().StringVar(&dir, "dir", "", "skills directory (default ~/.claude/skills, or $CLAUDE_CONFIG_DIR/skills)")
		c.Flags().BoolVar(&project, "project", false, "use ./.claude/skills (this project only) instead")
		c.Flags().BoolVar(&force, "force", false, "replace or remove a SKILL.md not written by todo")
	}

	install := &cobra.Command{
		Use:   "install",
		Short: "Install or update the skill (default: for all projects)",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			p, err := target()
			if err != nil {
				return err
			}
			want := skills.SKILL + "\n" + skillMarker + "\n"
			action := "installed"
			old, err := os.ReadFile(p)
			switch {
			case err == nil && string(old) == want:
				action = "unchanged"
			case err == nil && !strings.Contains(string(old), skillMarker) && !force:
				return apperr.New(apperr.CodeError, "%s exists and wasn't installed by todo; use --force to replace it", p)
			case err == nil:
				action = "updated"
			case !errors.Is(err, fs.ErrNotExist):
				return apperr.Wrap(apperr.CodeError, err, "reading %s", p)
			}
			if action != "unchanged" {
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					return apperr.Wrap(apperr.CodeError, err, "creating %s", filepath.Dir(p))
				}
				if err := os.WriteFile(p, []byte(want), 0o644); err != nil {
					return apperr.Wrap(apperr.CodeError, err, "writing %s", p)
				}
			}
			res := SkillResult{Path: p, Action: action}
			return a.out.Result(res, func(w io.Writer) {
				fmt.Fprintf(w, "Skill %s: %s\n", action, p)
				if action == "installed" {
					fmt.Fprintln(w, "Start a new Claude Code session to pick it up.")
				}
			})
		},
	}
	addFlags(install)

	uninstall := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove the installed skill",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			p, err := target()
			if err != nil {
				return err
			}
			res := SkillResult{Path: p, Action: "removed"}
			old, err := os.ReadFile(p)
			switch {
			case errors.Is(err, fs.ErrNotExist):
				res.Action = "absent"
			case err != nil:
				return apperr.Wrap(apperr.CodeError, err, "reading %s", p)
			case !strings.Contains(string(old), skillMarker) && !force:
				return apperr.New(apperr.CodeError, "%s wasn't installed by todo; use --force to remove it", p)
			default:
				if err := os.Remove(p); err != nil {
					return apperr.Wrap(apperr.CodeError, err, "removing %s", p)
				}
				_ = os.Remove(filepath.Dir(p)) // only succeeds if now empty
			}
			return a.out.Result(res, func(w io.Writer) {
				if res.Action == "absent" {
					fmt.Fprintf(w, "Skill not installed at %s\n", p)
				} else {
					fmt.Fprintf(w, "Skill removed: %s\n", p)
				}
			})
		},
	}
	addFlags(uninstall)

	show := &cobra.Command{
		Use:   "show",
		Short: "Print the skill (SKILL.md) built into this binary",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			_, err := io.WriteString(a.out.Out, skills.SKILL)
			return err
		},
	}

	cmd.AddCommand(install, uninstall, show)
	return cmd
}

// skillsDir picks where skills live: --dir, ./.claude/skills with --project,
// else $CLAUDE_CONFIG_DIR/skills, else ~/.claude/skills.
func skillsDir(dir string, project bool) (string, error) {
	switch {
	case dir != "" && project:
		return "", apperr.New(apperr.CodeUsage, "--dir and --project can't be combined")
	case dir != "":
		return dir, nil
	case project:
		wd, err := os.Getwd()
		if err != nil {
			return "", apperr.Wrap(apperr.CodeError, err, "finding current directory")
		}
		return filepath.Join(wd, ".claude", "skills"), nil
	}
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "skills"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", apperr.Wrap(apperr.CodeError, err, "finding home directory")
	}
	return filepath.Join(home, ".claude", "skills"), nil
}
