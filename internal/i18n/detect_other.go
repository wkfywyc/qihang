//go:build !windows

package i18n

func Detect() string { return detectEnv() }
