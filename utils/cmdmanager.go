package utils

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/kinfkong/ikatago-server/event"
	uuid "github.com/satori/go.uuid"
)

var cmdManagerInstance *CmdManager
var cmdManagerMu sync.Mutex

type ExtendedCmd struct {
	// ID is the id of the command, assigned internally
	ID            string
	CommandType   string  `json:"commandType"`
	Ready         bool    `json:"ready"`
	ParentCmdID   *string `json:"parentCmdId"`
	AttachedCmdID *string `json:"attachedCmdId"`
	// Cmd the command it self
	Cmd *exec.Cmd
	// ParentCmd that attached
	ParentCmd *ExtendedCmd
	// Username the ikatago user that runs this command
	Username     *string
	StartedAt    *time.Time
	ReadyAt      *time.Time
	ClientClosed bool
	CmdError     error
	LastStderr   *string
	ClientID     *string
	ExtraInfo    map[string]interface{} `json:"extraInfo,omitempty"`
}

func (ecmd *ExtendedCmd) CleanUp() {
	if ecmd.Cmd == nil {
		return
	}
	// only for attaching cmd (mock cmd)
	if ecmd.ParentCmd == nil {
		return
	}
	// some dummpy command to mock run
	ecmd.Cmd.Path = "can-nerver-run"
	ecmd.Cmd.Args = make([]string, 0)
	// fmt.Printf("running mock command to cleanup\n")
	ecmd.Cmd.Run()
}

type CommandInfo struct {
	ID            string                 `json:"id"`
	CommandType   string                 `json:"commandType"`
	ClientID      *string                `json:"clientId"`
	Ready         bool                   `json:"ready"`
	ParentCmdID   *string                `json:"parentCmdId"`
	AttachedCmdID *string                `json:"attachedCmdId"`
	Username      *string                `json:"username"`
	StartedAt     *time.Time             `json:"startedAt"`
	ReadyAt       *time.Time             `json:"readyAt"`
	Path          string                 `json:"path"`
	Args          []string               `json:"args"`
	Env           []string               `json:"env"`
	Dir           string                 `json:"dir"`
	Pid           *int                   `json:"pid"`
	CmdError      *string                `json:"-"`
	ExtraInfo     map[string]interface{} `json:"extraInfo,omitempty"`
}

type PrepareCommandArgs struct {
	ExtraInfo   *string
	Username    *string
	CommandType string
	Cmd         *exec.Cmd
	ClientID    *string
}

type CmdManager struct {
	cmds          []*ExtendedCmd
	FailedCmds    []*ExtendedCmd
	cpuExceededAt map[string]time.Time
}

// GetCmdManager returns the singleton instance of the cmd manager
func GetCmdManager() *CmdManager {
	cmdManagerMu.Lock()
	defer cmdManagerMu.Unlock()

	if cmdManagerInstance == nil {
		cmdManagerInstance = &CmdManager{
			cmds:          make([]*ExtendedCmd, 0),
			FailedCmds:    make([]*ExtendedCmd, 0),
			cpuExceededAt: make(map[string]time.Time),
		}
		event.GetService().Subscribe(event.EventCommandReady, cmdManagerInstance.CommandReadyHandler)
		event.GetService().Subscribe(event.EventCommandStderrOutput, cmdManagerInstance.CommandStderrOutputHandler)
		go func() {
			for {
				cmdManagerInstance.MemoryAndCPUCheck()
				time.Sleep(15 * time.Second)
			}
		}()

	}
	return cmdManagerInstance
}

