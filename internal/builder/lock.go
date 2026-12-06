package builder

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

func acquireBuildLock(out string) (func(), error) {
	if e := os.MkdirAll(filepath.Dir(out), 0755); e != nil {
		return nil, e
	}
	key := sha256.Sum256([]byte(out))
	p := filepath.Join(filepath.Dir(out), fmt.Sprintf(".vaw-build-%x.lock", key[:10]))
	if e := os.Mkdir(p, 0700); e != nil {
		if os.IsExist(e) {
			return nil, fmt.Errorf("another build holds %s; if a previous process crashed, confirm it has stopped before removing that empty lock directory", p)
		}
		return nil, e
	}
	return func() { _ = os.Remove(p) }, nil
}
