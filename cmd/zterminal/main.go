package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const version = "0.1.0"

const helpText = `Zecery Terminal — CodeRepo 命令行客户端
 
用法：
  zterminal help
  zterminal version
  zterminal init --dir <工作目录> [--server <HTTPS 地址>]
  zterminal config
  zterminal login
  zterminal logout
  zterminal quota
  zterminal push [--dry-run] [--delete]
  zterminal pull [--dry-run] [--delete]
 
工作区：
  --dir 指定同步目录的完整路径，不自动追加子目录。
  仅同步该目录内部，不扫描上级源码、配置或备份。
  父目录必须存在，拒绝符号链接路径。
  已有不同工作区或服务器配置不会被静默覆盖。
 
认证：
  login 交互输入用户名和原始密码，密码不回显。
  工具按主站协议进行 SHA-256 预处理。
  凭据保存在工作区外的私有配置目录，不保存密码。
  logout 只删除本机凭据，不撤销服务器 JWT。
 
同步：
  push：本地 → 服务器；pull：服务器 → 本地。
  --dry-run 只显示计划，但会联网读取远端信息。
  默认保留目标端独有文件。
  --delete 删除目标端独有条目；执行前显示清单并要求输入 yes。
  传输或删除失败立即停止，已完成的操作不会整体回滚。
  相同内容跳过；版本变化或同名类型冲突时停止。
 
限制：
  不兼容 Git，不提供远程 Shell，不执行用户代码。
  首版单文件处理上限 64 MiB，上传另受服务器配额和代理限制。
  同步期间请勿让其他程序修改工作区。
`

func run(args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		_, err := io.WriteString(out, helpText)
		return err
	}

	switch args[0] {
	case "help", "--help", "-h":
		if len(args) != 1 {
			return errors.New("help 不接受额外参数")
		}
		_, err := io.WriteString(out, helpText)
		return err

	case "version", "--version":
		if len(args) != 1 {
			return errors.New("version 不接受额外参数")
		}
		_, err := fmt.Fprintf(out, "Zecery Terminal %s\n", version)
		return err

	case "init":
		return runInit(args[1:], out, errOut)

	case "config":
		return runConfig(args[1:], out)

	case "login":
		return runLogin(args[1:], out)

	case "logout":
		return runLogout(args[1:], out)

	case "quota":
		return runQuota(args[1:], out)

	case "push", "pull":
		return runSync(args[0], args[1:], out, errOut)

	default:
		return fmt.Errorf("未知命令 %q；请运行 zterminal help", args[0])
	}
}

func initWorkspace(directory string) (string, bool, error) {
	if directory == "" {
		return "", false, errors.New("必须指定工作目录")
	}
	target, err := filepath.Abs(directory)
	if err != nil {
		return "", false, err
	}
	if target == filepath.Dir(target) {
		return "", false, errors.New("不能使用文件系统根目录作为工作区")
	}

	parent := filepath.Dir(target)
	real, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", false, fmt.Errorf("父目录不存在或无法访问：%w", err)
	}
	if filepath.Clean(real) != parent {
		return "", false, errors.New("父目录及其上级路径不能包含符号链接")
	}
	parentInfo, err := os.Stat(parent)
	if err != nil {
		return "", false, err
	}
	if !parentInfo.IsDir() {
		return "", false, errors.New("工作区父路径不是目录")
	}

	info, err := os.Lstat(target)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return "", false, errors.New("工作区必须是普通目录，不能是文件或符号链接")
		}
		if _, err := os.Lstat(filepath.Join(target, "go.mod")); err == nil {
			return "", false, errors.New("目标包含 go.mod，不能把源码项目当成同步工作区")
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", false, err
		}
		return target, false, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", false, err
	}
	if err := os.Mkdir(target, 0700); err != nil {
		return "", false, fmt.Errorf("创建工作区失败：%w", err)
	}
	return target, true, nil
}

func main() {
	restoreEncoding := setupConsoleEncoding()
	defer restoreEncoding()
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "错误：", err)
		restoreEncoding()
		os.Exit(1)
	}
}
