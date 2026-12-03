//go:build windows
// +build windows

package utils

import (
	"os/exec"
	"strconv"
)

func KillProcessAndChildren(pid int) error {
	killCmd := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
	return killCmd.Run()
}

func SubProcessMaxMemory(pid int) (float64, int, error) {
	// not supported yet
	return 0, 0, nil
}

func SubProcessMaxCPU(pid int) (float64, int, error) {
	// not supported yet
	return 0, 0, nil
}
