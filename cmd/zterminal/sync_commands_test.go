package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSyncScanLocal(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	data := []byte("你好\n")
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), data, 0600); err != nil {
		t.Fatal(err)
	}

	items, err := scanLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || !items["empty"].directory {
		t.Fatal("没有保留文件和空目录")
	}
	file := items["hello.txt"]
	if file.size != int64(len(data)) || file.version != contentVersion(data) {
		t.Fatal("文件大小或版本错误")
	}
}

func TestSyncRejectsUnsafePaths(t *testing.T) {
	root := t.TempDir()
	for _, relative := range []string{
		"../outside", "/outside", "a/../../outside",
		"a\\b", "a//b", "a/\x00b",
	} {
		if _, err := localPath(root, relative); err == nil {
			t.Fatalf("应拒绝路径：%q", relative)
		}
	}

	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := scanLocal(root); err == nil {
		t.Fatal("应拒绝符号链接")
	}
}

func TestSyncRejectsHardLinks(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first")
	if err := os.WriteFile(first, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, filepath.Join(root, "second")); err != nil {
		t.Fatal(err)
	}
	if _, err := scanLocal(root); err == nil {
		t.Fatal("应拒绝多重硬链接")
	}
}

func TestSyncDownloadSaveAndConflict(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "hello.txt")

	if err := saveDownloaded(root, "hello.txt", nil, []byte("first")); err != nil {
		t.Fatal(err)
	}
	old := syncItem{version: contentVersion([]byte("first")), size: 5}

	if err := saveDownloaded(root, "hello.txt", nil, []byte("overwrite")); err == nil {
		t.Fatal("新建条件不能覆盖已有文件")
	}
	if err := saveDownloaded(root, "hello.txt", &old, []byte("second")); err != nil {
		t.Fatal(err)
	}
	if err := saveDownloaded(root, "hello.txt", &old, []byte("stale")); err == nil {
		t.Fatal("过期版本不能覆盖新内容")
	}

	data, err := os.ReadFile(target)
	if err != nil || string(data) != "second" {
		t.Fatal("冲突后文件内容被改变")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 {
		t.Fatal("保存后有临时文件残留")
	}
}

func TestSyncDoesNotScanParent(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "coderepo")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "credentials.json"),
		[]byte("outside-workspace"), 0600); err != nil {
		t.Fatal(err)
	}
	items, err := scanLocal(root)
	if err != nil || len(items) != 0 {
		t.Fatal("不能扫描工作区外的内容")
	}
}
