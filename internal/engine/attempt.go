package engine

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/profile"
	"github.com/gxmas/conflux/internal/prompt"
)

// SystemFile, in an attempt folder, holds the role instructions given to
// the agent as its system prompt addition.
const SystemFile = "system.md"

// DenyCommands are the commands every agent is refused (design section
// "6. The agent adapter", safety): pushing, remotes, gh, global git config,
// and deleting outside the worktree. Command prefixes can't tell a path in
// the worktree from one outside it, so rm of any absolute, home or parent
// path is refused; the agent deletes with relative paths. The OS sandbox,
// not this list, is the real boundary for deletions.
var DenyCommands = []string{
	"git push", "git remote", "gh", "git config --global",
	"rm /*", "rm * /*", "rm ~*", "rm * ~*", "rm ..*", "rm * ..*",
}

// writePrompts writes the attempt's system.md and prompt.md into out, built
// by prompt.ItemPrompt from the run's state, the reports of finished items,
// the item's repo profile, the snapshots snaps of other repos, and why the previous attempt was sent back
// (readSendBack) and its report, and returns their paths.
func (r *activeRun) writePrompts(home string, si core.StartItem, out string, snaps []core.Snapshot) (promptPath, systemPath string, err error) {
	previous := AttemptDir(home, r.id, si.Item, si.Attempt-1)
	previousReport, _ := os.ReadFile(filepath.Join(previous, agentcli.ReportFile))
	system, text := prompt.ItemPrompt(prompt.ItemInput{
		Run:             r.state,
		Item:            si.Item,
		Reports:         readReports(r.dir, r.state),
		Profile:         r.profiles[r.unit.Items[si.Item].Repo],
		Snapshots:       promptSnapshots(snaps),
		Attempt:         si.Attempt,
		MaxAttempts:     r.state.AttemptLimit(si.Item),
		TimeLimit:       r.state.TimeLimit(si.Item),
		PreviousFailure: readSendBack(previous),
		PreviousReport:  string(previousReport),
	})
	return writePromptFiles(out, system, text)
}

// readSendBack returns why the item was sent back after the attempt whose
// folder is dir: its verifier rejection (RejectionFile) or the
// integrator's rework notes (ReworkFile); "" when it has neither.
func readSendBack(dir string) string {
	var b strings.Builder
	for _, name := range []string{RejectionFile, ReworkFile} {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		b.Write(data)
	}
	return b.String()
}

// writePromptFiles writes system to system.md and text to prompt.md in out
// and returns their paths.
func writePromptFiles(out, system, text string) (promptPath, systemPath string, err error) {
	promptPath = filepath.Join(out, PromptFile)
	systemPath = filepath.Join(out, SystemFile)
	if err := os.WriteFile(systemPath, []byte(system), 0o600); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(promptPath, []byte(text), 0o600); err != nil {
		return "", "", err
	}
	return promptPath, systemPath, nil
}

// readReports returns the reports of the finished items of s, the state of
// the run in runDir, by item ID, read from the attempt that finished each
// one. Items whose report can't be read are left out.
func readReports(runDir string, s *core.RunState) map[string]string {
	reports := map[string]string{}
	for id, st := range s.Items {
		if st.Commit == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(attemptDirIn(runDir, id, st.Attempt), agentcli.ReportFile))
		if err == nil {
			reports[id] = string(data)
		}
	}
	return reports
}

// itemPolicy is an item agent's permission policy: it may write to the
// worktree, the profile's caches and the repo's common git dir (where
// worktree commits store their objects), read the snapshots, reach the
// adapter's hosts and the profile's network hosts, and run anything but
// DenyCommands. prof must not
// be nil.
func itemPolicy(p prepared, prof *profile.Profile, adapterHosts []string) agent.Policy {
	write := []string{p.worktree, p.gitDir}
	for _, c := range prof.Caches {
		write = append(write, cacheDir(c, p.worktree))
	}
	return agent.Policy{
		WriteDirs:    write,
		ReadDirs:     snapshotPaths(p.snapshots),
		DenyCommands: DenyCommands,
		AllowHosts:   agentHosts(prof, adapterHosts),
	}
}

// agentHosts are the network hosts an agent may reach: the adapter's own
// and the profile's.
func agentHosts(prof *profile.Profile, adapterHosts []string) []string {
	return append(append([]string(nil), adapterHosts...), prof.Network...)
}

// cacheDir resolves a profile cache path: "~" and absolute paths as they
// are, relative paths against the worktree.
func cacheDir(c, wt string) string {
	if filepath.IsAbs(c) || c == "~" || strings.HasPrefix(c, "~/") {
		return config.ExpandPath(c)
	}
	return filepath.Join(wt, c)
}
