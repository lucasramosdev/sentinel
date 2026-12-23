package main

import (
	"os"

	"github.com/lucasramosdev/sentinel/internal/sentinel"
)

func main() {
	os.Exit(sentinel.Run(os.Args[1:]))
}
