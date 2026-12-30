package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"golang.org/x/term"

	"zecery.local/zterminal/internal/api"
	"zecery.local/zterminal/internal/config"
	"zecery.local/zterminal/internal/credentials"
	"zecery.local/zterminal/internal/session"
)

// 密码从控制终端读取，不接受命令行参数或重定向输入。
// SIGKILL 无法捕获，因此无法保证在强制杀死进程时恢复终端。
func readLoginInput() (string, string, error) {
	tty, display, closeConsole, err := openLoginConsole()
	if err != nil {
		return "", "", errors.New("需要可交互终端，不能通过管道提交密码")
	}
	defer closeConsole()

	fd := int(tty.Fd())
	if !term.IsTerminal(fd) {
		return "", "", errors.New("当前输入不是终端")
	}

	if _, err := fmt.Fprint(display, "用户名或邮箱："); err != nil {
		return "", "", err
	}
	username, err := bufio.NewReader(tty).ReadString('\n')
	if err != nil {
		return "", "", errors.New("读取用户名失败")
	}
	username = strings.TrimSpace(username)
	if username == "" || len(username) > 1024 {
		return "", "", errors.New("用户名为空或过长")
	}

	state, err := term.GetState(fd)
	if err != nil {
		return "", "", errors.New("无法获取终端状态")
	}

	interrupt := make(chan os.Signal, 1)
	signal.Notify(
		interrupt,
		os.Interrupt,
		syscall.SIGTERM,
		syscall.SIGHUP,
		platformPauseSignal(),
	)
	defer signal.Stop(interrupt)
	defer term.Restore(fd, state)

	if _, err := fmt.Fprint(display, "密码（不回显）："); err != nil {
		return "", "", err
	}

	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		data, err := readConsolePassword(fd)
		done <- result{data: data, err: err}
	}()

	select {
	case <-interrupt:
		_ = term.Restore(fd, state)
		fmt.Fprintln(display)
		return "", "", errors.New("已取消密码输入")

	case value := <-done:
		_ = term.Restore(fd, state)
		fmt.Fprintln(display)
		if value.err != nil {
			return "", "", fmt.Errorf("Password input failed: %w", value.err)
		}
		if len(value.data) == 0 || len(value.data) > 16384 {
			return "", "", errors.New("密码为空或过长")
		}
		password := string(value.data)
		for i := range value.data {
			value.data[i] = 0
		}
		// 清零字节缓冲区不代表能擦除 Go 字符串及其所有内存副本。
		return username, password, nil
	}
}

func runLogin(args []string, out io.Writer) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := fmt.Fprintln(out,
			"用法：zterminal login\n使用已配置服务器；用户名和密码通过终端交互输入。")
		return err
	}
	if len(args) != 0 {
		return errors.New("login 不接受参数；密码不能放在命令行中")
	}

	configFile, err := config.DefaultPath()
	if err != nil {
		return err
	}
	settings, err := config.Load(configFile)
	if err != nil {
		return errors.New("无法安全读取配置，请先执行 init")
	}
	credentialFile, err := credentials.DefaultPath()
	if err != nil {
		return err
	}
	if inside(credentialFile, settings.Workspace) {
		return errors.New("凭据文件不能放在同步工作目录内")
	}

	client, err := api.New(settings.Server)
	if err != nil {
		return err
	}
	defer client.Close()

	username, password, err := readLoginInput()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP,
	)
	defer stop()

	user, err := session.Login(
		ctx, client, settings.Server, credentialFile, username, password,
	)
	password = ""
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(out,
		"登录成功：%s（UID %d）\n凭据已保存到工作目录外；未执行同步。\n",
		user.Username, user.UID)
	return err
}

func runLogout(args []string, out io.Writer) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := fmt.Fprintln(out,
			"用法：zterminal logout\n只删除本机凭据，不删除同步文件，不撤销服务器 JWT。")
		return err
	}
	if len(args) != 0 {
		return errors.New("logout 不接受额外参数")
	}
	filename, err := credentials.DefaultPath()
	if err != nil {
		return err
	}
	if err := session.Logout(filename); err != nil {
		return errors.New("无法安全清除本地凭据，请检查配置目录权限")
	}
	_, err = fmt.Fprintln(out,
		"本机登录凭据已清除；配置和同步文件保留，服务器 JWT 未撤销。")
	return err
}
