package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zecery.local/zterminal/internal/credentials"
)

func TestAuthCommandHelp(t *testing.T) {
	for _, command := range []string{"login", "logout"} {
		var out, errOut bytes.Buffer
		if err := run([]string{command, "--help"}, &out, &errOut); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "用法") {
			t.Fatal("没有帮助说明")
		}
	}
}

func TestAuthCommandsRejectArguments(t *testing.T) {
	for _, args := range [][]string{
		{"login", "--password", "must-not-be-used"},
		{"login", "--username", "someone"},
		{"logout", "extra"},
	} {
		var out, errOut bytes.Buffer
		if err := run(args, &out, &errOut); err == nil {
			t.Fatalf("应拒绝参数：%v", args)
		}
	}
}

func TestLoginRequiresConfigBeforePrompt(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var out, errOut bytes.Buffer
	err := run([]string{"login"}, &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "init") {
		t.Fatal("没有配置时应直接报错，不应提示密码")
	}
}

func TestLogoutUsesTemporaryCredentialsOnly(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	directory := filepath.Join(base, "zterminal")
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(directory, 0700); err != nil {
		t.Fatal(err)
	}
	filename, err := credentials.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := credentials.Save(filename, credentials.Credentials{
		Server: "https://example.com", UID: 1, Token: "test-token",
	}); err != nil {
		t.Fatal(err)
	}

	configFile := filepath.Join(directory, "config.json")
	if err := os.WriteFile(configFile, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	if err := run([]string{"logout"}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filename); !os.IsNotExist(err) {
		t.Fatal("临时凭据未删除")
	}
	if data, err := os.ReadFile(configFile); err != nil || string(data) != "keep" {
		t.Fatal("配置文件被修改")
	}
	if err := run([]string{"logout"}, &out, &errOut); err != nil {
		t.Fatal("重复退出应成功")
	}
}
