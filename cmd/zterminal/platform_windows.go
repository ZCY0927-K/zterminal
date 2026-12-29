//go:build windows

package main

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func platformPauseSignal() os.Signal {
	// Windows 没有 Unix 暂停信号。
	return os.Interrupt
}

func checkSingleLink(target string, info os.FileInfo) error {
	file, err := os.Open(target)
	if err != nil {
		return errors.New("无法打开文件检查硬链接数量")
	}
	defer file.Close()

	var attributes windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(
		windows.Handle(file.Fd()), &attributes,
	); err != nil {
		return errors.New("无法检查 Windows 文件硬链接数量")
	}
	if attributes.NumberOfLinks != 1 {
		return errors.New("首版不支持多重硬链接文件")
	}
	return nil
}
