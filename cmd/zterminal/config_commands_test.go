package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zecery.local/zterminal/internal/config"
)

func TestInitRegistersExactWorkspace(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "settings"))
	target := filepath.Join(base, "coderepo")
	var out, errOut bytes.Buffer
	args := []string{"init", "--dir", target}

	if err := run(args, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	filename, err := config.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(filename)
	if err != nil || c.Workspace != target {
		t.Fatalf("配置没有保存精确路径：%v", err)
	}
	file := filepath.Join(target, "keep")
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(args, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "keep" {
		t.Fatal("重复登记修改了已有文件")
	}
	out.Reset()
	if err := run([]string{"config"}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), target) {
		t.Fatal("config 未显示工作区")
	}
}

func TestInitRejectsSwitchingWorkspace(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "settings"))
	a, b := filepath.Join(base, "a"), filepath.Join(base, "b")
	var out, errOut bytes.Buffer

	if err := run([]string{"init", "--dir", a}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"init", "--dir", b}, &out, &errOut); err == nil {
		t.Fatal("不能静默切换工作区")
	}
	if _, err := os.Lstat(b); !os.IsNotExist(err) {
		t.Fatal("拒绝切换后不能创建新工作区")
	}
	if err := run([]string{"init", "--dir", a, "--server", "https://example.com"},
		&out, &errOut); err == nil {
		t.Fatal("不能静默切换服务器")
	}
}

func TestInitRejectsConfigInsideWorkspace(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "coderepo")
	t.Setenv("XDG_CONFIG_HOME", target)
	var out, errOut bytes.Buffer
	if err := run([]string{"init", "--dir", target}, &out, &errOut); err == nil {
		t.Fatal("配置不能放进同步工作区")
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("拒绝后不应创建工作区")
	}
}

func TestConfigRequiresInitialization(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var out, errOut bytes.Buffer
	if err := run([]string{"config"}, &out, &errOut); err == nil {
		t.Fatal("缺少配置时应报错")
	}
}

func TestPrepareConfigDirectoryRejectsSymlink(t *testing.T) {
	base := t.TempDir()
	link := filepath.Join(base, "link")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	if err := prepareConfigDirectory(filepath.Join(link, "zterminal")); err == nil {
		t.Fatal("应拒绝配置路径符号链接")
	}
}
