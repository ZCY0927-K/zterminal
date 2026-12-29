package session

import (
	"context"
	"errors"

	"zecery.local/zterminal/internal/api"
	"zecery.local/zterminal/internal/credentials"
)

type Client interface {
	Login(context.Context, string, string) (string, error)
	Me(context.Context, string) (api.User, error)
}

// Login 仅在登录和账号验证均成功后保存凭据。
// filename 的私有父目录必须已由初始化流程创建。
func Login(
	ctx context.Context,
	client Client,
	server, filename, username, password string,
) (api.User, error) {
	if client == nil {
		return api.User{}, errors.New("登录客户端未准备")
	}
	if username == "" || password == "" {
		return api.User{}, errors.New("用户名和密码不能为空")
	}

	token, err := client.Login(ctx, username, password)
	if err != nil {
		// 不传播任意客户端错误正文，避免泄露密码或 Token。
		return api.User{}, safeLoginError(err, false)
	}

	user, err := client.Me(ctx, token)
	if err != nil {
		return api.User{}, safeLoginError(err, true)
	}
	if user.UID < 1 || user.Username == "" ||
		user.Permission < 0 || user.Permission > 3 {
		return api.User{}, errors.New("服务器返回的账号信息不合法")
	}

	value := credentials.Credentials{
		Server: server,
		UID:    user.UID,
		Token:  token,
	}
	if err := value.Validate(); err != nil {
		return api.User{}, errors.New("登录响应中的凭据不合法")
	}
	if err := ctx.Err(); err != nil {
		return api.User{}, err
	}
	if err := credentials.Save(filename, value); err != nil {
		return api.User{}, errors.New("账号验证成功，但本地凭据保存失败")
	}

	return user, nil
}

func Logout(filename string) error {
	return credentials.Clear(filename)
}

// 只传播受控的 HTTP 状态分类，不传播任意错误正文。
func safeLoginError(err error, verification bool) error {
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("请求超时，原有凭据未修改")
	}

	var httpError *api.HTTPError
	if errors.As(err, &httpError) {
		if verification {
			return errors.New("登录后的账号验证失败：" + httpError.Error() +
				"；原有凭据未修改")
		}
		switch httpError.Status {
		case 401:
			return errors.New("登录接口返回 HTTP 401：账号或密码未通过验证")
		case 403:
			return errors.New("登录接口返回 HTTP 403：服务器或访问策略拒绝请求")
		case 429:
			return errors.New("登录接口返回 HTTP 429：请求过多，请稍后重试")
		default:
			return errors.New("登录接口返回非成功状态：" + httpError.Error())
		}
	}

	if verification {
		return errors.New("账号验证未完成：网络、证书或响应格式异常；原有凭据未修改")
	}
	return errors.New("登录请求未完成：网络、证书或响应格式异常；未保存新凭据")
}
