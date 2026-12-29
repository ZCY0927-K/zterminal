package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeletionPlanDeepestFirst(t *testing.T) {
	source := map[string]syncItem{
		"keep": {version: "same"},
	}
	destination := map[string]syncItem{
		"keep":    {version: "same"},
		"extra":   {directory: true},
		"extra/a": {directory: true},
		"extra/a/file": {
			version: "test",
		},
	}
	plan := deletionPlan(source, destination)
	if len(plan) != 3 || plan[0] != "extra/a/file" ||
		plan[1] != "extra/a" || plan[2] != "extra" {
		t.Fatal("删除顺序必须从子条目到父目录，且保留源端已有条目")
	}
}

func TestDeleteFileVersionAndEmptyDirectory(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "extra")
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(directory, "file")
	data := []byte("original")
	if err := os.WriteFile(target, data, 0600); err != nil {
		t.Fatal(err)
	}
	old := syncItem{version: contentVersion(data), size: int64(len(data))}

	if err := removeLocalPlanned(root, "extra", syncItem{directory: true}); err == nil {
		t.Fatal("不能删除非空目录")
	}
	if err := removeLocalPlanned(root, "extra/file", old); err != nil {
		t.Fatal(err)
	}
	if err := removeLocalPlanned(root, "extra", syncItem{directory: true}); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteRejectsModifiedFile(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "file")
	old := syncItem{version: contentVersion([]byte("old")), size: 3}
	if err := os.WriteFile(target, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := removeLocalPlanned(root, "file", old); err == nil {
		t.Fatal("不能删除版本已变化的文件")
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "new" {
		t.Fatal("新内容必须保留")
	}
}

func TestDeleteRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := removeLocalPlanned(root, "link", syncItem{}); err == nil {
		t.Fatal("不能通过符号链接删除")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("目录外文件被影响")
	}
}

func TestSourceSnapshotChanges(t *testing.T) {
	a := map[string]syncItem{"file": {version: "old", size: 3}}
	b := map[string]syncItem{"file": {version: "new", size: 3}}
	if sameSnapshot(a, b) {
		t.Fatal("必须检测内容变化")
	}
	b = map[string]syncItem{
		"file": {version: "old", size: 3},
		"new":  {directory: true},
	}
	if sameSnapshot(a, b) {
		t.Fatal("必须检测新增条目")
	}
	if !sameSnapshot(a, a) {
		t.Fatal("相同快照应匹配")
	}
}
