package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
)

type Entry struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
}

type EntryInfo struct {
	Path    string `json:"path"`
	Type    string `json:"type"`
	Version string `json:"version"`
	Size    int64  `json:"size"`
}

func (c *Client) Entries(ctx context.Context, token, path string) ([]Entry, error) {
	var result struct {
		Entries []Entry `json:"entries"`
	}
	err := c.requestJSON(ctx, "GET",
		"/api/coderepo/entries?path="+url.QueryEscape(path),
		token, nil, &result)
	return result.Entries, err
}

func (c *Client) Entry(ctx context.Context, token, path string) (EntryInfo, error) {
	var result EntryInfo
	err := c.requestJSON(ctx, "GET",
		"/api/coderepo/entry?path="+url.QueryEscape(path),
		token, nil, &result)
	return result, err
}

func (c *Client) Mkdir(ctx context.Context, token, path string) error {
	var result any
	return c.requestJSON(ctx, "POST", "/api/coderepo/directories",
		token, map[string]string{"path": path}, &result)
}

func (c *Client) Upload(
	ctx context.Context, token, path, version string, content []byte,
) error {
	req, err := http.NewRequestWithContext(ctx, "PUT",
		c.base+"/api/coderepo/file?path="+url.QueryEscape(path),
		bytes.NewReader(content))
	if err != nil {
		return errors.New("无法构造上传请求")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/octet-stream")
	if version == "" {
		req.Header.Set("If-None-Match", "*")
	} else {
		req.Header.Set("If-Match", `"`+version+`"`)
	}
	response, err := c.http.Do(req)
	if err != nil {
		return errors.New("上传请求失败，请检查网络或证书")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &HTTPError{Status: response.StatusCode}
	}
	return nil
}

// 首版限制单次下载最多 64 MiB，避免无界内存使用。
// 默认服务器单文件配额为 1 MiB。
func (c *Client) Download(
	ctx context.Context, token, path string,
) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET",
		c.base+"/api/coderepo/file?path="+url.QueryEscape(path), nil)
	if err != nil {
		return nil, "", errors.New("无法构造下载请求")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	response, err := c.http.Do(req)
	if err != nil {
		return nil, "", errors.New("下载请求失败，请检查网络或证书")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, "", &HTTPError{Status: response.StatusCode}
	}

	const limit = 64 * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, "", errors.New("读取下载内容失败")
	}
	if len(data) > limit {
		return nil, "", errors.New("文件超过首版工具的 64 MiB 下载限制")
	}
	return data, response.Header.Get("ETag"), nil
}
