package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestQuotaRequest(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" ||
				r.URL.Path != "/api/coderepo/space" ||
				r.URL.RawQuery != "" ||
				r.Header.Get("Authorization") != "Bearer test-token" {
				t.Error("配额请求方法、路径或认证头不正确")
			}
			fmt.Fprint(w, `{
				"usedBytes":5,"fileLimitBytes":1048576,
				"totalLimitBytes":33554432,"remainingBytes":33554427,
				"files":1,"directories":0,"overQuota":false
			}`)
		},
	))
	defer server.Close()

	client := testClient(t, server)
	space, err := client.Quota(context.Background(), "test-token")
	if err != nil || space.UsedBytes != 5 || space.Files != 1 {
		t.Fatalf("配额查询失败：%v", err)
	}
}

func TestQuotaOverLimit(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{
				"usedBytes":20,"fileLimitBytes":5,
				"totalLimitBytes":10,"remainingBytes":0,
				"files":2,"directories":1,"overQuota":true
			}`)
		},
	))
	defer server.Close()

	client := testClient(t, server)
	space, err := client.Quota(context.Background(), "test-token")
	if err != nil || !space.OverQuota || space.RemainingBytes != 0 {
		t.Fatal("超额统计处理不正确")
	}
}

func TestQuotaRejectsInvalidStatistics(t *testing.T) {
	for _, response := range []string{
		`{"usedBytes":-1}`,
		`{"usedBytes":5,"totalLimitBytes":10,"remainingBytes":10}`,
		`{"usedBytes":20,"totalLimitBytes":10,"overQuota":false}`,
	} {
		server := httptest.NewTLSServer(http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, response)
			},
		))
		client := testClient(t, server)
		_, err := client.Quota(context.Background(), "test-token")
		client.Close()
		server.Close()
		if err == nil {
			t.Fatal("应拒绝不一致的空间统计")
		}
	}
}

func TestQuotaUnauthorized(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(401)
			fmt.Fprint(w, "must-not-be-disclosed")
		},
	))
	defer server.Close()

	client := testClient(t, server)
	_, err := client.Quota(context.Background(), "test-token")
	var responseError *HTTPError
	if !errors.As(err, &responseError) || responseError.Status != 401 {
		t.Fatal("应保留 HTTP 401 分类")
	}
}