func (cmdManager *CmdManager) MemoryAndCPUCheck() {
	cmdManagerMu.Lock()
	defer cmdManagerMu.Unlock()
	var limitedMaxMem *float64 = nil
	var limitedMaxCpu *float64 = nil
	var limitedMaxCpuTime *float64 = nil
	if os.Getenv("KATAGO_LIMITED_MEMORY") != "" && os.Getenv("KATAGO_LIMITED_MEMORY") != "unlimited" {
		limitedMemV, err := GetJSONNumber(os.Getenv("KATAGO_LIMITED_MEMORY"))
		if err != nil {
			log.Printf("ERROR: failed to parse KATAGO_LIMITED_MEMORY: %v", err)
		} else {
			limitedMaxMem = &limitedMemV
		}
	}
	if os.Getenv("KATAGO_LIMITED_CPU") != "" && os.Getenv("KATAGO_LIMITED_CPU") != "unlimited" {
		items := strings.Split(os.Getenv("KATAGO_LIMITED_CPU"), ":")
		if len(items) != 2 {
			log.Printf("ERROR: failed to parse KATAGO_LIMITED_CPU: %v", os.Getenv("KATAGO_LIMITED_CPU"))
		} else {
			limitedMaxCpuV, err := GetJSONNumber(items[0])
			if err != nil {
				log.Printf("ERROR: failed to parse KATAGO_LIMITED_CPU: %v", err)
			} else {
				limitedMaxCpu = &limitedMaxCpuV
			}
			limitedMaxCpuTimeV, err := GetJSONNumber(items[1])
			if err != nil {
				log.Printf("ERROR: failed to parse KATAGO_LIMITED_CPU: %v", err)
			} else {
				limitedMaxCpuTime = &limitedMaxCpuTimeV
			}
		}
	}
	for i := range cmdManager.cmds {
		currentCmd := cmdManager.cmds[i]
		if currentCmd.AttachedCmdID != nil {
			// checked the attached cmd instead
			// check if the attached cmd id exists
			foundAttached := false
			for j := range cmdManager.cmds {
				if cmdManager.cmds[j].ID == *currentCmd.AttachedCmdID {
					if cmdManager.cmds[j].AttachedCmdID != nil {
						log.Printf("WARNING: found attached command[%s] is also attached to another command[%s] !!!", *currentCmd.AttachedCmdID, *cmdManager.cmds[j].AttachedCmdID)
					}
					foundAttached = true
					break
				}
			}
			if !foundAttached {
				log.Printf("WARNING: found attached command[%s] does not exist !!!", *currentCmd.AttachedCmdID)
			}
			continue
		}
		var pid *int = nil
		if currentCmd.ParentCmd != nil && currentCmd.ParentCmd.Cmd.Process != nil {
			// for the attached cmd, use the paraent cmd
			pid = &(currentCmd.ParentCmd.Cmd.Process.Pid)
		} else if currentCmd.Cmd.Process != nil {
			pid = &currentCmd.Cmd.Process.Pid
		}
		if pid == nil {
			continue
		}
		// check the memory
		mem, maxMemPid, err := SubProcessMaxMemory(*pid)
		if err != nil {
			log.Printf("ERROR: failed to get memory usage: %v", err)
		} else {
			parentCmdID := "N/A"
			if currentCmd.ParentCmdID != nil {
				parentCmdID = *currentCmd.ParentCmdID
			}
			log.Printf("INFO: memory usage: %v MB for pid: %v for command id: [%s] parement command id: [%s]", mem, maxMemPid, currentCmd.ID, parentCmdID)
			if limitedMaxMem != nil && mem > *limitedMaxMem {
				// kill the command
				log.Printf("INFO: kill the command: %s because of memory limit", currentCmd.ID)
				go cmdManager.KillCommand(currentCmd.ID)
			}
		}

		cpu, maxCpuPid, err := SubProcessMaxCPU(*pid)
		if err != nil {
			log.Printf("ERROR: failed to get cpu usage: %v", err)
		} else {
			log.Printf("INFO: cpu usage: %v for pid: %v for command id: %s", cpu, maxCpuPid, currentCmd.ID)
			if limitedMaxCpu != nil && cpu > *limitedMaxCpu {
				cpuExceededAt, ok := cmdManager.cpuExceededAt[currentCmd.ID]
				if !ok {
					cpuExceededAt = time.Now()
					cmdManager.cpuExceededAt[currentCmd.ID] = cpuExceededAt
				}
				log.Printf("INFO: the command: %s has been limited by cpu: %v for %v seconds", currentCmd.ID, *limitedMaxCpu, time.Since(cpuExceededAt).Seconds())
				if limitedMaxCpuTime != nil && time.Since(cpuExceededAt).Seconds() > *limitedMaxCpuTime {
					// kill the command
					log.Printf("INFO: kill the command: %s because of cpu limit", currentCmd.ID)
					go cmdManager.KillCommand(currentCmd.ID)
				}
			} else {
				delete(cmdManager.cpuExceededAt, currentCmd.ID)
			}
		}
	}
}

