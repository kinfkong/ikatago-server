package precache

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"log"

	"github.com/gofrs/flock"
	"github.com/kinfkong/ikatago-server/config"
	"github.com/kinfkong/ikatago-server/sshd"
	"github.com/kinfkong/ikatago-server/utils"
)

type Service struct {
	flock *flock.Flock
}

var serviceInstance *Service
var serviceMu sync.Mutex

func GetService() *Service {
	serviceMu.Lock()
	defer serviceMu.Unlock()
	if serviceInstance == nil {
		lockfile := filepath.Join(os.TempDir(), "ikatago-precache.lock")
		flock := flock.New(lockfile)
		serviceInstance = &Service{
			flock: flock,
		}
	}
	return serviceInstance
}

func md5sumOfFile(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}

	defer file.Close()

	hash := md5.New()
	_, err = io.Copy(hash, file)

	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (service *Service) getCmdKey(cmd PrecacheCommand, runnableCmd *exec.Cmd) string {
	key := cmd.Cmd + ":" + strings.Join(cmd.GtpCmds, ",")
	key += ":" + strings.Join(runnableCmd.Args, ",")
	for _, arg := range runnableCmd.Args {
		// check if the arg is and existing file
		if _, err := os.Stat(arg); err == nil {
			// it is a file, calculate the md5 of the file content
			md5, err := md5sumOfFile(arg)
			if err == nil {
				key += ":" + md5
			}
		}
	}
	// hash the key string into 16 chars
	hash := md5.Sum([]byte(key))
	key = hex.EncodeToString(hash[:])
	return key
}

func (service *Service) runPrecacheCommand(cmd PrecacheCommand) error {
	log.Printf("waiting lock for precache command: %+v", cmd.Cmd)
	service.flock.Lock()
	defer service.flock.Unlock()
	_, runnableCmd, err := sshd.CreateRunKatagoCmd("precache", nil, []string{}, strings.Split(cmd.Cmd, " ")...)
	if err != nil {
		log.Printf("failed to create precache command: %+v", err)
		return err
	}
	log.Printf("Actual command: %+v", strings.Join(runnableCmd.Args, " "))
	key := service.getCmdKey(cmd, runnableCmd)
	log.Printf("precache command key: %+v", key)
	// check if the precache is already done
	successFile := key + ".done"
	if fileInfo, err := os.Stat(successFile); err == nil {
		// check if the success file is created within 24 hours
		if time.Since(fileInfo.ModTime()) < time.Hour*24 {
			log.Printf("precache command is already done within 24 hours, skip it")
			return nil
		}
		// remove the success file
		_ = os.Remove(successFile)
	}
	outputReader, err := runnableCmd.StdoutPipe()
	if err != nil {
		log.Printf("failed to get stdout pipe: %+v", err)
		return err
	}
	stderrReader, err := runnableCmd.StderrPipe()
	if err != nil {
		log.Printf("failed to get stderr pipe: %+v", err)
		return err
	}
	inputWriter, err := runnableCmd.StdinPipe()
	if err != nil {
		log.Printf("failed to get stdin pipe: %+v", err)
		return err
	}
	go func() {
		// read the outputs
		buf := make([]byte, 1024)
		for {
			n, err := stderrReader.Read(buf)
			if err != nil {
				if err != io.EOF {
					log.Printf("failed to read output: %+v", err)
				}
				return
			}
			if n > 0 {
				log.Printf("precache stder: %s", string(buf[:n]))
			}
		}
	}()
	go func() {
		// read the outputs
		buf := make([]byte, 1024)
		for {
			n, err := outputReader.Read(buf)
			if err != nil {
				if err != io.EOF {
					log.Printf("failed to read output: %+v", err)
				}
				return
			}
			if n > 0 {
				log.Printf("precache output: %s", string(buf[:n]))
			}
		}
	}()
	go func() {
		// send the input requests
		for _, gtpcmd := range cmd.GtpCmds {
			inputWriter.Write([]byte(gtpcmd + "\n"))
		}
		// time.Sleep(10 * time.Minute)
		// writ the quit command
		inputWriter.Write([]byte("quit\n"))
	}()
	running := true
	go func() {
		startedAt := time.Now()
		for running {
			if time.Since(startedAt) > time.Minute*60 {
				log.Printf("precache command is running for more than 60 minutes, kill it")
				utils.KillProcessAndChildren(runnableCmd.Process.Pid)
				return
			}
			time.Sleep(time.Second * 10)
			log.Printf("precache command is still running: cmd=%+v", cmd.Cmd)
		}
	}()
	startedAt := time.Now()
	err = runnableCmd.Run()
	endedAt := time.Now()
	running = false
	if err != nil {
		log.Printf("failed to run precache command: %+v", err)
		return err
	}
	// write a success file to indicate that the precache is done, the file name is "key".done
	type FileContentObject struct {
		ServerConfig string        `json:"server_config"`
		Cmd          string        `json:"cmd"`
		GtpCmds      []string      `json:"gtp_cmds"`
		StartedAt    time.Time     `json:"started_at"`
		EndedAt      time.Time     `json:"ended_at"`
		Duration     time.Duration `json:"duration"`
	}
	fileContent := FileContentObject{
		ServerConfig: config.GetConfig().ConfigFileUsed(),
		Cmd:          cmd.Cmd,
		GtpCmds:      cmd.GtpCmds,
		StartedAt:    startedAt,
		EndedAt:      endedAt,
		Duration:     time.Duration(endedAt.Sub(startedAt).Milliseconds()),
	}
	content, _ := json.MarshalIndent(fileContent, "", "  ")
	contentString := string(content) + "\n"
	err = os.WriteFile(successFile, []byte(contentString), 0644)
	if err != nil {
		log.Printf("failed to write success file: %+v", err)
	}
	log.Printf("successfully run precache command: %+v", cmd.Cmd)
	return nil
}

func (service *Service) RunPrecaches() {
	// read the configs
	enabled := config.GetConfig().GetBool("precache.enable")
	if !enabled {
		log.Printf("precache is not enabled")
		// no precache to run
		return
	}
	precacheConfigValue := config.GetConfig().Sub("precache")
	if precacheConfigValue == nil {
		// no precacheConfig to run
		log.Printf("no precache commands")
		return
	}
	type PrecacheConfig struct {
		Cmds []PrecacheCommand `yaml:"cmds"`
	}
	precacheConfig := PrecacheConfig{}
	err := precacheConfigValue.Unmarshal(&precacheConfig)
	if err != nil {
		log.Fatalf("failed to parse precache commands: %v", err)
		return
	}
	for {
		// run the commands specifically
		for _, cmd := range precacheConfig.Cmds {

			err = service.runPrecacheCommand(cmd)
			if err != nil {
				log.Printf("failed to run precache command[%s]: with error: %+v", cmd.Cmd, err)
			}
		}
		// sleep for a while for the next round
		time.Sleep(time.Minute * 15)
	}

}
