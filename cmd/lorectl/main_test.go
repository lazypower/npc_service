package main

import (
	"errors"
	"testing"

	"npc_service/internal/lorectl/exitcodes"
	"npc_service/internal/lorectl/phase0"
	"npc_service/internal/lorectl/phase1"
	"npc_service/internal/lorectl/phase2"
)

type exitStub struct {
	code int
}

func (e *exitStub) Exit(code int) {
	e.code = code
	panic("exit")
}

func TestHandlePhase0ErrorOutput(t *testing.T) {
	stub := &exitStub{}
	previousExit := exitFunc
	exitFunc = stub.Exit
	t.Cleanup(func() {
		exitFunc = previousExit
	})

	err := phase0.OutputError{Err: errors.New("malformed output")}

	defer func() {
		recover()
		if stub.code != exitcodes.ExitPhase0Failure {
			t.Fatalf("expected exit code %d, got %d", exitcodes.ExitPhase0Failure, stub.code)
		}
	}()

	handlePhase0Error(err)
}

func TestHandlePhase0ErrorOther(t *testing.T) {
	stub := &exitStub{}
	previousExit := exitFunc
	exitFunc = stub.Exit
	t.Cleanup(func() {
		exitFunc = previousExit
	})

	err := errors.New("network down")

	defer func() {
		recover()
		if stub.code != exitcodes.ExitPhase0Failure {
			t.Fatalf("expected exit code %d, got %d", exitcodes.ExitPhase0Failure, stub.code)
		}
	}()

	handlePhase0Error(err)
}

func TestHandlePhase1ErrorOutput(t *testing.T) {
	stub := &exitStub{}
	previousExit := exitFunc
	exitFunc = stub.Exit
	t.Cleanup(func() {
		exitFunc = previousExit
	})

	err := phase1.OutputError{Err: errors.New("malformed output")}

	defer func() {
		recover()
		if stub.code != exitcodes.ExitPhase1Failure {
			t.Fatalf("expected exit code %d, got %d", exitcodes.ExitPhase1Failure, stub.code)
		}
	}()

	handlePhase1Error(err)
}

func TestHandlePhase1ErrorOther(t *testing.T) {
	stub := &exitStub{}
	previousExit := exitFunc
	exitFunc = stub.Exit
	t.Cleanup(func() {
		exitFunc = previousExit
	})

	err := errors.New("timeout")

	defer func() {
		recover()
		if stub.code != exitcodes.ExitPhase1Failure {
			t.Fatalf("expected exit code %d, got %d", exitcodes.ExitPhase1Failure, stub.code)
		}
	}()

	handlePhase1Error(err)
}

func TestHandlePhase2ErrorOutput(t *testing.T) {
	stub := &exitStub{}
	previousExit := exitFunc
	exitFunc = stub.Exit
	t.Cleanup(func() {
		exitFunc = previousExit
	})

	err := phase2.OutputError{Err: errors.New("malformed output")}

	defer func() {
		recover()
		if stub.code != exitcodes.ExitPhase2Failure {
			t.Fatalf("expected exit code %d, got %d", exitcodes.ExitPhase2Failure, stub.code)
		}
	}()

	handlePhase2Error(err)
}

func TestHandlePhase2ErrorOther(t *testing.T) {
	stub := &exitStub{}
	previousExit := exitFunc
	exitFunc = stub.Exit
	t.Cleanup(func() {
		exitFunc = previousExit
	})

	err := errors.New("LLM down")

	defer func() {
		recover()
		if stub.code != exitcodes.ExitPhase2Failure {
			t.Fatalf("expected exit code %d, got %d", exitcodes.ExitPhase2Failure, stub.code)
		}
	}()

	handlePhase2Error(err)
}