func (cmdManager *CmdManager) CommandReadyHandler(cmd *exec.Cmd) {
	cmdManagerMu.Lock()
	defer cmdManagerMu.Unlock()
	now := time.Now()
	for i := range cmdManager.cmds {
		if cmdManager.cmds[i].Cmd == cmd {
			cmdManager.cmds[i].Ready = true
			cmdManager.cmds[i].ReadyAt = &now
			go event.GetService().Publish(event.EventRunningCommandStatusChanged, cmdManager.getAllCmdInfoWithoutLock(true))
		}
	}
}

func (cmdManager *CmdManager) CommandStderrOutputHandler(cmd *exec.Cmd, buf string) {
	cmdManagerMu.Lock()
	defer cmdManagerMu.Unlock()
	for i := range cmdManager.cmds {
		if cmdManager.cmds[i].Cmd == cmd {
			str := string(buf)
			if cmdManager.cmds[i].LastStderr != nil {
				str = *cmdManager.cmds[i].LastStderr + str
			}
			// only keep the last 3 lines
			lines := strings.Split(str, "\n")
			if len(lines) > 3 {
				str = strings.Join(lines[len(lines)-3:], "\n")
			}
			if len(str) > 512 {
				str = str[len(str)-512:]
			}
			cmdManager.cmds[i].LastStderr = &str
			break
		}
	}
}

// RunCommand runs the command sync (will block until the cmd run done)
func (cmdManager *CmdManager) RunCommand(cmd *ExtendedCmd) error {
	if cmd == nil {
		return errors.New("cmd cannot be nil")
	}

	now := time.Now()
	cmd.StartedAt = &now
	cmdManager.addCmd(cmd)
	err := cmd.Cmd.Run()
	if err != nil && (err.Error() == "io: read/write on closed pipe" || err.Error() == "signal: killed") {
		// io closed consider no error
		err = nil
	}
	if err != nil {
		cmdManager.addFailedCommand(cmd, err)
	}
	// remove it after the command done
	cmdManager.removeCmdByID(cmd.ID)
	return err
}

func (cmdManager *CmdManager) addFailedCommand(cmd *ExtendedCmd, err error) {
	cmdManagerMu.Lock()
	defer cmdManagerMu.Unlock()
	cmd.CmdError = err
	cmdManager.FailedCmds = append(cmdManager.FailedCmds, cmd)
}

func (cmdManager *CmdManager) FetchFailedCommands() []CommandInfo {
	cmdManagerMu.Lock()
	defer cmdManagerMu.Unlock()
	infos := make([]CommandInfo, 0)
	for _, cmd := range cmdManager.FailedCmds {
		var pid *int = nil
		if cmd.Cmd.Process != nil {
			pid = &cmd.Cmd.Process.Pid
		}
		var errMessage *string = nil
		if cmd.CmdError != nil {
			msg := cmd.CmdError.Error()
			if cmd.LastStderr != nil {
				msg = msg + ":" + *cmd.LastStderr
			}
			errMessage = &msg
		}
		cmdInfo := &CommandInfo{
			ID:            cmd.ID,
			CommandType:   cmd.CommandType,
			Ready:         cmd.Ready,
			ParentCmdID:   cmd.ParentCmdID,
			AttachedCmdID: cmd.AttachedCmdID,
			Username:      cmd.Username,
			StartedAt:     cmd.StartedAt,
			ReadyAt:       cmd.ReadyAt,
			Path:          cmd.Cmd.Path,
			Args:          cmd.Cmd.Args,
			Env:           cmd.Cmd.Env,
			Dir:           cmd.Cmd.Dir,
			Pid:           pid,
			ExtraInfo:     cmd.ExtraInfo,
			CmdError:      errMessage,
			ClientID:      cmd.ClientID,
		}
		cmdInfo = simplifyCommandInfo(cmdInfo)
		if cmdInfo != nil {
			infos = append(infos, *cmdInfo)
		}

	}
	// clean up after fetched
	cmdManager.FailedCmds = make([]*ExtendedCmd, 0)
	return infos
}

