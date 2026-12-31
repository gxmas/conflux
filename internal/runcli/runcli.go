// Package runcli implements the conflux-run command. Agents run builds and
// tests through it: `conflux-run -- <command> [args...]` waits for a
// heavy-step slot from the engine of $CONFLUX_HOME, runs the command with
// its output streamed to conflux-run's own, and gives the slot back. The
// slot is held over one socket connection, so the engine frees it when
// conflux-run exits, even when it is killed.
package runcli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// Exit codes of conflux-run itself; otherwise it exits with the command's
// code.
const (
	ExitUsage    = 2   // no command given
	ExitNoSlot   = 125 // the engine could not be reached or refused the slot
	ExitNotFound = 127 // the command could not be started
	// exitSignalBase plus the signal number is the exit code when the
	// command is killed by a signal, as in a shell.
	exitSignalBase = 128
)

// forwarded are the signals passed on to the command while it runs.
var forwarded = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}

// Run executes conflux-run with args (without the program name) and
// returns the exit code: the command's own, or ExitUsage, ExitNoSlot or
// ExitNotFound when conflux-run fails before the command runs. The
// command's stdin is this process's.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: conflux-run -- <command> [args...]")
		return ExitUsage
	}

	c, err := rpc.Dial(config.Home(), false)
	if err != nil {
		fmt.Fprintf(stderr, "conflux-run: %v\n", err)
		return ExitNoSlot
	}
	defer c.Close()
	var slot engine.SlotData
	err = c.Call(engine.CmdSlotAcquire, engine.SlotAcquireArgs{
		Class: engine.ClassAgent,
		RunID: os.Getenv(engine.EnvRunID),
		Item:  os.Getenv(engine.EnvItem),
	}, &slot)
	if err != nil {
		fmt.Fprintf(stderr, "conflux-run: %v\n", err)
		return ExitNoSlot
	}
	defer c.Call(engine.CmdSlotRelease, engine.SlotReleaseArgs{Token: slot.Token}, nil)

	return runCommand(args, stdout, stderr)
}

// runCommand runs args, passing on the forwarded signals, and returns its
// exit code.
func runCommand(args []string, stdout, stderr io.Writer) int {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(stderr, "conflux-run: %v\n", err)
		return ExitNotFound
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, forwarded...)
	defer signal.Stop(sigs)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case s := <-sigs:
				cmd.Process.Signal(s)
			case <-done:
				return
			}
		}
	}()

	if err := cmd.Wait(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			fmt.Fprintf(stderr, "conflux-run: %v\n", err)
		}
	}
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return exitSignalBase + int(ws.Signal())
	}
	return cmd.ProcessState.ExitCode()
}
