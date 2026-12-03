//go:build !windows
// +build !windows

package utils

import (
	"log"
	"syscall"
	"time"

	ps "github.com/mitchellh/go-ps"
	processlib "github.com/shirou/gopsutil/v3/process"
)

func KillProcessAndChildren(pid int) error {
	processes, err := ps.Processes()
	if err != nil {
		log.Printf("ERROR failed to get proccesses: %+v", err)
		return err
	}
	return _killProcessAndChildren(pid, processes)
}

func _killProcessAndChildren(pid int, procceses []ps.Process) error {
	// kill the children first
	for _, p := range procceses {
		if p.PPid() == pid {
			err := _killProcessAndChildren(p.Pid(), procceses)
			if err != nil {
				// log.Printf("Failed to kill process: %+v", err)
				return err
			}
		}
	}
	// kill the current process
	return syscall.Kill(pid, syscall.SIGKILL)

}

func _processMemory(pid int) (float64, error) {
	p, err := processlib.NewProcess(int32(pid))
	if err != nil {
		return 0, err
	}
	memoryInfo, err := p.MemoryInfo()
	if err != nil {
		return 0, err
	}
	return float64(memoryInfo.RSS) / 1024 / 1024, nil
}

func _processCPU(pid int) (float64, error) {
	p, err := processlib.NewProcess(int32(pid))
	if err != nil {
		return 0, err
	}
	cpuInfo, err := p.Percent(time.Duration(0.5 * float64(time.Second)))
	if err != nil {
		return 0, err
	}
	return cpuInfo, nil
}

func SubProcessMaxMemory(pid int) (float64, int, error) {
	processes, err := ps.Processes()
	if err != nil {
		log.Printf("ERROR failed to get proccesses: %+v", err)
		return 0, 0, err
	}
	return _subProcessMaxMemory(pid, processes)
}

func _subProcessMaxMemory(pid int, procceses []ps.Process) (float64, int, error) {
	maxMemoryPid := pid
	maxMem, err := _processMemory(pid)
	if err != nil {
		return 0, 0, err
	}
	for _, p := range procceses {
		if p.PPid() == pid {
			mem, maxMemorySubPid, err := _subProcessMaxMemory(p.Pid(), procceses)
			if err != nil {
				// log.Printf("Failed to kill process: %+v", err)
				return 0, 0, err
			}
			if mem > maxMem {
				maxMemoryPid = maxMemorySubPid
				maxMem = mem
			}
		}
	}
	return maxMem, maxMemoryPid, nil
}

func SubProcessMaxCPU(pid int) (float64, int, error) {
	processes, err := ps.Processes()
	if err != nil {
		log.Printf("ERROR failed to get proccesses: %+v", err)
		return 0, 0, err
	}
	return _subProcessMaxCPU(pid, processes)
}

func _subProcessMaxCPU(pid int, procceses []ps.Process) (float64, int, error) {
	maxCPUPid := pid
	maxCPU, err := _processCPU(pid)
	if err != nil {
		return 0, 0, err
	}
	for _, p := range procceses {
		if p.PPid() == pid {
			cpu, maxCPUSubPid, err := _subProcessMaxCPU(p.Pid(), procceses)
			if err != nil {
				// log.Printf("Failed to kill process: %+v", err)
				return 0, 0, err
			}
			if cpu > maxCPU {
				maxCPUPid = maxCPUSubPid
				maxCPU = cpu
			}
		}
	}
	return maxCPU, maxCPUPid, nil
}
