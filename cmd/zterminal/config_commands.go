package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"zecery.local/zterminal/internal/config"
)

func inside(candidate, root string) bool {
	relative, err := filepath.Rel(root, candidate)
	return err == nil &&
		relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// 逐段创建配置路径，拒绝已有路径中的符号链接。
// 只检查工具专属目录的私有权限，不修改上级目录权限。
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

func runInit(args []string, out, errOut io.Writer) error {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(errOut)
	parent := flags.String("dir", "", "同步工作目录的完整路径")
	server := flags.String("server", config.DefaultServer, "HTTPS 服务器地址")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *parent == "" {
		return errors.New("请使用 init --dir <工作目录>，不接受位置参数")
	}

	absolute, err := filepath.Abs(*parent)
	if err != nil {
		return err
	}
	filename, err := config.DefaultPath()
	if err != nil {
		return err
	}
	filename, err = filepath.Abs(filename)
	if err != nil {
		return err
	}

	want := config.Config{
		Version:   1,
		Server:    strings.TrimSuffix(*server, "/"),
		Workspace: absolute,
	}
	if err := want.Validate(); err != nil {
		return err
	}
	if inside(filename, want.Workspace) {
		return errors.New("配置文件不能位于同步工作目录内")
	}

	// 已有配置必须先验证；不同配置不静默覆盖。
	existing := false
	if _, err := os.Lstat(filename); err == nil {
		existing = true
		old, err := config.Load(filename)
		if err != nil {
			return fmt.Errorf("已有配置无法安全读取：%w", err)
		}
		if old != want {
			return errors.New("已有配置指向不同工作区或服务器，本次不会覆盖")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := prepareConfigDirectory(filepath.Dir(filename)); err != nil {
		return err
	}

	target, created, err := initWorkspace(absolute)
	if err != nil {
		return err
	}
	if !existing {
		if err := config.Save(filename, want); err != nil {
			// 不递归删除工作目录；保存失败时保留现场。
			return fmt.Errorf("工作目录已准备，但配置保存失败：%w", err)
		}
	}

	action := "已登记，保留原有内容"
	if created {
		action = "已创建并登记"
	}
	_, err = fmt.Fprintf(out,
		"工作目录%s：%s\n服务器：%s\n配置：%s\n",
		action, target, want.Server, filename)
	return err
}

func runConfig(args []string, out io.Writer) error {
	if len(args) != 0 {
		return errors.New("config 不接受额外参数")
	}
	filename, err := config.DefaultPath()
	if err != nil {
		return err
	}
	c, err := config.Load(filename)
	if err != nil {
		return fmt.Errorf("无法读取配置，请先执行 init：%w", err)
	}
	_, err = fmt.Fprintf(out,
		"服务器：%s\n工作目录：%s\n配置文件：%s\n",
		c.Server, c.Workspace, filename)
	return err
}
