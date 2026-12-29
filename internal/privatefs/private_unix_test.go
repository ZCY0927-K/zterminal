//go:build !windows

package privatefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRejectPublicPermissionsAndSymlink(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "file")
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0644); err != nil {
		t.Fatal(err)
	}
	if err := Check(file); err == nil {
		t.Fatal("应拒绝公开可读文件")
	}
	if err := Protect(file); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(base, "link")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if err := Check(link); err == nil {
		t.Fatal("应拒绝符号链接")
	}
	if err := Protect(link); err == nil {
		t.Fatal("不能通过符号链接改权限")
	}
}
