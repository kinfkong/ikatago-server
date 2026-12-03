package utils

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/jaypipes/ghw"
	"github.com/jaypipes/ghw/pkg/pci"
	"github.com/jaypipes/pcidb"
	"github.com/kinfkong/ikatago-server/errors"
)

type HardwareInfo struct {
	GPU    *ghw.GPUInfo    `json:"gpu"`
	CPU    *ghw.CPUInfo    `json:"cpu"`
	Block  *ghw.BlockInfo  `json:"block"`
	Memory *ghw.MemoryInfo `json:"memory"`
}
type GPUInfo struct {
	GPUs []string `json:"gpus"`
}

var gHardwareInfo *HardwareInfo = nil
var gGPUInfo *GPUInfo = nil

func GetGPUInfo(useGPUs *string) []string {
	if gGPUInfo != nil {
		return gGPUInfo.GPUs
	}
	gpuInfo := &GPUInfo{
		GPUs: make([]string, 0),
	}
	hardwareInfo := GetHardwareInfo(useGPUs)
	if hardwareInfo == nil || hardwareInfo.GPU == nil {
		// log.Warnf("Error getting GPU info: %v", err)
	} else {
		if hardwareInfo.GPU.GraphicsCards != nil {
			for _, card := range hardwareInfo.GPU.GraphicsCards {
				if card == nil || card.DeviceInfo == nil || card.DeviceInfo.Product == nil {
					continue
				}
				gpuInfo.GPUs = append(gpuInfo.GPUs, card.DeviceInfo.Product.Name)
			}
		}
	}
	gGPUInfo = gpuInfo
	return gpuInfo.GPUs
}

func GetCPUInfo(useGPUs *string) []string {
	if gGPUInfo != nil {
		return gGPUInfo.GPUs
	}
	gpuInfo := &GPUInfo{
		GPUs: make([]string, 0),
	}
	hardwareInfo := GetHardwareInfo(useGPUs)
	if hardwareInfo == nil || hardwareInfo.CPU == nil {
		// log.Warnf("Error getting GPU info: %v", err)
	} else {
		if hardwareInfo.CPU.Processors != nil {
			for _, processor := range hardwareInfo.CPU.Processors {
				for range processor.Cores {
					// TODO mock
					gpuInfo.GPUs = append(gpuInfo.GPUs, "CPU")
					// gpuInfo.GPUs = append(gpuInfo.GPUs, processor.Model)
				}

			}
		}
	}
	gGPUInfo = gpuInfo
	return gpuInfo.GPUs
}

func GetGPUInfoFilterByUseGPUs(isCPU bool, useGPUs *string) []string {
	var gpus []string
	if isCPU {
		gpus = GetCPUInfo(useGPUs)
	} else {
		gpus = GetGPUInfo(useGPUs)
	}

	if useGPUs == nil || len(*useGPUs) == 0 {
		// no constraint
		return gpus
	}
	filteredGPUs := make([]string, 0)
	useGPUslice := strings.Split(*useGPUs, ",")
	for _, useGPU := range useGPUslice {
		gpuIndex, err := strconv.Atoi(strings.TrimSpace(useGPU))
		if err == nil && gpuIndex < len(gpus) {
			filteredGPUs = append(filteredGPUs, gpus[gpuIndex])
		}
	}
	return filteredGPUs
}
func GetHardwareInfo(useGPUs *string) *HardwareInfo {
	if gHardwareInfo != nil {
		return gHardwareInfo
	}
	hardwareInfo := &HardwareInfo{}
	gpu, err := interceptGPUInfo(useGPUs)
	if gpu == nil {
		gpu, err = ghw.GPU()
	}
	if err != nil {
	} else {
		hardwareInfo.GPU = gpu
	}
	// check if need to override the gpu info
	if os.Getenv("OVERRIDE_GPU_NAME") != "" {
		if hardwareInfo.GPU != nil && hardwareInfo.GPU.GraphicsCards != nil {
			for _, card := range hardwareInfo.GPU.GraphicsCards {
				if card == nil || card.DeviceInfo == nil || card.DeviceInfo.Product == nil {
					continue
				}
				if strings.HasPrefix(card.DeviceInfo.Product.Name, "$") {
					continue
				}
				card.DeviceInfo.Product.Name = os.Getenv("OVERRIDE_GPU_NAME")
			}
		}
	}
	cpu, err := ghw.CPU()
	if err != nil {
		// log.Warnf("Error getting CPU info: %v", err)
	} else {
		hardwareInfo.CPU = cpu
	}

	block, err := ghw.Block()
	if err != nil {
		// log.Warnf("Error getting block storage info: %v", err)
	} else {
		hardwareInfo.Block = block
	}

	memory, err := ghw.Memory()
	if err != nil {
		// log.Warnf("Error getting memory info: %v", err)
	} else {
		hardwareInfo.Memory = memory
	}
	gHardwareInfo = hardwareInfo
	return hardwareInfo
}