// AttachCommand attached the command to parent
func (cmdManager *CmdManager) AttachCommand(cmd *ExtendedCmd, parentCmd *ExtendedCmd) error {
	if cmd == nil || parentCmd == nil {
		return errors.New("cmd cannot be nil")
	}
	cmd.ParentCmd = parentCmd
	cmd.ParentCmdID = &parentCmd.ID
	parentCmd.AttachedCmdID = &cmd.ID
	now := time.Now()
	cmd.StartedAt = &now
	cmdManager.addCmd(cmd)
	parentCmdID := parentCmd.ID

	log.Printf("INFO CMD: attached cmd: %s to %s", cmd.ID, parentCmd.ID)
	// wait until the parent command quit
	for {
		pcmd := cmdManager.GetCmdByID(parentCmdID)
		if pcmd == nil {
			log.Printf("FOUND parent command quit: for parent cmd: %s", parentCmdID)
			break
		}
		time.Sleep(time.Second)
	}
	// done, clean up the command
	cmd.CleanUp()
	cmdManager.removeCmdByID(cmd.ID)
	return nil
}

// PrepareCommand runs the command sync (will block until the cmd run done)
func (cmdManager *CmdManager) PrepareCommand(args PrepareCommandArgs) (*ExtendedCmd, error) {
	if args.Cmd == nil {
		return nil, errors.New("cmd cannot be nil")
	}

	now := time.Now()
	// add to the current commands
	cmdID := uuid.NewV4().String()
	result := &ExtendedCmd{
		ID:          cmdID,
		CommandType: args.CommandType,
		Username:    args.Username,
		Cmd:         args.Cmd,
		ClientID:    args.ClientID,
		StartedAt:   &now,
	}
	if args.ExtraInfo != nil {
		// decode in base64
		decoded, err := base64.StdEncoding.DecodeString(*args.ExtraInfo)
		if err != nil {
			log.Printf("ERROR: failed to decode base64: %v", err)
		} else {
			jsonV := make(map[string]interface{})
			err := json.Unmarshal(decoded, &jsonV)
			if err != nil {
				log.Printf("Error decoding json: %v", err)
			} else {
				// successfully parsed extraInfo
				result.ExtraInfo = jsonV
			}
		}

	}
	// change the cmd stdin
	rawReader := args.Cmd.Stdin
	reader := NewIOReaderWrapper(rawReader)
	reader.onClientClosed = func(err error) {
		result.ClientClosed = true
	}
	if reader.clientClosed {
		result.ClientClosed = true
	}

	args.Cmd.Stdin = reader
	return result, nil
}

func (cmdManager *CmdManager) KillCommand(cmdID string) error {
	cmdManagerMu.Lock()
	defer cmdManagerMu.Unlock()
	for _, cmd := range cmdManager.cmds {
		if cmd.ID == cmdID && cmd.ParentCmd == nil && cmd.Cmd.Process != nil {
			if cmd.AttachedCmdID == nil {
				err := KillProcessAndChildren(cmd.Cmd.Process.Pid)
				if err != nil {
					log.Printf("ERROR: failed to kill attached command: %v, cmdID: %v", err, cmdID)
					return err
				}
				break
			} else {
				log.Printf("WARN you cannot kill a command[%s] that is attached, kill its child/attached command[%s] instead.", cmdID, *cmd.AttachedCmdID)
				// check if the attached cmd exists
				foundAttached := false
				for j := range cmdManager.cmds {
					if cmdManager.cmds[j].ID == *cmd.AttachedCmdID {
						foundAttached = true
						break
					}
				}
				if !foundAttached {
					log.Printf("WARN attached command[%s] does not exist !!!", *cmd.AttachedCmdID)
					break
				}
			}

		} else if cmd.ID == cmdID && cmd.ParentCmd != nil {
			// Kill the attached real command
			log.Printf("INFO CMD kill attached command: %s", cmd.ParentCmd.ID)
			err := KillProcessAndChildren(cmd.ParentCmd.Cmd.Process.Pid)
			if err != nil {
				log.Printf("ERROR: failed to kill attached command: %v, cmdID: %v with parent cmd: %v", err, cmdID, cmd.ParentCmd.ID)
				return err
			}
			break
		}
	}
	// not found
	return nil
}

