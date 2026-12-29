//go:build !windows

package main

import "os"

func openLoginConsole() (
	input *os.File,
	output *os.File,
	closeConsole func(),
	err error,
) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, nil, err
	}
	return tty, tty, func() { _ = tty.Close() }, nil
}
