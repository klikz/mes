//go:build !windows

package main

import "errors"

func isWindowsService() bool { return false }
func runService()            {}
func runServiceDebug()       {}

func serviceCommand(_ string, _ []string) error {
	return errors.New("Windows xizmati faqat Windows'da qo'llab-quvvatlanadi")
}
