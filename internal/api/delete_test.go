package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeleteFileRequest(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "DELETE" ||
				r.URL.Path != "/api/coderepo/entry" ||
				r.Header.Get("Authorization") != "Bearer test-token" {
				t.Error("删除请求方法、路径或认证头错误")
			}
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body["path"] != "extra.txt" ||
				body["version"] != strings.Repeat("a", 64) {
				t.Error("删除请求缺少正确的路径或版本")
			}
			fmt.Fprint(w, `{"deleted":true,"cleanupPending":false}`)
		},
	))
	defer server.Close()

	client := testClient(t, server)
	if err := client.DeleteFile(context.Background(), "test-token",
		"extra.txt", strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteEmptyDirectoryOnly(t *testing.T) {
	for _, nonempty := range []bool{false, true} {
		t.Run(fmt.Sprint(nonempty), func(t *testing.T) {
			deleted := false
			server := httptest.NewTLSServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					if r.Method == "GET" {
						if r.URL.Query().Get("path") != "extra" {
							t.Error("查询路径错误")
						}
						files := 0
						if nonempty {
							files = 1
						}
						fmt.Fprintf(w,
							`{"type":"directory","version":"%s","files":%d,"directories":1}`,
							strings.Repeat("b", 64), files)
						return
					}
					if r.Method != "DELETE" {
						t.Error("不支持的请求方法")
					}
					deleted = true
					var body map[string]string
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					if body["version"] != strings.Repeat("b", 64) {
						t.Error("必须用查询得到的版本执行删除")
					}
					fmt.Fprint(w, `{"deleted":true}`)
				},
			))
			defer server.Close()

			client := testClient(t, server)
			err := client.DeleteEmptyDirectory(
				context.Background(), "test-token", "extra")
			if nonempty {
				if err == nil || deleted {
					t.Fatal("非空目录不能发送删除请求")
				}
			} else if err != nil || !deleted {
				t.Fatal("空目录删除失败")
			}
		})
	}
}
