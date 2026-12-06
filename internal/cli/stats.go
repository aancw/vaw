package cli

import (
	"io/fs"
	"os"
	"path/filepath"
)

func outputMetrics(dir string) (int, int, int64) {
	files := 0
	pages := 0
	var bytes int64
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return nil
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, e := d.Info()
		if e == nil && info.Mode().IsRegular() {
			files++
			if filepath.Ext(p) == ".html" {
				pages++
			}
			bytes += info.Size()
		}
		return nil
	})
	return files, pages, bytes
}
