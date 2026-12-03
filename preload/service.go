package preload

import (
	"io"
	"log"
	"os/exec"
	"strings"
	"sync"

	"github.com/kinfkong/ikatago-server/event"
	"github.com/kinfkong/ikatago-server/katago"
	"github.com/kinfkong/ikatago-server/utils"
)

// Service type
type Service struct {
	preloads []*PreloadInfo
}

var serviceInstance *Service
var serviceMu sync.Mutex

// GetService returns the singleton instance of the service of worker
func GetService() *Service {
	serviceMu.Lock()
	defer serviceMu.Unlock()

	if serviceInstance == nil {
		serviceInstance = &Service{
			preloads: make([]*PreloadInfo, 0),
		}
	}

	return serviceInstance
}

func (service *Service) PreloadCmd(extraInfo *string, readyChecker *katago.ReadyChecker, cmd *exec.Cmd) error {
	stdinReader, stdinWriter := io.Pipe()
	stdoutReader, err := cmd.StdoutPipe()
	if err != nil || stdoutReader == nil {
		log.Fatal(err)
	}
	stderrReader, err := cmd.StderrPipe()
	if err != nil || stderrReader == nil {
		log.Fatal(err)
	}
	cmd.Stdin = stdinReader
	preloadInfo := PreloadInfo{
		Key:            calculatePreloadKey(cmd),
		BufferedOutput: make([]BufferedOutputItem, 0),
		StdinWriter:    stdinWriter,
		StdoutReader:   stdoutReader,
		StderrReader:   stderrReader,
		StdinReader:    stdinReader,
	}

	extCmd, err := utils.GetCmdManager().PrepareCommand(utils.PrepareCommandArgs{
		ExtraInfo:   extraInfo,
		CommandType: "preload-katago",
		Cmd:         cmd,
		Username:    nil,
		ClientID:    nil,
	})
	if err != nil {
		preloadInfo.CleanUp()
		log.Printf("failed to prepare command: %+v\n", err)
		return err
	}

	preloadInfo.Cmd = extCmd
	if readyChecker != nil {
		readyChecker.OnReady = func() {
			log.Printf("INFO preload katago is ready: Detected by checker\n")
			go event.GetService().Publish(event.EventCommandReady, cmd)
		}
	}
	go func() {
		for {
			buffer := make([]byte, 1024*10)
			n, err := stdoutReader.Read(buffer)
			if err != nil {
				preloadInfo.CleanUp()
				if err == io.EOF {
					// done
					// log.Printf("DEBUG end reading1")
					break
				} else {
					log.Printf("ERROR failed read buffer1: %+v\n", err)
					break
				}
			}
			if n > 0 {
				if readyChecker != nil {
					readyChecker.AppendContent("stdout", string(buffer[:n]))
				}

			}
			if preloadInfo.AttachedCmd != nil {
				// attached
				if preloadInfo.AttachedCmd.Cmd != nil && preloadInfo.AttachedCmd.Cmd.Stdout != nil {
					// write to the attached cmd
					preloadInfo.AttachedCmd.Cmd.Stdout.Write(buffer[:n])
				}
			} else {
				// log.Printf("STDOUT: %s", string(buffer[:n]))
				preloadInfo.AppendBufferedOutput("stdout", buffer[:n])
			}
		}

	}()
	go func() {

		for {
			buffer := make([]byte, 1024*10)
			n, err := stderrReader.Read(buffer)
			if err != nil {
				preloadInfo.CleanUp()
				if err == io.EOF {
					// done
					// log.Printf("DEBUG end reading2")
					break
				} else {
					log.Printf("ERROR failed read buffer2: %+v\n", err)
					break
				}
			}
			if n > 0 {
				if readyChecker != nil {
					readyChecker.AppendContent("stderr", string(buffer[:n]))
				}
			}
			if preloadInfo.AttachedCmd != nil {
				// attached
				if preloadInfo.AttachedCmd.Cmd != nil && preloadInfo.AttachedCmd.Cmd.Stderr != nil {
					// write to the attached cmd
					preloadInfo.AttachedCmd.Cmd.Stderr.Write(buffer[:n])
				}
			} else {
				// log.Printf("STDERR: %s", string(buffer[:n]))

				preloadInfo.AppendBufferedOutput("stderr", buffer[:n])
			}
		}
	}()
	go func() {
		log.Printf("preloading cmd: %s\n", cmd.Args)
		katago.ChangePowerLimit()
		service.addPreload(&preloadInfo)
		err = utils.GetCmdManager().RunCommand(extCmd)
		preloadInfo.CleanUp()
		if err != nil {
			log.Printf("PRELOAD RUN done error: %+v", err)
		}
		service.removePreload(&preloadInfo)
		log.Printf("quitted preload cmd: %s\n", cmd.Args)
	}()

	return nil
}
func calculatePreloadKey(cmd *exec.Cmd) string {
	return strings.Join(cmd.Args, " ")
}

