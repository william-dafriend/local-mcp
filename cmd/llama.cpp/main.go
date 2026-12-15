package main

import (
	"github.com/william-dafriend/local-mcp/internal/app"
	"os"
)

func main() {
	os.Exit(app.Main(config()))
}
