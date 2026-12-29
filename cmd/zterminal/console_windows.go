//go:build windows

package main

import "os"

func openLoginConsole() (
	input *os.File,
	output *os.File,
	closeConsole func(),
	err error,
) {
	input, err = os.OpenFile("CONIN$", os.O_RDONLY, 0)
	if err != nil {
		return nil, nil, nil, err
	}
	output, err = os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		_ = input.Close()
		return nil, nil, nil, err
	}
	return input, output, func() {
		_ = input.Close()
		_ = output.Close()
	}, nil
}
