package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelpAndVersion(t *testing.T) {
	for _, command := range []string{"help", "version"} {
		var out, errOut bytes.Buffer
		if err := run([]string{command}, &out, &errOut); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "Zecery Terminal") {
			t.Fatal("缺少工具名称")
		}
	}
}

func TestInvalidCommands(t *testing.T) {
	for _, args := range [][]string{
		{"unknown"}, {"version", "extra"}, {"init"},
		{"init", "--dir", ""}, {"init", "--dir", ".", "extra"},
	} {
		var out, errOut bytes.Buffer
		if err := run(args, &out, &errOut); err == nil {
			t.Fatalf("应拒绝参数：%v", args)
		}
	}
}

func TestDirectWorkspaceAndPreserveFiles(t *testing.T) {
	target := filepath.Join(t.TempDir(), "coderepo")
	got, created, err := initWorkspace(target)
	if err != nil || !created || got != target {
		t.Fatalf("创建精确路径失败：%v", err)
	}
	if _, err := os.Lstat(filepath.Join(target, "zterminal")); !os.IsNotExist(err) {
		t.Fatal("不能额外创建 zterminal 子目录")
	}
	file := filepath.Join(target, "keep.txt")
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	_, created, err = initWorkspace(target)
	if err != nil || created {
		t.Fatal("重复初始化异常")
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "keep" {
		t.Fatal("原有内容被修改")
	}
}

func TestRejectMissingParentFileAndRoot(t *testing.T) {
	base := t.TempDir()
	if _, _, err := initWorkspace(filepath.Join(base, "missing", "work")); err == nil {
		t.Fatal("应拒绝不存在的父目录")
	}
	target := filepath.Join(base, "file")
	if err := os.WriteFile(target, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := initWorkspace(target); err == nil {
		t.Fatal("应拒绝文件目标")
	}
	if _, _, err := initWorkspace("/"); err == nil {
		t.Fatal("应拒绝根目录")
	}
}

func TestRejectSymlinks(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "link")
	if err := os.Symlink(t.TempDir(), target); err != nil {
		t.Fatal(err)
	}
	if _, _, err := initWorkspace(target); err == nil {
		t.Fatal("应拒绝目标符号链接")
	}
	if _, _, err := initWorkspace(filepath.Join(target, "work")); err == nil {
		t.Fatal("应拒绝上级符号链接")
	}
}

func TestSourceProjectAndChildWorkspace(t *testing.T) {
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "go.mod"), []byte("module example"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := initWorkspace(project); err == nil {
		t.Fatal("不能使用源码项目本身")
	}
	target := filepath.Join(project, "coderepo")
	if got, created, err := initWorkspace(target); err != nil || !created || got != target {
		t.Fatalf("应允许源码项目下的独立同步子目录：%v", err)
	}
}
