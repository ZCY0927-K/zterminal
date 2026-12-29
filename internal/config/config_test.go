package config

import (
	"os"
	"path/filepath"
	"testing"
)

func validConfig(parent string) Config {
	return Config{
		Version:   1,
		Server:    DefaultServer,
		Workspace: filepath.Join(parent, "zterminal"),
	}
}

func TestSaveLoadAndPermissions(t *testing.T) {
	directory := t.TempDir()
	if err := os.Chmod(directory, 0700); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(directory, "config.json")
	want := validConfig(t.TempDir())

	if err := Save(filename, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(filename)
	if err != nil || got != want {
		t.Fatalf("配置不一致：%v", err)
	}
	info, err := os.Stat(filename)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("配置文件权限不是 600")
	}

	want.Server = "https://example.com"
	if err := Save(filename, want); err != nil {
		t.Fatal(err)
	}
	got, err = Load(filename)
	if err != nil || got != want {
		t.Fatal("更新配置失败")
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 {
		t.Fatal("出现临时文件残留")
	}
}

func TestRejectInvalidConfiguration(t *testing.T) {
	for _, server := range []string{
		"http://example.com",
		"https://user:password@example.com",
		"https://example.com/api",
		"https://example.com?token=x",
		"https://example.com#fragment",
	} {
		c := validConfig(t.TempDir())
		c.Server = server
		if c.Validate() == nil {
			t.Fatalf("应拒绝地址：%s", server)
		}
	}

	c := validConfig(t.TempDir())
	c.Workspace = "relative/zterminal"
	if c.Validate() == nil {
		t.Fatal("应拒绝相对工作区")
	}
	c = validConfig(t.TempDir())
	c.Version = 2
	if c.Validate() == nil {
		t.Fatal("应拒绝未知配置版本")
	}
}

func TestRejectUnsafeFile(t *testing.T) {
	directory := t.TempDir()
	if err := os.Chmod(directory, 0700); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(directory, "config.json")
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filename); err != nil {
		t.Fatal(err)
	}
	if err := Save(filename, validConfig(t.TempDir())); err == nil {
		t.Fatal("应拒绝符号链接配置")
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "keep" {
		t.Fatal("外部文件被修改")
	}

	if err := os.Remove(filename); err != nil {
		t.Fatal(err)
	}
	if err := Save(filename, validConfig(t.TempDir())); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filename, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(filename); err == nil {
		t.Fatal("应拒绝其他用户可读的配置")
	}
}

func TestDefaultPathUsesXDG(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	got, err := DefaultPath()
	if err != nil || got != filepath.Join(base, "zterminal", "config.json") {
		t.Fatal("未遵守 XDG_CONFIG_HOME")
	}
}
