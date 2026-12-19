package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/internal/config"
)

func newConfigCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show or change settings (" + strings.Join(config.KeyNames(), ", ") + ")",
	}

	checkKey := func(key string) error {
		if _, ok := config.Keys[key]; !ok {
			return apperr.New(apperr.CodeUsage, "unknown config key %q (valid: %s)", key, strings.Join(config.KeyNames(), ", "))
		}
		return nil
	}

	get := &cobra.Command{
		Use:   "get [key]",
		Short: "Show effective settings (environment variables override the file)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return apperr.Wrap(apperr.CodeError, err, "loading config")
			}
			keys := config.KeyNames()
			if len(args) == 1 {
				if err := checkKey(args[0]); err != nil {
					return err
				}
				keys = args
			}
			vals := map[string]string{}
			for _, k := range keys {
				vals[k] = *config.Keys[k].Ptr(cfg)
			}
			return a.out.Result(vals, func(w io.Writer) {
				if len(args) == 1 {
					fmt.Fprintln(w, vals[args[0]])
					return
				}
				for _, k := range keys {
					fmt.Fprintf(w, "%s = %s\n", k, vals[k])
				}
			})
		},
	}

	set := &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Save a setting to the config file",
		Args:  cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			return updateConfig(a, args[0], args[1], checkKey)
		},
	}

	unset := &cobra.Command{
		Use:   "unset <key>",
		Short: "Remove a setting from the config file",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return updateConfig(a, args[0], "", checkKey)
		},
	}

	path := &cobra.Command{
		Use:   "path",
		Short: "Print the config file path",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			p, err := config.Path()
			if err != nil {
				return apperr.Wrap(apperr.CodeError, err, "locating config")
			}
			return a.out.Result(map[string]string{"path": p}, func(w io.Writer) { fmt.Fprintln(w, p) })
		},
	}

	cmd.AddCommand(get, set, unset, path)
	return cmd
}

func updateConfig(a *app, key, value string, checkKey func(string) error) error {
	if err := checkKey(key); err != nil {
		return err
	}
	cfg, err := config.LoadFile()
	if err != nil {
		return apperr.Wrap(apperr.CodeError, err, "loading config")
	}
	*config.Keys[key].Ptr(cfg) = value
	if err := config.Save(cfg); err != nil {
		return apperr.Wrap(apperr.CodeError, err, "saving config")
	}
	if env := config.Keys[key].Env; os.Getenv(env) != "" {
		fmt.Fprintf(a.out.Err, "warning: %s is set and overrides the saved value\n", env)
	}
	return a.out.Result(map[string]string{key: value}, func(w io.Writer) {
		if value == "" {
			fmt.Fprintf(w, "%s unset\n", key)
		} else {
			fmt.Fprintf(w, "%s = %s\n", key, value)
		}
	})
}
