package main

import (
	"fmt"
	"os"

	"github.com/aancw/vaw/internal/cli"
)

var version = "dev"

func main() {
	if err := cli.Execute(version); err != nil {
		fmt.Fprintln(os.Stderr, "vaw:", err)
		os.Exit(1)
	}
}
