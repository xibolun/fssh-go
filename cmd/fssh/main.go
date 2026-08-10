package main

import (
	"fmt"
	"os"

	"github.com/xibolun/fssh-go/internal/app"
)

func main() {
	if err := app.Run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "fssh:", err)
		os.Exit(app.ExitCode(err))
	}
}
