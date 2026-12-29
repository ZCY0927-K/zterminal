package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zecery.local/zterminal/internal/api"
	"zecery.local/zterminal/internal/credentials"
)

type fakeClient struct {
	token    string
	user     api.User
	loginErr error
	meErr    error
	meCalled bool
}

func (f *fakeClient) Login(
	ctx context.Context, username, password string,
) (string, error) {
	return f.token, f.loginErr
}

func (f *fakeClient) Me(
	ctx context.Context, token string,
) (api.User, error) {
	f.meCalled = true
	if token != f.token {
		return api.User{}, errors.New("错误 Token")
	}
	return f.user, f.meErr
}

func privatePath(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	if err := os.Chmod(directory, 0700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(directory, "credentials.json")
}

func validClient() *fakeClient {
	return &fakeClient{
		token: "new-test-token",
		user: api.User{
			UID: 1, Username: "test-user", Permission: 0,
		},
	}
}

func TestLoginSavesVerifiedCredentials(t *testing.T) {
	filename := privatePath(t)
	client := validClient()
	user, err := Login(context.Background(), client,
		"https://example.com", filename, "test-user", "test-password")
	if err != nil || user.UID != 1 || !client.meCalled {
		t.Fatalf("登录流程失败：%v", err)
	}

	value, err := credentials.Load(filename, "https://example.com")
	if err != nil || value.Token != client.token || value.UID != user.UID {
		t.Fatal("未保存已验证凭据")
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "test-password") {
		t.Fatal("不能保存密码")
	}
}

func TestFailuresPreserveOldCredentials(t *testing.T) {
	for _, scenario := range []string{
		"login", "verification", "invalid-user", "invalid-token",
	} {
		t.Run(scenario, func(t *testing.T) {
			filename := privatePath(t)
			old := credentials.Credentials{
				Server: "https://example.com",
				UID:    2,
				Token:  "old-test-token",
			}
			if err := credentials.Save(filename, old); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}

			client := validClient()
			switch scenario {
			case "login":
				client.loginErr = errors.New("SECRET_PASSWORD")
			case "verification":
				client.meErr = errors.New("SECRET_TOKEN")
			case "invalid-user":
				client.user.UID = 0
			case "invalid-token":
				client.token = "bad token"
			}

			_, err = Login(context.Background(), client,
				old.Server, filename, "test-user", "test-password")
			if err == nil {
				t.Fatal("失败场景应返回错误")
			}
			if strings.Contains(err.Error(), "SECRET") {
				t.Fatal("不能传播敏感错误正文")
			}
			if scenario == "login" && client.meCalled {
				t.Fatal("登录失败后不能继续验证")
			}
			after, err := os.ReadFile(filename)
			if err != nil || string(after) != string(before) {
				t.Fatal("失败后原有凭据被修改")
			}
		})
	}
}

func TestCanceledLoginDoesNotSave(t *testing.T) {
	filename := privatePath(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Login(ctx, validClient(),
		"https://example.com", filename, "test-user", "test-password")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("应返回取消错误：%v", err)
	}
	if _, err := os.Lstat(filename); !os.IsNotExist(err) {
		t.Fatal("取消后不能保存凭据")
	}
}

func TestLogoutPreservesOtherFiles(t *testing.T) {
	filename := privatePath(t)
	if err := credentials.Save(filename, credentials.Credentials{
		Server: "https://example.com", UID: 1, Token: "test-token",
	}); err != nil {
		t.Fatal(err)
	}

	configFile := filepath.Join(filepath.Dir(filename), "config.json")
	if err := os.WriteFile(configFile, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := Logout(filename); err != nil {
		t.Fatal(err)
	}
	if err := Logout(filename); err != nil {
		t.Fatal("重复退出应成功")
	}
	if _, err := os.Stat(configFile); err != nil {
		t.Fatal("退出不能删除配置")
	}
}
