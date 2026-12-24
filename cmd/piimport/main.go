// Command piimport unpacks the game from a GOG installer, a GOG installation, a
// CD image or a folder, as the app does at its first start, for the tests and
// tools.
package main

import (
	"log"
	"os"

	"pinballillusions/internal/install"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) != 3 {
		log.Fatal("usage: piimport SOURCE OUTDIR")
	}
	if err := install.Import(os.Args[1], os.Args[2]); err != nil {
		log.Fatal(err)
	}
}
