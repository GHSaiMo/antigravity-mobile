package proxy

import (
	"embed"
	"fmt"
	"path"
	"sort"
	"strings"
)

// joinEmbeddedJSFragments concatenates all `.js` files inside dir from fsys in
// ASCII lexicographical order without inserting separators, preserving byte-for-byte
// equivalence with the original single-file script while keeping source modular.
func joinEmbeddedJSFragments(fsys embed.FS, dir string) string {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		panic(fmt.Sprintf("proxy: read embedded dir %q: %v", dir, err))
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".js") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var sb strings.Builder
	for _, name := range names {
		raw, err := fsys.ReadFile(path.Join(dir, name))
		if err != nil {
			panic(fmt.Sprintf("proxy: read embedded file %q: %v", path.Join(dir, name), err))
		}
		sb.Write(raw)
	}
	return sb.String()
}
