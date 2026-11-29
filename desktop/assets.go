package main

import "io/fs"

// frontendFS serves the embedded page from its own folder, so "/" is
// frontend/index.html.
func frontendFS() fs.FS {
	sub, err := fs.Sub(assets, "frontend")
	if err != nil {
		panic(err) // the folder is embedded at build time
	}
	return sub
}
