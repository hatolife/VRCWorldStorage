package thumbnails

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hatolife/VRCWorldStorage/internal/safepath"
)

// Only the exact world and URL that returned HTTP 404 are marked. A later
// observation with a new URL is eligible immediately. The empty cache entry
// contains neither the original URL nor a world ID. A manual retry is allowed.
func missingPath(root, id, url string) string {
	key := sha256.Sum256([]byte(id + "\n" + url))
	return filepath.Join(root, "data", "cache", "thumbnail-404", fmt.Sprintf("%x", key))
}

func PreviouslyMissing(root, id, url string) bool {
	if url == "" {
		return false
	}
	path := missingPath(root, id, url)
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() == 0 && safepath.Check(path) == nil
}

func rememberMissing(root, id, url string) error {
	path := missingPath(root, id, url)
	if err := safepath.EnsureDir(filepath.Dir(path)); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if os.IsExist(err) && PreviouslyMissing(root, id, url) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}
