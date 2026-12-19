package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/internal/auth"
	"github.com/davidwallace80/microsoft-todo-cli/internal/config"
)

func newLoginCmd(a *app) *cobra.Command {
	var clientID string
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Sign in with a personal Microsoft account (device code flow)",
		Long: "Sign in with a personal Microsoft account using the device code flow.\n" +
			"A URL and code are printed to stderr (as a JSON \"device_code\" event with --json);\n" +
			"open the URL, enter the code, and login completes. Needs a human, once.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if clientID != "" {
				cfg, err := config.LoadFile()
				if err != nil {
					return apperr.Wrap(apperr.CodeError, err, "loading config")
				}
				cfg.ClientID = clientID
				if err := config.Save(cfg); err != nil {
					return apperr.Wrap(apperr.CodeError, err, "saving config")
				}
			}
			au, err := a.authenticator()
			if err != nil {
				return err
			}
			acct, err := au.Login(cmd.Context(), func(p auth.DeviceCodePrompt) {
				a.out.Event("device_code", p, p.Message)
			})
			if err != nil {
				return err
			}
			return a.out.Result(acct, func(w io.Writer) {
				fmt.Fprintf(w, "Logged in as %s\n", displayAccount(acct))
			})
		},
	}
	cmd.Flags().StringVar(&clientID, "client-id", "", "Azure app (client) ID; saved to config")
	return cmd
}

func newLogoutCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Forget the cached sign-in",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			au, err := a.authenticator()
			if err != nil {
				return err
			}
			if err := au.Logout(cmd.Context()); err != nil {
				return err
			}
			return a.out.Result(map[string]bool{"logged_out": true}, func(w io.Writer) {
				fmt.Fprintln(w, "Logged out")
			})
		},
	}
}

type whoami struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
	Email    string `json:"email"`
}

func newWhoamiCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Show the signed-in account (verifies the session works)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			g, err := a.graph()
			if err != nil {
				return err
			}
			u, err := g.Me(cmd.Context())
			if err != nil {
				return err
			}
			res := whoami{ID: u.ID, Name: u.DisplayName, Username: u.UserPrincipalName, Email: u.Mail}
			return a.out.Result(res, func(w io.Writer) {
				fmt.Fprintln(w, displayAccount(auth.Account{Name: res.Name, Username: res.Username}))
			})
		},
	}
}

func displayAccount(acct auth.Account) string {
	if acct.Name != "" && acct.Username != "" {
		return fmt.Sprintf("%s <%s>", acct.Name, acct.Username)
	}
	if acct.Username != "" {
		return acct.Username
	}
	return acct.Name
}