func (cmdManager *CmdManager) getAllCmdInfoWithoutLock(simplify bool) []CommandInfo {

	infos := make([]CommandInfo, 0)
	for _, cmd := range cmdManager.cmds {
		var pid *int = nil
		if cmd.Cmd.Process != nil {
			pid = &cmd.Cmd.Process.Pid
		}
		cmdInfo := &CommandInfo{
			ID:            cmd.ID,
			CommandType:   cmd.CommandType,
			Ready:         cmd.Ready,
			ParentCmdID:   cmd.ParentCmdID,
			AttachedCmdID: cmd.AttachedCmdID,
			Username:      cmd.Username,
			StartedAt:     cmd.StartedAt,
			ReadyAt:       cmd.ReadyAt,
			Path:          cmd.Cmd.Path,
			Args:          cmd.Cmd.Args,
			Env:           cmd.Cmd.Env,
			Dir:           cmd.Cmd.Dir,
			Pid:           pid,
			ClientID:      cmd.ClientID,
			ExtraInfo:     cmd.ExtraInfo,
		}
		if simplify {
			cmdInfo = simplifyCommandInfo(cmdInfo)
		}
		if cmdInfo != nil {
			infos = append(infos, *cmdInfo)
		}

	}
	return infos
}

func (cmdManager *CmdManager) GetAllCmdInfo(simplify bool) []CommandInfo {
	cmdManagerMu.Lock()
	defer cmdManagerMu.Unlock()
	return cmdManager.getAllCmdInfoWithoutLock(simplify)
}
func simplifyCommandInfo(cmdInfo *CommandInfo) *CommandInfo {
	if cmdInfo == nil {
		return nil
	}
	// don't send env
	cmdInfo.Env = make([]string, 0)
	newArgs := make([]string, 0)
	for _, arg := range cmdInfo.Args {
		if len(arg) >= 64 {
			newArg := "..." + arg[len(arg)-64+3:]
			newArgs = append(newArgs, newArg)
		} else {
			newArgs = append(newArgs, arg)
		}
	}
	cmdInfo.Dir = ""
	cmdInfo.Args = newArgs
	return cmdInfo
}

func (cmdManager *CmdManager) addCmd(cmd *ExtendedCmd) {
	cmdManagerMu.Lock()
	defer cmdManagerMu.Unlock()
	log.Printf("INFO CMD adding: %s", cmd.ID)
	cmdManager.cmds = append(cmdManager.cmds, cmd)
	go event.GetService().Publish(event.EventRunningCommandStatusChanged, cmdManager.getAllCmdInfoWithoutLock(true))
}

func (cmdManager *CmdManager) removeCmdByID(ID string) {
	cmdManagerMu.Lock()
	defer cmdManagerMu.Unlock()
	log.Printf("INFO CMD removing: %s", ID)
	foundIndex := -1
	for i := range cmdManager.cmds {
		if cmdManager.cmds[i].ID == ID {
			foundIndex = i
			break
		}
	}
	if foundIndex < 0 {
		log.Printf("INFO CMD not found: %s", ID)
		// not found
		return
	}
	// remove that from index
	cmdManager.cmds = append(cmdManager.cmds[:foundIndex], cmdManager.cmds[foundIndex+1:]...)
	go event.GetService().Publish(event.EventRunningCommandStatusChanged, cmdManager.getAllCmdInfoWithoutLock(true))
	delete(cmdManager.cpuExceededAt, ID)
	log.Printf("INFO CMD removed: %s", ID)
}
func (cmdManager *CmdManager) GetCmdByID(ID string) *ExtendedCmd {
	cmdManagerMu.Lock()
	defer cmdManagerMu.Unlock()
	for i := range cmdManager.cmds {
		if cmdManager.cmds[i].ID == ID {
			return cmdManager.cmds[i]
		}
	}
	return nil
}
