package main

import (
	"os"

	"microsoft-todo-cli/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
