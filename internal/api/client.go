package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxResponseBytes = 1024 * 1024

type Client struct {
	base string
	http *http.Client
}

type User struct {
	UID        int64  `json:"uid"`
	Username   string `json:"username"`
	Permission int    `json:"permission"`
}

type loginResponse struct {
	Success bool   `json:"success"`
	Token   string `json:"token"`
}

// HTTPError 不保存服务器响应正文，避免错误日志泄露凭据。
type HTTPError struct {
	Status int
}

func (e *HTTPError) Error() string {
	switch e.Status {
	case 401:
		return "认证失败：账号密码错误，或登录凭据已失效"
	case 403:
		return "服务器拒绝访问"
	case 429:
		return "请求过多，请稍后重试"
	default:
		return fmt.Sprintf("API 请求失败：HTTP %d", e.Status)
	}
}

func New(server string) (*Client, error) {
	u, err := url.Parse(server)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.Opaque != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("服务器必须是无凭据、无子路径的 HTTPS 地址")
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	return &Client{
		base: strings.TrimSuffix(server, "/"),
		http: &http.Client{
			Transport: transport,
			Timeout:   30 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (c *Client) Close() {
	c.http.CloseIdleConnections()
}

func (c *Client) requestJSON(
	ctx context.Context, method, route, token string,
	body any, result any,
) error {
	var input io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return errors.New("无法编码 API 请求")
		}
		input = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.base+route, input)
	if err != nil {
		return errors.New("无法创建 API 请求")
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// 不直接包装网络错误，避免其中包含不应写入日志的请求信息。
		return errors.New("HTTPS 请求失败，请检查网络、证书或服务器地址")
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &HTTPError{Status: response.StatusCode}
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return errors.New("读取 API 响应失败")
	}
	if len(data) > maxResponseBytes {
		return errors.New("API 响应超过大小限制")
	}
	if err := json.Unmarshal(data, result); err != nil {
		return errors.New("API 返回了无效 JSON")
	}
	return nil
}

func (c *Client) Login(
	ctx context.Context, username, password string,
) (string, error) {
	if username == "" || password == "" {
		return "", errors.New("用户名和密码不能为空")
	}

	body := struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}{trimWebInput(username), hashLoginPassword(password)}

	var result loginResponse
	if err := c.requestJSON(
		ctx, http.MethodPost, "/api/login", "", body, &result,
	); err != nil {
		return "", err
	}
	if !result.Success || result.Token == "" ||
		len(result.Token) > 16384 ||
		strings.ContainsAny(result.Token, " \t\r\n") {
		return "", errors.New("登录响应没有返回有效凭据")
	}
	return result.Token, nil
}

func (c *Client) Me(ctx context.Context, token string) (User, error) {
	var user User
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return user, errors.New("登录凭据为空或格式不正确")
	}
	if err := c.requestJSON(
		ctx, http.MethodGet, "/api/me", token, nil, &user,
	); err != nil {
		return user, err
	}
	if user.UID < 1 || user.Username == "" {
		return User{}, errors.New("服务器返回的账号信息不完整")
	}
	return user, nil
}
