package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"zecery.local/zterminal/internal/api"
	"zecery.local/zterminal/internal/config"
	"zecery.local/zterminal/internal/credentials"
)

func runQuota(args []string, out io.Writer) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := fmt.Fprintln(out,
			"用法：zterminal quota\n查询当前登录账号的配额；不上传、下载或删除文件。")
		return err
	}
	if len(args) != 0 {
		return errors.New("quota 不接受额外参数")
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
		return errors.New("凭据文件不能位于同步工作区")
	}
	value, err := credentials.Load(credentialFile, settings.Server)
	if err != nil {
		return errors.New("无法安全读取匹配当前服务器的凭据，请执行 login")
	}

	client, err := api.New(settings.Server)
	if err != nil {
		return err
	}
	defer client.Close()

	ctx, stop := signal.NotifyContext(
		context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP,
	)
	defer stop()

	space, err := client.Quota(ctx, value.Token)
	if err != nil {
		var responseError *api.HTTPError
		if errors.As(err, &responseError) && responseError.Status == 401 {
			return errors.New("登录已过期或被撤销，请重新执行 login")
		}
		return err
	}

	_, err = fmt.Fprintf(out,
		"服务器：%s\n账号 UID：%d\n"+
			"已用空间：%d B（%.2f MiB）\n"+
			"总空间：%d B（%.2f MiB）\n"+
			"剩余空间：%d B（%.2f MiB）\n"+
			"单文件上限：%d B（%.2f MiB）\n"+
			"文件数：%d\n目录数：%d\n超额：%t\n",
		settings.Server, value.UID,
		space.UsedBytes, float64(space.UsedBytes)/1048576,
		space.TotalLimitBytes, float64(space.TotalLimitBytes)/1048576,
		space.RemainingBytes, float64(space.RemainingBytes)/1048576,
		space.FileLimitBytes, float64(space.FileLimitBytes)/1048576,
		space.Files, space.Directories, space.OverQuota,
	)
	return err
}
