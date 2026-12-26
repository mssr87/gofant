//go:build ignore

// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"log"
	"os"

	"github.com/mssr87/gofant/pfantio"
)

func main() {
	version := flag.String("version", "", "exact version of the source object (include the quotes for an HTTP ETag)")
	flag.Parse()
	if flag.NArg() != 1 || *version == "" {
		log.Fatal("usage: write-moo-index -version SOURCE_VERSION grid.moo > grid.moo.index")
	}
	file, err := os.Open(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		log.Fatal(err)
	}
	if err := pfantio.WriteMOOHeaderIndex(os.Stdout, file, info.Size(), *version); err != nil {
		log.Fatal(err)
	}
}
