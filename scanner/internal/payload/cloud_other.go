//go:build !windows

package payload

import "io/fs"

func IsCloudPlaceholder(fs.FileInfo) bool { return false }
