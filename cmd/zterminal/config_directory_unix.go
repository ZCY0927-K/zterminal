//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func prepareConfigDirectory(directory string) error {
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return err
	}
	current := string(filepath.Separator)
	for _, part := range strings.Split(
		strings.TrimPrefix(absolute, string(filepath.Separator)),
		string(filepath.Separator),
	) {
		if part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(current, 0700); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("配置路径含符号链接或非目录条目")
		}
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0077 != 0 {
		return errors.New("工具配置目录必须禁止其他用户访问，请先检查其权限")
	}
	return nil
}