func (service *Service) RunOrAttach(cmd *utils.ExtendedCmd) error {
	key := calculatePreloadKey(cmd.Cmd)
	var preloadInfo *PreloadInfo = service.findPreloadAndMarkAttached(key)
	if preloadInfo == nil {
		// not found preload, run directly
		// log.Printf("INFO PRELOAD: directly run: %s", cmd.Cmd.Args)
		return utils.GetCmdManager().RunCommand(cmd)
	} else {
		preloadInfo.Attached = true
		preloadInfo.AttachedCmd = cmd
		// write buffered message
		writeBufferedOutput(preloadInfo, cmd)
		go func() {
			buffer := make([]byte, 1024*10)
			for {
				n, err := cmd.Cmd.Stdin.Read(buffer)
				if err != nil {
					if err == io.EOF {
						// done
						// log.Printf("DEBUG end reading3")
						break
					} else {
						// log.Printf("ERROR failed read buffer3: %+v\n", err)
						break
					}
				}
				// write to the parent command
				preloadInfo.StdinWriter.Write(buffer[:n])
			}
		}()

		err := utils.GetCmdManager().AttachCommand(cmd, preloadInfo.Cmd)
		if err != nil {
			log.Printf("ERROR failed to attach command: %+v\n", err)
		}
		log.Printf("INFO PRELOAD attached command ended: %s", cmd.ID)
		return err
	}

}
func writeBufferedOutput(preloadInfo *PreloadInfo, cmd *utils.ExtendedCmd) {
	if preloadInfo == nil || cmd == nil || cmd.Cmd == nil {
		return
	}
	preloadInfo.mu.Lock()
	defer preloadInfo.mu.Unlock()
	for _, item := range preloadInfo.BufferedOutput {
		if item.Where == "stdout" {
			if cmd.Cmd.Stdout != nil {
				cmd.Cmd.Stdout.Write(item.Data)
			}
		}
		if item.Where == "stderr" {
			if cmd.Cmd.Stderr != nil {
				cmd.Cmd.Stderr.Write(item.Data)
			}
		}
	}
}
func (service *Service) addPreload(preloadInfo *PreloadInfo) {
	serviceMu.Lock()
	defer serviceMu.Unlock()
	service.preloads = append(service.preloads, preloadInfo)
}

func (service *Service) removePreload(preloadInfo *PreloadInfo) {
	serviceMu.Lock()
	defer serviceMu.Unlock()
	newPreloads := make([]*PreloadInfo, 0)
	for i := range service.preloads {
		if service.preloads[i].Cmd.ID == preloadInfo.Cmd.ID {
			continue
		}
		newPreloads = append(newPreloads, service.preloads[i])
	}
	service.preloads = newPreloads
}

func (service *Service) findPreloadAndMarkAttached(key string) *PreloadInfo {
	serviceMu.Lock()
	defer serviceMu.Unlock()

	var preloadInfo *PreloadInfo = nil
	for i := range service.preloads {
		if service.preloads[i].Key == key && !service.preloads[i].Attached {
			preloadInfo = service.preloads[i]
			break
		}
	}

	if preloadInfo == nil {
		return nil
	}
	if preloadInfo.Cmd == nil {
		// no cmd yet
		return nil
	}
	cmd := utils.GetCmdManager().GetCmdByID(preloadInfo.Cmd.ID)
	if cmd == nil {
		log.Printf("WARNING: found a preload without cmd added: cmdID: %s\n", preloadInfo.Cmd.ID)
		return nil
	}
	preloadInfo.Attached = true
	return preloadInfo
}
