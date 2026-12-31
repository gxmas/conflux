// Package rpc is the protocol between the conflux CLI and the engine: JSON
// lines over the Unix socket $CONFLUX_HOME/engine.sock. Each request is one
// JSON object on one line, and the engine answers each with one line, in
// order. A connection may carry any number of requests. See
// docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md, sections "1." and "3.".
package rpc

import (
	"encoding/json"
	"path/filepath"
)

// SocketFile is the name of the engine's socket inside the Conflux home.
const SocketFile = "engine.sock"

// SocketPath returns the engine's socket in home.
func SocketPath(home string) string {
	return filepath.Join(home, SocketFile)
}

// Request is one call from a client.
type Request struct {
	Cmd  string          `json:"cmd"`
	Args json.RawMessage `json:"args"`
}

// Response answers one Request. Error is set when OK is false.
type Response struct {
	OK    bool            `json:"ok"`
	Error string          `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

// Commands. Only CmdPing is served in this version; the others are reserved
// for later work and the engine answers them with an error until a handler
// is registered.
const (
	CmdPing           = "ping"
	CmdStart          = "start"
	CmdAnswer         = "answer"
	CmdPause          = "pause"
	CmdResume         = "resume"
	CmdCancel         = "cancel"
	CmdClean          = "clean"
	CmdExportProposed = "export-proposed"
)

// Reserved lists the commands named for later versions.
var Reserved = []string{CmdStart, CmdAnswer, CmdPause, CmdResume, CmdCancel, CmdClean, CmdExportProposed}

// PingData is the Data of a "ping" response.
type PingData struct {
	PID int `json:"pid"` // the engine's process ID
}
