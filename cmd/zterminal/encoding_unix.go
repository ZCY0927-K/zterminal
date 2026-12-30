//go:build !windows

package main

import "golang.org/x/term"

func setupConsoleEncoding() func() {
	return func() {}
}

func readConsolePassword(fd int) ([]byte, error) {
	return term.ReadPassword(fd)
}
