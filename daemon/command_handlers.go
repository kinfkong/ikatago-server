package daemon

import (
	"log"

	"github.com/kinfkong/ikatago-server/errors"
	"github.com/kinfkong/ikatago-server/sshd"
	"github.com/kinfkong/ikatago-server/utils"
)

func KillCommandHandler(command *ResponseCommand) error {
	log.Printf("INFO got kill command")
	if command == nil || command.Command != "kill" || len(command.Args) < 1 {
		return errors.CreateError(400, "invalid_command")
	}
	cmdID := command.Args[0]

	log.Printf("INFO killing command: %v", cmdID)
	return utils.GetCmdManager().KillCommand(cmdID)
}
func PreloadKatagoCommandHandler(command *ResponseCommand) error {
	if command == nil || command.Command != "preload-katago" || command.Args == nil {
		return errors.CreateError(400, "invalid_command")
	}
	log.Printf("INFO preload katago command: %s", command.Args)

	_, err := sshd.PreloadKatago(nil, command.Args...)
	if err != nil {
		log.Printf("failed to preload katago: %+v\n", err)
		return err
	}
	return nil
}
