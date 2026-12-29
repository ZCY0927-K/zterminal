package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testClient(t *testing.T, server *httptest.Server) *Client {
	t.Helper()
	client, err := New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	// 仅测试中信任 httptest 的自签名证书。
	// 正式 New() 仍使用系统证书校验。
	client.http.Transport = server.Client().Transport
	t.Cleanup(client.Close)
	return client
}

func TestLoginAndMe(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/login":
			if r.Method != "POST" || r.Header.Get("Authorization") != "" {
				t.Error("登录方法或认证头不正确")
			}
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body["username"] != "test-user" || body["password"] != hashLoginPassword("test-password") {
				t.Error("登录请求体不正确")
			}
			fmt.Fprint(w, `{"success":true,"token":"test-token"}`)
		case "/api/me":
			if r.Header.Get("Authorization") != "Bearer test-token" {
				t.Error("JWT 请求头不正确")
			}
			fmt.Fprint(w, `{"uid":1,"username":"test-user","permission":0}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := testClient(t, server)
	token, err := client.Login(context.Background(), "test-user", "test-password")
	if err != nil || token != "test-token" {
		t.Fatalf("登录失败：%v", err)
	}
	user, err := client.Me(context.Background(), token)
	if err != nil || user.UID != 1 || user.Username != "test-user" {
		t.Fatalf("账号查询失败：%v", err)
	}
}

func TestRejectUnsafeServer(t *testing.T) {
	for _, address := range []string{
		"http://example.com",
		"https://user:password@example.com",
		"https://example.com/api",
		"https://example.com?token=x",
	} {
		if _, err := New(address); err == nil {
			t.Fatalf("应拒绝：%s", address)
		}
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	var destinationCalled bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/destination" {
			destinationCalled = true
			return
		}
		http.Redirect(w, r, "/destination", http.StatusFound)
	}))
	defer server.Close()

	client := testClient(t, server)
	_, err := client.Me(context.Background(), "test-token")
	var apiError *HTTPError
	if !errors.As(err, &apiError) || apiError.Status != 302 {
		t.Fatalf("应返回重定向状态错误：%v", err)
	}
	if destinationCalled {
		t.Fatal("不允许跟随重定向")
	}
}

func TestErrorDoesNotExposeResponse(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		fmt.Fprint(w, "secret-password secret-token")
	}))
	defer server.Close()

	client := testClient(t, server)
	_, err := client.Me(context.Background(), "secret-token")
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal("错误不应包含凭据或响应正文")
	}
}

func TestRejectBadResponses(t *testing.T) {
	for name, response := range map[string]string{
		"invalid-json": "{broken",
		"oversized":    strings.Repeat("x", maxResponseBytes+1),
		"missing-user": `{"uid":0,"username":""}`,
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, response)
			}))
			defer server.Close()

			client := testClient(t, server)
			if _, err := client.Me(context.Background(), "test-token"); err == nil {
				t.Fatal("应拒绝不合法响应")
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{}`)
	}))
	defer server.Close()

	client := testClient(t, server)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := client.Me(ctx, "test-token")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("应返回取消错误：%v", err)
	}
}
