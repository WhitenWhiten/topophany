package bootstrap

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"

	"github.com/WhitenWhiten/topophany/internal/secure"
)

const workerInstanceFile = ".worker-instance"

func workerInstanceMarker(m Manifest) []byte {
	return []byte(m.Service + "\n" + m.DataDir + "\n")
}

// The install directory is already locked. A worker can reuse its own
// directory, with the original outbox location, across revisions.
func checkWorkerDirectory(m Manifest) error {
	marker := filepath.Join(m.InstallDir, workerInstanceFile)
	info, err := os.Lstat(marker)
	switch {
	case err == nil:
		if !info.Mode().IsRegular() {
			return errors.New("worker instance marker must be a regular file")
		}
		actual, err := secure.ReadBounded(marker, 16<<10)
		if err != nil {
			return err
		}
		if !m.NamedWorker || !bytes.Equal(actual, workerInstanceMarker(m)) {
			return errors.New("installation directory belongs to another worker instance or outbox")
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	case m.NamedWorker:
		for _, name := range []string{"topology.json", "credentials.json", "worker-credentials.json"} {
			_, err := os.Lstat(filepath.Join(m.InstallDir, name))
			if err == nil {
				return errors.New("choose a separate installation directory for the named worker")
			}
			if !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}
