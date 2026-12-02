//go:build js && wasm

package secure

import "errors"

// The browser preview has no writable filesystem. Fail closed if a browser
// build reaches a file-lock path.
func Lock(_ string) (func() error, error) {
	return nil, errors.New("file locks are unavailable in the browser preview")
}
