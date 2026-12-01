package bootstrap

import (
	"context"
)

// RestrictPrivateDirectory protects a newly created temporary directory before
// writing secrets into it. The caller must own the directory and must not use
// this to change permissions on arbitrary existing user data.
func RestrictPrivateDirectory(ctx context.Context, path string) error {
	return restrictPrivateDirectory(ctx, path)
}
