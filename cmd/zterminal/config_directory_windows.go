//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"zecery.local/zterminal/internal/privatefs"
)

// 检查 Windows 的普通目录，拒绝符号链接、目录联接等重解析点。
// 上级目录不要求私有，也不修改其 ACL。
func checkWindowsDirectory(directory string) error {
	info, err := os.Lstat(directory)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("配置路径必须是普通目录")
	}
	name, err := windows.UTF16PtrFromString(directory)
	if err != nil {
		return err
	}
	attributes, err := windows.GetFileAttributes(name)
	if err != nil {
		return err
	}
	if attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("配置路径不能包含 Windows 重解析点")
	}
	return nil
}

// 从盘符根目录逐层检查和创建，不使用 Unix 的 "/" 起点。
func ensureWindowsDirectory(directory string) error {
	parent := filepath.Dir(directory)
	if parent != directory {
		if err := ensureWindowsDirectory(parent); err != nil {
			return err
		}
	}

	err := checkWindowsDirectory(directory)
	if err == nil {
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Mkdir(directory, 0700); err != nil {
		return err
	}
	return checkWindowsDirectory(directory)
}

func prepareConfigDirectory(directory string) error {
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return err
	}
	if absolute == filepath.Dir(absolute) {
		return errors.New("不能把盘符根目录用作工具配置目录")
	}

	// 只对最终的工具目录设置私有 ACL，不改用户主目录或 AppData。
	if err := ensureWindowsDirectory(filepath.Dir(absolute)); err != nil {
		return err
	}

	if err := checkWindowsDirectory(absolute); err == nil {
		// 已有目录必须已经满足私有权限，不静默重写它的 ACL。
		if err := privatefs.Check(absolute); err == nil {
			return nil
		}
		entries, err := os.ReadDir(absolute)
		if err != nil {
			return err
		}
		if len(entries) != 0 {
			return errors.New("已有配置目录非空且 ACL 不符合要求，停止自动修复")
		}
		return privatefs.Protect(absolute)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := os.Mkdir(absolute, 0700); err != nil {
		return err
	}
	if err := privatefs.Protect(absolute); err != nil {
		// 不删除目录，保留失败现场；不会继续保存配置或 JWT。
		return errors.Join(errors.New("Windows 配置目录 ACL 设置失败"), err)
	}
	return nil
}
