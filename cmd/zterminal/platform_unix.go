//go:build !windows

package main

import (
	"errors"
	"os"
	"syscall"
)

func platformPauseSignal() os.Signal {
	return syscall.SIGTSTP
}

func checkSingleLink(target string, info os.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("无法检查文件硬链接数量")
	}
	if stat.Nlink != 1 {
		return errors.New("首版不支持多重硬链接文件")
	}
	return nil
}
