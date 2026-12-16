package cmdutil

import (
	"context"
	"errors"

	"github.com/JetBrains/teamcity-cli/internal/output"
	"github.com/charmbracelet/huh"
)

// ProgramEnded reports a command result without exposing errors that may contain credentials.
func ProgramEnded(p *output.Printer, ctx context.Context, err error, done, failed string) {
	switch {
	case errors.Is(ctx.Err(), context.Canceled), errors.Is(err, context.Canceled), errors.Is(err, huh.ErrUserAborted):
		p.ProgramStatus(output.ProgramIdle, "")
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
		p.ProgramStatus(output.ProgramError, failed+": timed out")
	case err != nil:
		p.ProgramStatus(output.ProgramError, failed)
	default:
		p.ProgramStatus(output.ProgramDone, done)
	}
}

// WatchEnded reports the observed outcome without treating an early exit as completion.
func WatchEnded(p *output.Printer, ctx context.Context, runID string, finished bool, err error) {
	state, message := watchOutcome(ctx, finished, err)
	if message != "" {
		message = "Run " + runID + ": " + message
	}
	p.ProgramStatus(state, message)
}

func watchOutcome(ctx context.Context, finished bool, err error) (string, string) {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
		return output.ProgramError, "watch timed out"
	case errors.Is(ctx.Err(), context.Canceled), errors.Is(err, context.Canceled):
		return output.ProgramIdle, ""
	case err == nil && finished:
		return output.ProgramDone, "succeeded"
	case err == nil:
		return output.ProgramIdle, ""
	}
	if exit, ok := errors.AsType[*ExitError](err); ok {
		switch exit.Code {
		case ExitTimeout:
			return output.ProgramError, "watch timed out"
		case ExitFailure:
			if finished {
				return output.ProgramError, "failed"
			}
		case ExitCancelled:
			if finished {
				return output.ProgramError, "canceled"
			}
		}
	}
	return output.ProgramError, "could not continue watching"
}
