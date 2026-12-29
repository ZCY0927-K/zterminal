package session

import (
	"context"
	"errors"
	"strings"
	"testing"

	"zecery.local/zterminal/internal/api"
)

func TestSafeLoginHTTPClassification(t *testing.T) {
	for _, test := range []struct {
		status int
		want   string
	}{
		{401, "HTTP 401"},
		{403, "HTTP 403"},
		{429, "HTTP 429"},
		{302, "HTTP 302"},
		{500, "HTTP 500"},
	} {
		err := safeLoginError(&api.HTTPError{Status: test.status}, false)
		if !strings.Contains(err.Error(), test.want) {
			t.Fatalf("状态 %d 分类错误：%v", test.status, err)
		}
	}
}

func TestSafeLoginUnknownErrorIsRedacted(t *testing.T) {
	for _, verification := range []bool{false, true} {
		err := safeLoginError(errors.New("SECRET_PASSWORD SECRET_TOKEN"), verification)
		if strings.Contains(err.Error(), "SECRET") {
			t.Fatal("未知错误不应泄露敏感正文")
		}
	}
}

func TestSafeLoginCancellation(t *testing.T) {
	if !errors.Is(safeLoginError(context.Canceled, false), context.Canceled) {
		t.Fatal("应保留请求取消状态")
	}
}
