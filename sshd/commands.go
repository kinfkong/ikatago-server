package sshd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/ioutil"
	"log"
	"os"
	"os/exec"
	"strings"

	"github.com/gliderlabs/ssh"
	"github.com/jessevdk/go-flags"
	"github.com/kinfkong/ikatago-server/config"
	"github.com/kinfkong/ikatago-server/event"
	"github.com/kinfkong/ikatago-server/katago"
	"github.com/kinfkong/ikatago-server/model"
	"github.com/kinfkong/ikatago-server/preload"
	"github.com/kinfkong/ikatago-server/utils"
)

func init() {
	RegisterCommandHandler("run-katago", runKatago)
	RegisterCommandHandler("preload-katago", preloadKatagoWithSession)
	RegisterCommandHandler("query-server", queryServer)
	RegisterCommandHandler("scp-config", copyConfig)
	RegisterCommandHandler("view-config", viewConfig)
}

func preloadKatagoWithSession(session ssh.Session, args ...string) (*SSHCommandHandlerResult, error) {
	return PreloadKatago(session.Environ(), args...)
}

type queryServerOptsType struct {
	EngineType *string `long:"engine-type" description:"the enginetype, go or gomoku" default:"go"`
}

type scpOptsType struct {
	EngineType *string `long:"engine-type" description:"the enginetype, go or gomoku" default:"go"`
}

func PreloadKatago(envs []string, args ...string) (*SSHCommandHandlerResult, error) {
	parsedOpts, cmd, err := CreateRunKatagoCmd("preload", nil, envs, args...)
	if err != nil {
		log.Printf("ERROR failed to create run katago cmd: %v", err)
		return nil, err
	}
	extraInfo := parsedOpts.RunkatagoOpts.ExtraInfo
	clientID := parsedOpts.RunkatagoOpts.ClientID
	katagoManager := katago.GetManager(parsedOpts.RunkatagoOpts.EngineType)
	if katagoManager == nil {
		return nil, errors.New("invalid_engine_type")
	}
	readyChecker := katagoManager.CreateKatagoReadyCheker(parsedOpts.SubCommandType)

	err = preload.GetService().PreloadCmd(extraInfo, readyChecker, cmd)
	if err != nil {
		log.Printf("ERROR failed to preload run katago cmd: %v", err)
		return nil, err
	}
	return &SSHCommandHandlerResult{
		ExtraInfo: extraInfo,
		Cmd:       cmd,
		ClientID:  clientID,
	}, nil
}

func runKatago(session ssh.Session, args ...string) (*SSHCommandHandlerResult, error) {

	username := session.User()
	parsedOpts, cmd, err := CreateRunKatagoCmd("customer", &username, session.Environ(), args...)
	if err != nil {
		return nil, err
	}
	extraInfo := parsedOpts.RunkatagoOpts.ExtraInfo
	clientID := parsedOpts.RunkatagoOpts.ClientID
	//log.Printf("GOt client ID: %s", clientID)
	katagoManager := katago.GetManager(parsedOpts.RunkatagoOpts.EngineType)
	if katagoManager == nil {
		return nil, errors.New("invalid_engine_type")
	}
	readyChecker := katagoManager.CreateKatagoReadyCheker(parsedOpts.SubCommandType)
	if readyChecker != nil {
		readyChecker.OnReady = func() {
			log.Printf("INFO katago is ready: Detected by checker\n")
			go event.GetService().Publish(event.EventCommandReady, cmd)
		}
	}
	cmd.Stdin = session
	stderrReader, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	sessionStderr := session.Stderr()
	reader, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	gtpWriter := katago.NewGTPWriter(session)
	gtpWriter.MinRefreshCentSecond = parsedOpts.RunkatagoOpts.RefreshInterval
	gtpWriter.Compression = parsedOpts.RunkatagoOpts.Compress
	gtpWriter.NumOfTransmitMoves = parsedOpts.RunkatagoOpts.TransmitMoveNum
	go func() {
		defer reader.Close()
		buffer := make([]byte, 1024*10)
		for {
			n, err := reader.Read(buffer)
			if err != nil {
				if err == io.EOF {
					// done
					// log.Printf("DEBUG end reading4")
					break
				} else {
					log.Printf("ERROR failed read buffer4: %+v\n", err)
					break
				}
			}
			if n > 0 {
				if readyChecker != nil {
					readyChecker.AppendContent("stdout", string(buffer[:n]))
				}
			}
			// write to the session
			gtpWriter.Write(buffer[:n])
		}
		// fmt.Printf("======== Ended for reader\n")
		session.Exit(0)
	}()
	go func() {
		defer stderrReader.Close()
		buffer := make([]byte, 1024*10)
		for {
			n, err := stderrReader.Read(buffer)
			if err != nil {
				if err == io.EOF {
					// done
					// log.Printf("DEBUG end reading4")
					break
				} else {
					log.Printf("ERROR failed read buffer4: %+v\n", err)
					break
				}
			}
			if n > 0 {
				if readyChecker != nil {
					readyChecker.AppendContent("stderr", string(buffer[:n]))
				}
			}
			event.GetService().Publish(event.EventCommandStderrOutput, cmd, string(buffer[:n]))
			// write to the session
			sessionStderr.Write(buffer[:n])
		}
		// fmt.Printf("========= Ended for stderrReader\n")
	}()
	return &SSHCommandHandlerResult{
		ExtraInfo: extraInfo,
		Cmd:       cmd,
		ClientID:  clientID,
	}, nil
}

