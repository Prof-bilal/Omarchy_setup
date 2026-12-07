package payload

import (
	"io/fs"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

type fileWithAttributes struct {
	fs.FileInfo
	attributes uint32
}

func (f fileWithAttributes) Sys() any {
	return &syscall.Win32FileAttributeData{FileAttributes: f.attributes}
}

func TestIsCloudPlaceholder(t *testing.T) {
	for _, tc := range []struct {
		attributes uint32
		want       bool
	}{
		{windows.FILE_ATTRIBUTE_ARCHIVE, false},
		{windows.FILE_ATTRIBUTE_OFFLINE, true},
		{windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS | windows.FILE_ATTRIBUTE_REPARSE_POINT, true},
	} {
		if got := IsCloudPlaceholder(fileWithAttributes{attributes: tc.attributes}); got != tc.want {
			t.Errorf("attributes %#x: got %v, want %v", tc.attributes, got, tc.want)
		}
	}
}
