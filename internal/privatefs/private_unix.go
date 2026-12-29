//go:build !windows

package privatefs

import (
	"errors"
	"os"
)

func Check(target string) error {
	info, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 ||
		(!info.IsDir() && !info.Mode().IsRegular()) {
		return errors.New("私有存储不能是链接或特殊文件")
	}
	if info.Mode().Perm()&0077 != 0 {
		return errors.New("私有存储权限允许其他用户访问")
	}
	return nil
}

// 仅对调用方明确指定的工具私有目录或文件使用。
// 不应用于同步文件或任意上级目录。
func Protect(target string) error {
	info, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 ||
		(!info.IsDir() && !info.Mode().IsRegular()) {
		return errors.New("不能保护链接或特殊文件")
	}
	mode := os.FileMode(0600)
	if info.IsDir() {
		mode = 0700
	}
	if err := os.Chmod(target, mode); err != nil {
		return err
	}
	return Check(target)
}
