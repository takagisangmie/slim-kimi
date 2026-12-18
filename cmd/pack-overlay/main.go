package main

import (
	"flag"
	"log"
	"path/filepath"
	"slim-kimi/internal/overlay"
)

func main() {
	in := flag.String("in", "", "base PE")
	assets := flag.String("assets", "../.assets", "asset directory")
	out := flag.String("out", "bin/slim-kimi.exe", "destination")
	flag.Parse()
	if err := overlay.Pack(*in, filepath.Join(*assets, "rg.exe"), *out); err != nil {
		log.Fatal(err)
	}
}
