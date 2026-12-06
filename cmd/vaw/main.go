package main

import (
	"fmt"
	"github.com/aancw/vaw/internal/cli"
	"os"
)

var version = "dev"

func main() {
	if err := cli.Execute(version); err != nil {
		fmt.Fprintln(os.Stderr, "vaw:", err)
		os.Exit(1)
	}
}
