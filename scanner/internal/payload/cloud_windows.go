package payload

import (
	"io/fs"
	"syscall"

	"golang.org/x/sys/windows"
)

// IsCloudPlaceholder checks metadata without opening the file for reading.
func IsCloudPlaceholder(info fs.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&(windows.FILE_ATTRIBUTE_OFFLINE|windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS) != 0
}
