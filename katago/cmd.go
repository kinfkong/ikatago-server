package katago

import (
	"errors"
	"fmt"
	"log"

	"github.com/jessevdk/go-flags"
)

type RunkatagoOptsType struct {
	EngineType *string `long:"engine-type" description:"the enginetype, go or gomoku" default:"go"`
	// useless, just make args parsable
	GpuType         *string `long:"gpu-type" description:"sets the gpu type"`
	Name            *string `long:"name" description:"the katago bin name"`
	Weight          *string `long:"weight" description:"the katago weight name"`
	Config          *string `long:"config" description:"the katago config name"`
	CustomConfig    *string `long:"custom-config" description:"the katago custom config file name"`
	ExtraInfo       *string `long:"extra-info" description:"optional extra info, encoded in json with base64"`
	ClientID        *string `long:"client-id" description:"the client id"`
	Compress        bool    `long:"compress" description:"compress the data during transmission"`
	RefreshInterval int     `long:"refresh-interval" description:"sets the refresh interval in cent seconds" default:"30"`
	TransmitMoveNum int     `long:"transmit-move-num" description:"limits number of moves when transmission during analyze" default:"20"`
}

type ParsedRunKatagoCmd struct {
	RunkatagoOpts  RunkatagoOptsType
	Bin            string
	Subcommands    []string
	SubCommandType string
	ConfigFile     *string
}

func isValidArg(cmd string, arg string) bool {
	knownCmds := map[string][]string{
		"gtp":        {"-model", "-config"},
		"benchmark":  {"-model", "-config"},
		"genconfig":  {"-model"},
		"analysis":   {"-model", "-config"},
		"tuner":      {"-model", "-config"},
		"contribute": {"-config"},
		"selfplay":   {"-config"},
	}
	args, ok := knownCmds[cmd]
	if !ok {
		return false
	}
	for _, v := range args {
		if v == arg {
			return true
		}
	}
	return false
}

func ParseRunKatagoCmd(username *string, args ...string) (*ParsedRunKatagoCmd, error) {
	runKatagoOpts := RunkatagoOptsType{}
	subcommands, err := flags.ParseArgs(&runKatagoOpts, args)
	if err != nil {
		log.Printf("ERROR failed to parse kagato args: %+v, err: %+v\n", args, err)
		return nil, errors.New("invalid_command_args")
	}

	katagoManager := GetManager(runKatagoOpts.EngineType)
	if katagoManager == nil {
		return nil, errors.New("invalid_engine_type")
	}

	if len(subcommands) == 0 {
		// gtp by default
		subcommands = append(subcommands, "gtp")
	}

	subCommandType := subcommands[0]

	found := false
	for _, subcommand := range subcommands {
		if subcommand == "-model" {
			found = true
			break
		}
	}
	if !found {
		if isValidArg(subcommands[0], "-model") {
			subcommands = append(subcommands, "-model", "KATA_WEIGHT_PLACEHOLDER")
		}
	}
	found = false
	for _, subcommand := range subcommands {
		if subcommand == "-config" {
			found = true
			break
		}
	}
	if !found {
		if isValidArg(subcommands[0], "-config") {
			subcommands = append(subcommands, "-config", "KATA_CONFIG_PLACEHOLDER")
		}
	}

	subcommands, configFile, err := replaceKataConfigPlaceHolder(username, &runKatagoOpts, subcommands)
	if err != nil {
		return nil, err
	}
	subcommands, err = replaceKataWeightPlaceHolder(username, &runKatagoOpts, subcommands)
	if err != nil {
		return nil, err
	}
	binName := katagoManager.DefaultBinName
	if runKatagoOpts.Name != nil {
		binName = *runKatagoOpts.Name
	}
	return &ParsedRunKatagoCmd{
		RunkatagoOpts:  runKatagoOpts,
		Bin:            binName,
		Subcommands:    subcommands,
		ConfigFile:     configFile,
		SubCommandType: subCommandType,
	}, nil
}

func replaceKataConfigPlaceHolder(username *string, runKatagoOpts *RunkatagoOptsType, subcommands []string) ([]string, *string, error) {
	m := GetManager(runKatagoOpts.EngineType)
	if m == nil {
		return nil, nil, errors.New("invalid_engine_type")
	}
	var configFile *string = nil
	if runKatagoOpts.CustomConfig != nil {
		uname := "IKATAGO-SYSTEM"
		if username != nil {
			uname = *username
		}
		theFile := fmt.Sprintf("%s/%s/%s", m.CustomConfigDir, uname, *runKatagoOpts.CustomConfig)
		configFile = &theFile
		newConfigFile := m.GeneralRealConfigForCustomConfigFile(runKatagoOpts.Name, runKatagoOpts.Weight, theFile)
		configFile = &newConfigFile
	}
	if configFile == nil {
		// no custom config file, use the built-in configs
		configName := runKatagoOpts.Config
		if configName == nil {
			configName = &m.DefaultConfigName
		}
		for _, item := range m.Configs {
			if item.Name == *configName && m.IsAvailableResource(item) {
				newConfigFile := m.GeneralRealConfig(runKatagoOpts.Name, runKatagoOpts.Weight, item)
				configFile = &newConfigFile
				break
			}
		}
	}
	result := make([]string, len(subcommands))
	for i, command := range subcommands {
		if command == "KATA_CONFIG_PLACEHOLDER" {
			if configFile == nil {
				return nil, nil, errors.New("no_config_file")
			}
			log.Printf("INFO using config file: %s", *configFile)
			result[i] = *configFile
		} else {
			result[i] = command
		}
	}
	return result, configFile, nil
}

func replaceKataWeightPlaceHolder(username *string, runKatagoOpts *RunkatagoOptsType, subcommands []string) ([]string, error) {
	m := GetManager(runKatagoOpts.EngineType)
	if m == nil {
		return nil, errors.New("invalid_engine_type")
	}
	// no custom weight file, use the built-in weight
	weightName := runKatagoOpts.Weight
	if weightName == nil {
		weightName = &m.DefaultWeightName
	}
	var weightFile *string = nil
	for _, item := range m.Weights {
		if item.Name == *weightName && m.IsAvailableResource(item) {
			weightFile = &item.Path
			break
		}
	}
	result := make([]string, len(subcommands))
	for i, command := range subcommands {
		if command == "KATA_WEIGHT_PLACEHOLDER" {
			if weightFile == nil {
				return nil, errors.New("no_weight_file")
			}
			result[i] = *weightFile
		} else {
			result[i] = command
		}
	}
	return result, nil
}
