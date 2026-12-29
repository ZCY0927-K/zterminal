package api

import (
	"context"
	"errors"
	"net/url"
)

func (c *Client) DeleteFile(
	ctx context.Context, token, path, version string,
) error {
	var result any
	return c.requestJSON(ctx, "DELETE", "/api/coderepo/entry", token,
		map[string]string{"path": path, "version": version}, &result)
}

// 仅删除确认为空的目录。
// 服务器版本检查会拒绝查询后发生的内容变化。
func (c *Client) DeleteEmptyDirectory(
	ctx context.Context, token, path string,
) error {
	var info struct {
		Type        string `json:"type"`
		Version     string `json:"version"`
		Files       int64  `json:"files"`
		Directories int64  `json:"directories"`
	}
	if err := c.requestJSON(ctx, "GET",
		"/api/coderepo/entry?path="+url.QueryEscape(path),
		token, nil, &info); err != nil {
		return err
	}
	// 服务器的 directories 包含目标目录自身。
	if info.Type != "directory" || info.Files != 0 ||
		info.Directories != 1 || len(info.Version) != 64 {
		return errors.New("远端目录不为空或信息异常，停止删除")
	}

	var result any
	return c.requestJSON(ctx, "DELETE", "/api/coderepo/entry", token,
		map[string]string{"path": path, "version": info.Version}, &result)
}