func interceptGPUInfo(useGPUs *string) (*ghw.GPUInfo, error) {
	if runtime.GOOS == "darwin" {
		// mock for mac to make it work
		return &ghw.GPUInfo{
			GraphicsCards: []*ghw.GraphicsCard{
				{
					DeviceInfo: &pci.Device{
						Product: &pcidb.Product{
							Name: "Apple M1 2020",
						},
						Vendor:               &pcidb.Vendor{},
						Subsystem:            &pcidb.Product{},
						Class:                &pcidb.Class{},
						Subclass:             &pcidb.Subclass{},
						ProgrammingInterface: &pcidb.ProgrammingInterface{},
					},
				},
				{
					DeviceInfo: &pci.Device{
						Product: &pcidb.Product{
							Name: "Apple M1 2020",
						},
						Vendor:               &pcidb.Vendor{},
						Subsystem:            &pcidb.Product{},
						Class:                &pcidb.Class{},
						Subclass:             &pcidb.Subclass{},
						ProgrammingInterface: &pcidb.ProgrammingInterface{},
					},
				},
			},
		}, nil
	} else if runtime.GOOS == "linux" {
		// read from nvidia-smi
		if useGPUs != nil && len(*useGPUs) > 0 {
			// more specific gpus info
			// NOTE: the sepator is , in ikatago-server but " " in ikatago-daemon
			gpus := strings.Split(*useGPUs, ",")
			maxGPUIndex := 0
			for _, gpu := range gpus {
				gpuIndex, err := GetJSONIntNumber(gpu)
				if err != nil {
					continue
				}
				if gpuIndex > maxGPUIndex {
					maxGPUIndex = gpuIndex
				}
			}
			gpuInfo := &ghw.GPUInfo{
				GraphicsCards: make([]*ghw.GraphicsCard, maxGPUIndex+1),
			}
			for i := 0; i <= maxGPUIndex; i++ {
				gpuInfo.GraphicsCards[i] = &ghw.GraphicsCard{
					DeviceInfo: &pci.Device{
						Product: &pcidb.Product{
							Name: "$PLACEHOLDER_GPU",
						},
						Vendor:               &pcidb.Vendor{},
						Subsystem:            &pcidb.Product{},
						Class:                &pcidb.Class{},
						Subclass:             &pcidb.Subclass{},
						ProgrammingInterface: &pcidb.ProgrammingInterface{},
					},
				}
				isUsed := false
				for _, gpu := range gpus {
					gpuIndex, err := GetJSONIntNumber(gpu)
					if err != nil {
						continue
					}
					if gpuIndex == i {
						isUsed = true
						break
					}
				}
				if isUsed {
					isError := true
					cmd := exec.Command("bash", "-c", "nvidia-smi -q -i "+strconv.Itoa(i)+" | grep \"Product Name\" | sed \"s/.*Product Name.*:\\(.*\\)$/\\1/g\"")
					response, err := cmd.CombinedOutput()
					if err != nil {
						isError = true
					} else {
						// parse the response
						products := strings.Split(string(response), "\n")
						for _, productName := range products {
							if len(productName) == 0 {
								continue
							}
							isError = false
							name := strings.TrimSpace(productName)
							gpuInfo.GraphicsCards[i] = &ghw.GraphicsCard{
								DeviceInfo: &pci.Device{
									Product: &pcidb.Product{
										Name: name,
									},
									Vendor:               &pcidb.Vendor{},
									Subsystem:            &pcidb.Product{},
									Class:                &pcidb.Class{},
									Subclass:             &pcidb.Subclass{},
									ProgrammingInterface: &pcidb.ProgrammingInterface{},
								},
							}
						}
					}
					if isError {
						gpuInfo.GraphicsCards[i] = &ghw.GraphicsCard{
							DeviceInfo: &pci.Device{
								Product: &pcidb.Product{
									Name: "$ERROR_GPU",
								},
								Vendor:               &pcidb.Vendor{},
								Subsystem:            &pcidb.Product{},
								Class:                &pcidb.Class{},
								Subclass:             &pcidb.Subclass{},
								ProgrammingInterface: &pcidb.ProgrammingInterface{},
							},
						}
					}
				}
			}

			return gpuInfo, nil
		} else {
			gpuInfo := &ghw.GPUInfo{
				GraphicsCards: []*ghw.GraphicsCard{},
			}

			cmd := exec.Command("bash", "-c", "nvidia-smi -q | grep \"Product Name\" | sed \"s/.*Product Name.*:\\(.*\\)$/\\1/g\"")
			response, err := cmd.CombinedOutput()
			if err != nil {
				return nil, errors.CreateError(400, "nvidia not supported")
			}

			// parse the response
			products := strings.Split(string(response), "\n")
			for _, productName := range products {
				if len(productName) == 0 {
					continue
				}
				name := strings.TrimSpace(productName)
				gpuInfo.GraphicsCards = append(gpuInfo.GraphicsCards, &ghw.GraphicsCard{
					DeviceInfo: &pci.Device{
						Product: &pcidb.Product{
							Name: name,
						},
						Vendor:               &pcidb.Vendor{},
						Subsystem:            &pcidb.Product{},
						Class:                &pcidb.Class{},
						Subclass:             &pcidb.Subclass{},
						ProgrammingInterface: &pcidb.ProgrammingInterface{},
					},
				})
			}
			return gpuInfo, nil
		}
	}
	return nil, nil
}
