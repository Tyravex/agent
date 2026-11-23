package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	commands "github.com/Tyravex/agent/internal/command"
)

var ErrInvalidServiceLifecycleCommand = errors.New(
	"invalid service lifecycle command",
)

// ServiceLifecycleCommand represents a validated command.execute
// payload for start, stop or restart.
//
// Installation commands are handled by the separate installation
// decoder and must not be accepted here.
type ServiceLifecycleCommand struct {
	CommandID  string             `json:"commandId"`
	Operation  commands.Operation `json:"operation"`
	ServiceID  string             `json:"serviceId"`
	Parameters json.RawMessage    `json:"parameters"`
}

// DecodeServiceLifecycleCommand validates the lifecycle command
// received from the Panel.
//
// Lifecycle operations require empty parameters; stop also accepts force: true.
// Unknown fields, malformed JSON and duplicate JSON keys are rejected.
func DecodeServiceLifecycleCommand(
	data json.RawMessage,
) (ServiceLifecycleCommand, error) {
	if err := RejectDuplicateJSONKeys(data); err != nil {
		return ServiceLifecycleCommand{}, fmt.Errorf(
			"%w: %v",
			ErrInvalidServiceLifecycleCommand,
			err,
		)
	}

	var command ServiceLifecycleCommand
	if err := decodeLifecycleStrict(data, &command); err != nil {
		return ServiceLifecycleCommand{}, fmt.Errorf(
			"%w: %v",
			ErrInvalidServiceLifecycleCommand,
			err,
		)
	}

	if err := command.Validate(); err != nil {
		return ServiceLifecycleCommand{}, err
	}

	return command, nil
}

// Validate checks the command identity, operation and parameters.
func (c ServiceLifecycleCommand) Validate() error {
	if strings.TrimSpace(c.CommandID) == "" ||
		len(c.CommandID) > 128 {
		return fmt.Errorf(
			"%w: invalid command ID",
			ErrInvalidServiceLifecycleCommand,
		)
	}

	if strings.TrimSpace(c.ServiceID) == "" {
		return fmt.Errorf(
			"%w: missing service ID",
			ErrInvalidServiceLifecycleCommand,
		)
	}

	switch c.Operation {
	case commands.ServiceStart,
		commands.ServiceStop,
		commands.ServiceRestart:
	default:
		return fmt.Errorf(
			"%w: unsupported operation %q",
			ErrInvalidServiceLifecycleCommand,
			c.Operation,
		)
	}

	if len(c.Parameters) == 0 {
		return fmt.Errorf(
			"%w: missing parameters",
			ErrInvalidServiceLifecycleCommand,
		)
	}

	var parameters map[string]json.RawMessage
	if err := json.Unmarshal(
		c.Parameters,
		&parameters,
	); err != nil {
		return fmt.Errorf(
			"%w: invalid parameters: %v",
			ErrInvalidServiceLifecycleCommand,
			err,
		)
	}

	if c.Operation == commands.ServiceStop && len(parameters) == 1 {
		var force bool
		if raw, ok := parameters["force"]; ok && json.Unmarshal(raw, &force) == nil && force {
			return nil
		}
	}
	if parameters == nil || len(parameters) != 0 {
		return fmt.Errorf(
			"%w: lifecycle parameters must be an empty object",
			ErrInvalidServiceLifecycleCommand,
		)
	}

	return nil
}

// DispatcherCommand converts the validated transport command
// into the internal commands package representation.
func (c ServiceLifecycleCommand) DispatcherCommand() (
	commands.Command,
	error,
) {
	if err := c.Validate(); err != nil {
		return commands.Command{}, err
	}

	var parameters struct {
		Force bool `json:"force"`
	}
	_ = json.Unmarshal(c.Parameters, &parameters)
	return commands.Command{
		Force:     parameters.Force,
		ID:        c.CommandID,
		ServiceID: c.ServiceID,
		Operation: c.Operation,
	}, nil
}
