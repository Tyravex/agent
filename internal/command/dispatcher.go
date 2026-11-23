package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type Operation string

const (
	ServiceInstall Operation = "service.install"
	ServiceStart   Operation = "service.start"
	ServiceStop    Operation = "service.stop"
	ServiceRestart Operation = "service.restart"
)

var (
	ErrInvalidCommand       = errors.New("invalid command")
	ErrUnsupportedOperation = errors.New("unsupported operation")
	ErrExecutorUnavailable  = errors.New("command executor unavailable")
)

// Command is the internal representation of a Panel command.
//
// Parameters are not decoded here. The transport layer is
// responsible for strict protocol validation before dispatch.
type Command struct {
	ID        string
	ServiceID string
	Operation Operation
	Force     bool
}

// Executor performs service operations.
//
// Implementations must honor context cancellation where possible.
// Install is deliberately separate because installation requires
// a validated plan, allocations, variables and storage policy.
type Executor interface {
	Start(ctx context.Context, serviceID string) error
	Stop(ctx context.Context, serviceID string) error
	Restart(ctx context.Context, serviceID string) error
}

// InstallExecutor is a separate capability.
//
// The dispatcher intentionally does not accept an incomplete
// service.install command. Installation will be connected once
// its full validated request is available.
// ForceStopExecutor is optional and must never fall back to a graceful stop.
type ForceStopExecutor interface {
	Kill(context.Context, string) error
}

type InstallExecutor interface {
	Install(ctx context.Context, command Command) error
}

type Dispatcher struct {
	executor   Executor
	installer  InstallExecutor
	authorizer *ServiceAuthorizer

	// The authorized constructor must fail closed even
	// when the caller passes a nil authorizer.
	requireAuthorization bool
}

func NewDispatcher(
	executor Executor,
	installer InstallExecutor,
) *Dispatcher {
	return &Dispatcher{
		executor:  executor,
		installer: installer,
	}
}

// NewAuthorizedDispatcher creates a lifecycle-only dispatcher.
//
// It never enables service.install. Every supported operation
// must pass service authorization before reaching the executor.
//
// A nil authorizer is allowed at construction time but causes
// every execution attempt to fail closed.
func NewAuthorizedDispatcher(
	executor Executor,
	authorizer *ServiceAuthorizer,
) *Dispatcher {
	return &Dispatcher{
		executor:             executor,
		authorizer:           authorizer,
		requireAuthorization: true,
	}
}

func (d *Dispatcher) Execute(
	ctx context.Context,
	command Command,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := Validate(command); err != nil {
		return err
	}

	if d == nil {
		return ErrExecutorUnavailable
	}

	if d.requireAuthorization {
		if d.authorizer == nil {
			return ErrAuthorizationUnavailable
		}

		if err := d.authorizer.Authorize(
			ctx,
			command,
		); err != nil {
			return err
		}

		// Check cancellation again after the ownership lookup.
		if err := ctx.Err(); err != nil {
			return err
		}
	}

	switch command.Operation {
	case ServiceInstall:
		if d.installer == nil {
			return fmt.Errorf(
				"%w: installation",
				ErrExecutorUnavailable,
			)
		}
		return d.installer.Install(ctx, command)

	case ServiceStart:
		if d.executor == nil {
			return fmt.Errorf(
				"%w: start",
				ErrExecutorUnavailable,
			)
		}
		return d.executor.Start(ctx, command.ServiceID)

	case ServiceStop:
		if d.executor == nil {
			return fmt.Errorf(
				"%w: stop",
				ErrExecutorUnavailable,
			)
		}
		if command.Force {
			killer, ok := d.executor.(ForceStopExecutor)
			if !ok {
				return ErrExecutorUnavailable
			}
			return killer.Kill(ctx, command.ServiceID)
		}
		return d.executor.Stop(ctx, command.ServiceID)

	case ServiceRestart:
		if d.executor == nil {
			return fmt.Errorf(
				"%w: restart",
				ErrExecutorUnavailable,
			)
		}
		return d.executor.Restart(ctx, command.ServiceID)

	default:
		return fmt.Errorf(
			"%w: %s",
			ErrUnsupportedOperation,
			command.Operation,
		)
	}
}

func Validate(command Command) error {
	if command.Force && command.Operation != ServiceStop {
		return ErrInvalidCommand
	}
	if strings.TrimSpace(command.ID) == "" {
		return fmt.Errorf(
			"%w: missing command ID",
			ErrInvalidCommand,
		)
	}

	if strings.TrimSpace(command.ServiceID) == "" {
		return fmt.Errorf(
			"%w: missing service ID",
			ErrInvalidCommand,
		)
	}

	switch command.Operation {
	case ServiceInstall, ServiceStart, ServiceStop, ServiceRestart:
		return nil

	default:
		return fmt.Errorf(
			"%w: %s",
			ErrUnsupportedOperation,
			command.Operation,
		)
	}
}
