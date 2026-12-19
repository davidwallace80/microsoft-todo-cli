package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/davidwallace80/microsoft-todo-cli/internal/resolve"
)

func newListsCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "lists",
		Short: "Show all task lists",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			g, err := a.graph()
			if err != nil {
				return err
			}
			lists, err := a.allLists(cmd.Context(), g)
			if err != nil {
				return err
			}
			cfg, err := a.config()
			if err != nil {
				return err
			}
			var defaultID string
			if d, err := resolve.List(lists, "", cfg.DefaultList); err == nil {
				defaultID = d.ID
			}
			views := make([]ListView, len(lists))
			for i, l := range lists {
				views[i] = listView(l, l.ID == defaultID)
			}
			return a.out.Result(views, func(w io.Writer) {
				for _, v := range views {
					marks := ""
					if v.IsDefault {
						marks += " (default)"
					}
					if v.IsShared {
						marks += " (shared)"
					}
					fmt.Fprintf(w, "%s%s\n", v.Name, marks)
				}
			})
		},
	}
}
