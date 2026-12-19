package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
)

func newAPICmd(a *app) *cobra.Command {
	var method, data string
	cmd := &cobra.Command{
		Use:   "api <path>",
		Short: "Make a raw Microsoft Graph request (escape hatch)",
		Long: "Make an authenticated Microsoft Graph v1.0 request and print the JSON response.\n" +
			"path is relative to https://graph.microsoft.com/v1.0, e.g. /me/todo/lists.\n" +
			"Use -d @- to read the request body from stdin.",
		Example: "  todo api /me/todo/lists\n  todo api -X PATCH /me/todo/lists/ID/tasks/ID -d '{\"importance\":\"high\"}'",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := args[0]
			if !strings.HasPrefix(path, "/") {
				path = "/" + path
			}
			var body any
			if data != "" {
				raw := []byte(data)
				if data == "@-" {
					var err error
					if raw, err = io.ReadAll(os.Stdin); err != nil {
						return apperr.Wrap(apperr.CodeError, err, "reading stdin")
					}
				}
				if !json.Valid(raw) {
					return apperr.New(apperr.CodeUsage, "request body is not valid JSON")
				}
				body = json.RawMessage(raw)
			}
			g, err := a.graph()
			if err != nil {
				return err
			}
			res, err := g.Raw(cmd.Context(), strings.ToUpper(method), path, body)
			if err != nil {
				return err
			}
			// Always JSON: that's the only meaningful rendering of a raw response.
			if len(res) == 0 {
				return nil
			}
			var pretty any
			_ = json.Unmarshal(res, &pretty)
			enc := json.NewEncoder(a.out.Out)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(pretty); err != nil {
				return fmt.Errorf("writing output: %w", err)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&method, "method", "X", "GET", "HTTP method")
	cmd.Flags().StringVarP(&data, "data", "d", "", "JSON request body (or @- for stdin)")
	return cmd
}
