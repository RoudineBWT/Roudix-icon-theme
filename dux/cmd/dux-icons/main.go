package main

import (
	"os"

	duxicons "github.com/duxlabs-dev/dux-icons"
)

func main() {
	os.Exit(duxicons.Main(os.Args[1:], os.Environ(), os.Stdout, os.Stderr))
}
