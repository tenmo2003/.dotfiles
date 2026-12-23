// Package plugin holds the files that make agents without command hooks report to slarm.
package plugin

import "embed"

//go:embed omp.ts opencode.js
var files embed.FS

var names = map[string]string{"omp": "omp.ts", "opencode": "opencode.js"}

func For(agent string) (source string, ok bool) {
	data, err := files.ReadFile(names[agent])
	return string(data), err == nil
}
