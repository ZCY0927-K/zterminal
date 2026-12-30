//go:build windows

package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"sync"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var consoleKernel = windows.NewLazySystemDLL("kernel32.dll")
var writeConsoleW = consoleKernel.NewProc("WriteConsoleW")
var readConsoleW = consoleKernel.NewProc("ReadConsoleW")

func writeUnicode(handle windows.Handle, text string) error {
	data := utf16.Encode([]rune(text))
	for len(data) > 0 {
		var written uint32
		ok, _, err := writeConsoleW.Call(
			uintptr(handle),
			uintptr(unsafe.Pointer(&data[0])),
			uintptr(len(data)),
			uintptr(unsafe.Pointer(&written)),
			0,
		)
		if ok == 0 {
			return err
		}
		if written == 0 || int(written) > len(data) {
			return errors.New("Windows console write failed")
		}
		data = data[written:]
	}
	return nil
}

// 仅对真实控制台转换输出。
// 文件重定向和管道仍保留普通 UTF-8 输出。
func unicodeOutput(original *os.File) (*os.File, func()) {
	handle := windows.Handle(original.Fd())
	var mode uint32
	if windows.GetConsoleMode(handle, &mode) != nil {
		return original, func() {}
	}

	reader, writer, err := os.Pipe()
	if err != nil {
		return original, func() {}
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		defer reader.Close()
		input := bufio.NewReader(reader)
		for {
			character, _, err := input.ReadRune()
			if err == io.EOF {
				return
			}
			if err != nil {
				return
			}
			// 逐个字符输出，保证无换行的交互提示也及时出现。
			_ = writeUnicode(handle, string(character))
		}
	}()

	var once sync.Once
	closeOutput := func() {
		once.Do(func() {
			_ = writer.Close()
			<-done
		})
	}
	return writer, closeOutput
}

// 保留函数名，方便复用既有 main 生命周期。
// 不再修改任何控制台代码页。
func setupConsoleEncoding() func() {
	originalOut, originalErr := os.Stdout, os.Stderr
	output, finishOut := unicodeOutput(originalOut)
	errorOutput, finishErr := unicodeOutput(originalErr)
	os.Stdout, os.Stderr = output, errorOutput

	var once sync.Once
	return func() {
		once.Do(func() {
			os.Stdout, os.Stderr = originalOut, originalErr
			finishOut()
			finishErr()
		})
	}
}

func openLoginConsole() (
	input *os.File,
	output *os.File,
	closeConsole func(),
	err error,
) {
	input, err = os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, nil, err
	}

	// 提示输出也走 Unicode 控制台适配。
	return input, os.Stderr, func() {
		_ = input.Close()
	}, nil
}

func readConsolePassword(fd int) ([]byte, error) {
	handle := windows.Handle(fd)
	var original uint32
	if err := windows.GetConsoleMode(handle, &original); err != nil {
		return nil, err
	}

	mode := original |
		windows.ENABLE_LINE_INPUT |
		windows.ENABLE_PROCESSED_INPUT
	mode &^= windows.ENABLE_ECHO_INPUT

	if err := windows.SetConsoleMode(handle, mode); err != nil {
		return nil, err
	}
	defer windows.SetConsoleMode(handle, original)

	var characters []uint16
	for {
		buffer := make([]uint16, 256)
		var received uint32
		ok, _, err := readConsoleW.Call(
			uintptr(handle),
			uintptr(unsafe.Pointer(&buffer[0])),
			uintptr(len(buffer)),
			uintptr(unsafe.Pointer(&received)),
			0,
		)
		if ok == 0 {
			return nil, err
		}
		if received == 0 || int(received) > len(buffer) {
			return nil, errors.New("Windows console input interrupted")
		}
		for _, character := range buffer[:received] {
			if character == '\r' || character == '\n' {
				password := []byte(string(utf16.Decode(characters)))
				for i := range characters {
					characters[i] = 0
				}
				return password, nil
			}
			characters = append(characters, character)
			if len(characters) > 16384 {
				return nil, errors.New("Password input too long")
			}
		}
	}
}