func queryServer(session ssh.Session, args ...string) (*SSHCommandHandlerResult, error) {
	queryServerOpts := queryServerOptsType{}
	_, err := flags.ParseArgs(&queryServerOpts, args)
	if err != nil {
		log.Printf("ERROR: %v", err)
		return nil, err
	}
	katagoManager := katago.GetManager(queryServerOpts.EngineType)
	if katagoManager == nil {
		return nil, errors.New("invalid_engine_type")
	}
	kataNames := make([]model.ServerInfoItem, 0)
	kataConfigs := make([]model.ServerInfoItem, 0)
	kataWeights := make([]model.ServerInfoItem, 0)
	for _, bin := range katagoManager.Bins {
		if !katagoManager.IsAvailableResource(bin) {
			continue
		}
		if bin.Display != nil && !*bin.Display {
			continue
		}
		kataNames = append(kataNames, model.ServerInfoItem{
			Name:        bin.Name,
			Description: bin.Description,
		})
	}
	for _, weight := range katagoManager.Weights {
		if !katagoManager.IsAvailableResource(weight) {
			continue
		}
		if weight.Display != nil && !*weight.Display {
			continue
		}
		kataWeights = append(kataWeights, model.ServerInfoItem{
			Name:        weight.Name,
			Description: weight.Description,
		})
	}
	for _, configItem := range katagoManager.Configs {
		if !katagoManager.IsAvailableResource(configItem) {
			continue
		}
		if configItem.Display != nil && !*configItem.Display {
			continue
		}
		kataConfigs = append(kataConfigs, model.ServerInfoItem{
			Name:        configItem.Name,
			Description: configItem.Description,
		})
	}
	useGPUs := config.GetConfig().GetString("useGPUs")
	isCPU := config.GetConfig().GetBool("isCPU")
	serverInfo := model.ServerInfo{
		ServerVersion:      utils.ServerVersion,
		SupportKataNames:   kataNames,
		SupportKataConfigs: kataConfigs,
		SupportKataWeights: kataWeights,
		DefaultKataWeight:  katagoManager.DefaultWeightName,
		DefaultKataConfig:  katagoManager.DefaultConfigName,
		DefaultKataName:    katagoManager.DefaultBinName,
		GPUs:               utils.GetGPUInfoFilterByUseGPUs(isCPU, &useGPUs),
	}
	b, err := json.Marshal(serverInfo)
	if err != nil {
		log.Printf("ERROR failed to json the server info: %v\n", err)
		return nil, err
	}
	io.WriteString(session, string(b))
	return nil, nil
}

func viewConfig(session ssh.Session, args ...string) (*SSHCommandHandlerResult, error) {
	username := session.User()
	parsedOpts, err := katago.ParseRunKatagoCmd(&username, args...)
	if err != nil {
		log.Printf("ERROR failed to parse katago command: %+v\n", err)
		return nil, err
	}
	if parsedOpts.ConfigFile == nil {
		log.Printf("ERROR failed to get config file")
	}
	b, err := ioutil.ReadFile(*parsedOpts.ConfigFile)
	if err != nil {
		return nil, err
	}
	io.WriteString(session, string(b))
	return nil, nil
}

func copyConfig(session ssh.Session, args ...string) (*SSHCommandHandlerResult, error) {
	if len(args) == 0 {
		return nil, errors.New("no_target_file_name")
	}
	scpOpts := scpOptsType{}
	_, err := flags.ParseArgs(&scpOpts, args)
	if err != nil {
		log.Printf("ERROR failed to parse kagato args: %+v\n", args)
		return nil, errors.New("invalid_command_args")
	}

	katagoManager := katago.GetManager(scpOpts.EngineType)
	if katagoManager == nil {
		return nil, errors.New("invalid_engine_type")
	}
	outputDir := fmt.Sprintf("%s/%s", katagoManager.CustomConfigDir, session.User())
	if _, err := os.Stat(outputDir); os.IsNotExist(err) {
		os.MkdirAll(outputDir, 0755)
	}
	outputFile := fmt.Sprintf("%s/%s", outputDir, args[0])

	buf := new(strings.Builder)
	_, err = io.Copy(buf, session)
	if err != nil {
		log.Printf("ERROR failed to read session: %+v\n", err)
		return nil, err
	}
	err = ioutil.WriteFile(outputFile, []byte(buf.String()), 0644)
	if err != nil {
		log.Printf("ERROR failed to write file: %+v\n", err)
		return nil, err
	}
	return nil, nil
}

func CreateRunKatagoCmd(usage string, username *string, envs []string, args ...string) (*katago.ParsedRunKatagoCmd, *exec.Cmd, error) {
	log.Printf("katago cmd args: %+v", args)
	parsedOpts, err := katago.ParseRunKatagoCmd(username, args...)
	if err != nil {
		log.Printf("ERROR failed to parse katago command: %+v\n", err)
		return nil, nil, err
	}
	katagoManager := katago.GetManager(parsedOpts.RunkatagoOpts.EngineType)
	if katagoManager == nil {
		return parsedOpts, nil, errors.New("invalid_engine_type")
	}
	cmd, err := katagoManager.Run(parsedOpts.Bin, parsedOpts.Subcommands)

	if err != nil {
		return parsedOpts, nil, err
	}

	log.Printf("INFO running command for [%s]: %s", usage, cmd.Args)
	allEnvs := make([]string, 0)
	allEnvs = append(allEnvs, cmd.Env...)
	allEnvs = append(allEnvs, envs...)
	allEnvs = append(allEnvs, katagoManager.RunEnvs...)
	cmd.Env = allEnvs
	return parsedOpts, cmd, nil
}
