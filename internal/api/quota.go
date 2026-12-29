package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

type Space struct {
	UsedBytes       int64 `json:"usedBytes"`
	FileLimitBytes  int64 `json:"fileLimitBytes"`
	TotalLimitBytes int64 `json:"totalLimitBytes"`
	RemainingBytes  int64 `json:"remainingBytes"`
	Files           int64 `json:"files"`
	Directories     int64 `json:"directories"`
	OverQuota       bool  `json:"overQuota"`
}

func (c *Client) Quota(ctx context.Context, token string) (Space, error) {
	var result Space
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return result, errors.New("登录凭据为空或格式不正确")
	}
	if err := c.requestJSON(
		ctx, http.MethodGet, "/api/coderepo/space",
		token, nil, &result,
	); err != nil {
		return result, err
	}

	if result.UsedBytes < 0 || result.FileLimitBytes < 0 ||
		result.TotalLimitBytes < 0 || result.RemainingBytes < 0 ||
		result.Files < 0 || result.Directories < 0 {
		return Space{}, errors.New("服务器返回了不合法的空间数值")
	}

	remaining := int64(0)
	if result.TotalLimitBytes >= result.UsedBytes {
		remaining = result.TotalLimitBytes - result.UsedBytes
	}
	if result.RemainingBytes != remaining ||
		result.OverQuota != (result.UsedBytes > result.TotalLimitBytes) {
		return Space{}, errors.New("服务器返回的空间统计不一致")
	}
	return result, nil
}
