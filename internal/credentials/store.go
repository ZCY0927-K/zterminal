package credentials

import (
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"zecery.local/zterminal/internal/privatefs"
)

type Credentials struct {
	Server string `json:"server"`
	UID    int64  `json:"uid"`
	Token  string `json:"token"`
}

func DefaultPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "zterminal", "credentials.json"), nil
}

func (c Credentials) Validate() error {
	u, err := url.Parse(c.Server)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.Opaque != "" || (u.Path != "" && u.Path != "/") {
		return errors.New("凭据中的服务器地址不合法")
	}
	if c.UID < 1 {
		return errors.New("凭据中的账号 UID 不合法")
	}
	if c.Token == "" || len(c.Token) > 16384 {
		return errors.New("登录凭据为空或过长")
	}
	for _, r := range c.Token {
		if r <= 32 || r >= 127 {
			return errors.New("登录凭据包含不合法字符")
		}
	}
	return nil
}

func privateDirectory(filename string) error {
	directory, err := filepath.Abs(filepath.Dir(filename))
	if err != nil {
		return err
	}
	info, err := os.Lstat(directory)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("凭据父目录必须是私有普通目录")
	}
	real, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return err
	}
	if real != directory {
		return errors.New("凭据目录路径不能包含符号链接")
	}
	return privatefs.Check(directory)
}

func privateFile(filename string) error {
	info, err := os.Lstat(filename)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("凭据文件必须是私有普通文件")
	}
	return privatefs.Check(filename)
}

func Save(filename string, c Credentials) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if err := privateDirectory(filename); err != nil {
		return err
	}
	if err := privateFile(filename); err != nil &&
		!errors.Is(err, os.ErrNotExist) {
		return err
	}

	data, err := json.Marshal(c)
	if err != nil {
		return errors.New("无法编码登录凭据")
	}
	file, err := os.CreateTemp(filepath.Dir(filename), ".credentials-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()

	if err := privatefs.Protect(file.Name()); err != nil {
		return err
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filename)
}

// expectedServer 必须来自工作区配置。
// 不允许将旧服务器的 JWT 自动用于新服务器。
func Load(filename, expectedServer string) (Credentials, error) {
	var c Credentials
	if err := privateDirectory(filename); err != nil {
		return c, err
	}
	if err := privateFile(filename); err != nil {
		return c, err
	}
	file, err := os.Open(filename)
	if err != nil {
		return c, err
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, 32769))
	if err != nil {
		return c, errors.New("读取登录凭据失败")
	}
	if len(data) > 32768 {
		return c, errors.New("凭据文件过大")
	}
	if err := json.Unmarshal(data, &c); err != nil {
		// 不把 JSON 错误及其内容输出，避免意外泄露 Token。
		return Credentials{}, errors.New("凭据文件格式错误，请重新登录")
	}
	if err := c.Validate(); err != nil {
		return Credentials{}, err
	}
	if strings.TrimSuffix(c.Server, "/") !=
		strings.TrimSuffix(expectedServer, "/") {
		return Credentials{}, errors.New("凭据与当前服务器不匹配，请重新登录")
	}
	return c, nil
}

// Clear 只删除指定的凭据文件，不删除配置或工作目录。
// 文件不存在时视为已经退出登录。
func Clear(filename string) error {
	if err := privateDirectory(filename); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err := privateFile(filename); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return os.Remove(filename)
}
