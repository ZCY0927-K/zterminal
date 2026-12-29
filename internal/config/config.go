package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"zecery.local/zterminal/internal/privatefs"
)

const DefaultServer = "https://zcyk124.zecery.top"

type Config struct {
	Version   int    `json:"version"`
	Server    string `json:"server"`
	Workspace string `json:"workspace"`
}

func DefaultPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "zterminal", "config.json"), nil
}

func (c Config) Validate() error {
	if c.Version != 1 {
		return errors.New("不支持的配置版本")
	}
	u, err := url.Parse(c.Server)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.Opaque != "" || (u.Path != "" && u.Path != "/") {
		return errors.New("服务器地址必须为不含凭据、查询参数或子路径的 HTTPS 地址")
	}
	if !filepath.IsAbs(c.Workspace) {
		return errors.New("工作区必须是绝对路径")
	}
	if filepath.Clean(c.Workspace) == string(filepath.Separator) {
		return errors.New("不能使用文件系统根目录作为工作区")
	}
	return nil
}

// 检查目录及所有上级路径，不允许符号链接。
func checkDirectory(directory string) error {
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return err
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("配置父路径不是普通目录")
	}
	real, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return err
	}
	if real != absolute {
		return errors.New("配置路径不能包含符号链接")
	}
	if err := privatefs.Check(directory); err != nil {
		return errors.New("配置目录权限必须禁止其他用户访问")
	}
	return nil
}

func checkFile(filename string) error {
	info, err := os.Lstat(filename)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("配置文件必须是普通文件")
	}
	if err := privatefs.Check(filename); err != nil {
		return errors.New("配置文件权限必须禁止其他用户访问")
	}
	return nil
}

func Load(filename string) (Config, error) {
	var c Config
	if err := checkDirectory(filepath.Dir(filename)); err != nil {
		return c, err
	}
	if err := checkFile(filename); err != nil {
		return c, err
	}
	info, err := os.Stat(filename)
	if err != nil {
		return c, err
	}
	if info.Size() > 64*1024 {
		return c, errors.New("配置文件过大")
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("配置 JSON 无效：%w", err)
	}
	return c, c.Validate()
}

// Save 要求私有父目录预先存在。
// 临时文件与目标同目录，写完后原子替换；不跟随目标符号链接。
func Save(filename string, c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	directory := filepath.Dir(filename)
	if err := checkDirectory(directory); err != nil {
		return err
	}
	if err := checkFile(filename); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(directory, ".config-*")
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
