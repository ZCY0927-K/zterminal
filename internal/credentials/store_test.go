package credentials

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testCredentials() Credentials {
	return Credentials{
		Server: "https://example.com",
		UID:    1,
		Token:  "test-token-not-a-real-jwt",
	}
}

func TestSaveLoadClear(t *testing.T) {
	directory := privateTempDir(t)
	if err := os.Chmod(directory, 0700); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(directory, "credentials.json")
	want := testCredentials()

	if err := Save(filename, want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filename)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("凭据文件权限不是 600")
	}
	got, err := Load(filename, want.Server)
	if err != nil || got != want {
		t.Fatalf("读取凭据失败：%v", err)
	}

	want.Token = "updated-test-token"
	if err := Save(filename, want); err != nil {
		t.Fatal(err)
	}
	got, err = Load(filename, want.Server)
	if err != nil || got.Token != want.Token {
		t.Fatal("更新凭据失败")
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 {
		t.Fatal("存在临时文件残留")
	}

	configFile := filepath.Join(directory, "config.json")
	if err := os.WriteFile(configFile, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Clear(filename); err != nil {
		t.Fatal(err)
	}
	if err := Clear(filename); err != nil {
		t.Fatal("重复退出应成功")
	}
	if _, err := os.Stat(configFile); err != nil {
		t.Fatal("不能删除配置文件")
	}
}

func TestServerBinding(t *testing.T) {
	filename := filepath.Join(privateTempDir(t), "credentials.json")
	if err := Save(filename, testCredentials()); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(filename, "https://other.example"); err == nil {
		t.Fatal("不能把凭据用于其他服务器")
	}
}

func TestRejectUnsafeStorage(t *testing.T) {
	directory := privateTempDir(t)
	filename := filepath.Join(directory, "credentials.json")
	outside := filepath.Join(privateTempDir(t), "outside")
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filename); err != nil {
		t.Fatal(err)
	}
	if err := Save(filename, testCredentials()); err == nil {
		t.Fatal("不能覆盖符号链接")
	}
	if _, err := Load(filename, "https://example.com"); err == nil {
		t.Fatal("不能读取符号链接")
	}
	if err := Clear(filename); err == nil {
		t.Fatal("不能通过退出功能操作符号链接")
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "keep" {
		t.Fatal("外部文件被修改")
	}

	if err := os.Remove(filename); err != nil {
		t.Fatal(err)
	}
	if err := Save(filename, testCredentials()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filename, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(filename, "https://example.com"); err == nil {
		t.Fatal("应拒绝非私有凭据")
	}
}

func TestValidationAndSafeErrors(t *testing.T) {
	c := testCredentials()
	for _, token := range []string{"", "bad\nvalue", "bad value", strings.Repeat("x", 16385)} {
		c.Token = token
		if c.Validate() == nil {
			t.Fatal("应拒绝不合法 Token")
		}
	}
	c = testCredentials()
	c.Server = "http://example.com"
	if c.Validate() == nil {
		t.Fatal("应拒绝 HTTP 服务器")
	}

	filename := filepath.Join(privateTempDir(t), "credentials.json")
	if err := os.WriteFile(filename, []byte("{SECRET_TOKEN"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(filename, "https://example.com")
	if err == nil || strings.Contains(err.Error(), "SECRET_TOKEN") {
		t.Fatal("解析错误不能输出凭据内容")
	}
}

func TestDefaultPath(t *testing.T) {
	base := privateTempDir(t)
	t.Setenv("XDG_CONFIG_HOME", base)
	got, err := DefaultPath()
	if err != nil || got != filepath.Join(base, "zterminal", "credentials.json") {
		t.Fatal("凭据路径未遵守 XDG 配置")
	}
}

// 测试夹具必须满足正式模块要求的私有目录权限。
func privateTempDir(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	if err := os.Chmod(directory, 0700); err != nil {
		t.Fatal(err)
	}
	return directory
}
