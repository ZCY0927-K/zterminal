package privatefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProtectDirectoryAndFile(t *testing.T) {
	base := t.TempDir()
	directory := filepath.Join(base, "private")
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := Protect(directory); err != nil {
		t.Fatal(err)
	}
	if err := Check(directory); err != nil {
		t.Fatal(err)
	}

	filename := filepath.Join(directory, "test")
	// 仅使用虚构内容，不含真实凭据。
	if err := os.WriteFile(filename, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Protect(filename); err != nil {
		t.Fatal(err)
	}
	if err := Check(filename); err != nil {
		t.Fatal(err)
	}
}

func TestMissingPath(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "missing")
	if err := Check(filename); !os.IsNotExist(err) {
		t.Fatalf("应返回不存在错误：%v", err)
	}
	if err := Protect(filename); !os.IsNotExist(err) {
		t.Fatalf("不能隐式创建文件：%v", err)
	}
}
