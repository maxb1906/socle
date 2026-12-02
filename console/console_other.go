//go:build !windows

package console

func launchedAlone() bool { return false }

func hideConsole() {}
