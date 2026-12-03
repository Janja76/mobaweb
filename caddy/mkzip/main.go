// mkzip DIR PATH VERSION OUT: a Go module zip from a source folder, exactly as
// the Go proxy makes it (golang.org/x/mod/zip). napravi.sh uses it for modules
// whose zip proxy.golang.org serves from a host the release environment can't
// reach; go then checks the zip against go.sum, so a wrong one never builds.
package main

import (
	"os"

	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"
)

func main() {
	f, err := os.Create(os.Args[4])
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := zip.CreateFromDir(f, module.Version{Path: os.Args[2], Version: os.Args[3]}, os.Args[1]); err != nil {
		panic(err)
	}
}
