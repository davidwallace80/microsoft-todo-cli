package main

import (
	"os"

	"github.com/davidwallace80/microsoft-todo-cli/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
