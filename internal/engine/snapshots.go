package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/profile"
	"github.com/gxmas/conflux/internal/prompt"
)

// Cross-repo builds, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md
// ("Decision: readiness across repos" and "Cross-repo builds"): an item
// with dependencies in other repos gets a read-only snapshot worktree of
// each of those repos, pinned to its unit branch tip when the item starts,
// and the item repo's profile command consumes[<repo>] runs in the item's
// worktree before the agent starts. The merge candidates and the final
// check apply consumes the same way in the integrator worktree, with the
// unit branch tips of the moment.

const (
	// SnapshotPrefix starts the name of a snapshot worktree, next to the
	// item worktrees: <worktrees>/<run>/<repo>/_snap-<short commit>.
	SnapshotPrefix = "_snap-"
	// snapshotCommitLen is the length of the commit in a snapshot's name.
	snapshotCommitLen = 12
	// ConsumesDir, in an attempt folder, holds the logs of the consumes
	// commands run before the agent starts.
	ConsumesDir = "consumes"
	// ConsumesReason starts the reason of item.failed when a consumes
	// command fails or changes tracked files.
	ConsumesReason = "consumes"
	// snapshotPlaceholder, in a consumes command, is replaced by the
	// snapshot's path.
	snapshotPlaceholder = "{snapshot}"
)

// otherRepos returns, in name order, the repos other than repo that hold
// a dependency, direct or indirect, of the items ids of u.
func otherRepos(u *model.Unit, ids []string, repo string) []string {
	seen := map[string]bool{}
	var repos []string
	todo := slices.Clone(ids)
	for len(todo) > 0 {
		id := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, dep := range u.Items[id].DependsOn {
			if seen[dep] {
				continue
			}
			seen[dep] = true
			todo = append(todo, dep)
			if r := u.Items[dep].Repo; r != repo && !slices.Contains(repos, r) {
				repos = append(repos, r)
			}
		}
	}
	slices.Sort(repos)
	return repos
}

// repoItems returns the IDs of u's items in repo.
func repoItems(u *model.Unit, repo string) []string {
	var ids []string
	for id, it := range u.Items {
		if it.Repo == repo {
			ids = append(ids, id)
		}
	}
	return ids
}

// snapshotsLocked returns a snapshot of each of repos for r: at its commit
// in pinned when pinned has the repo, else at the repo's unit branch tip.
// A snapshot worktree whose folder doesn't exist is created, detached,
// after pruning the records of worktrees whose folder is gone; one that
// exists is shared. l.mu must be held.
func (l *runLoop) snapshotsLocked(r *activeRun, repos []string, pinned []core.Snapshot) ([]core.Snapshot, error) {
	snaps := make([]core.Snapshot, 0, len(repos))
	for _, name := range repos {
		ref := r.unit.Repos[name]
		g := gitx.Repo{Dir: ref.Path}
		commit := ""
		if i := slices.IndexFunc(pinned, func(s core.Snapshot) bool { return s.Repo == name }); i >= 0 {
			commit = pinned[i].Commit
		} else {
			tip, err := g.RevParse("refs/heads/" + r.unit.UnitBranch)
			if err != nil {
				return nil, fmt.Errorf("snapshot of %s: %w", name, err)
			}
			commit = tip
		}
		path := worktreePath(l.e.home, r.cfg, r.id, name, ref, SnapshotPrefix+commit[:snapshotCommitLen])
		if !isDir(path) {
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				return nil, err
			}
			if err := g.PruneWorktrees(); err != nil {
				return nil, err
			}
			if err := g.AddDetachedWorktree(path, commit); err != nil {
				return nil, fmt.Errorf("snapshot of %s: %w", name, err)
			}
		}
		snaps = append(snaps, core.Snapshot{Repo: name, Commit: commit, Path: path})
	}
	return snaps, nil
}

// consume runs, in the worktree dir, prof's consumes command for each of
// snaps that has one, with snapshotPlaceholder replaced by the snapshot's
// path and its output in the next log of logDir. It returns the item.failed
// data of the first command that fails or changes dir's tracked files, or
// nil when all pass. An error means nothing more is to be recorded: the
// engine is stopping or a log can't be written.
func (l *runLoop) consume(prof *profile.Profile, dir, logDir string, snaps []core.Snapshot) (*core.ItemFailedData, error) {
	if len(snaps) == 0 {
		return nil, nil
	}
	before, err := gitx.TrackedDiff(dir)
	if err != nil {
		return &core.ItemFailedData{Reason: ConsumesReason + ": " + err.Error()}, nil
	}
	for _, s := range snaps {
		command := prof.Consumes[s.Repo]
		if command == "" {
			continue
		}
		if err := os.MkdirAll(logDir, 0o700); err != nil {
			return nil, err
		}
		log := nextLog(logDir)
		passed, err := l.runCommand(dir, strings.ReplaceAll(command, snapshotPlaceholder, s.Path), log)
		if err != nil {
			return nil, err
		}
		if !passed {
			return &core.ItemFailedData{Reason: fmt.Sprintf("%s: the command for %s failed", ConsumesReason, s.Repo), Output: log}, nil
		}
		after, err := gitx.TrackedDiff(dir)
		if err != nil {
			return &core.ItemFailedData{Reason: ConsumesReason + ": " + err.Error(), Output: log}, nil
		}
		if after != before {
			return &core.ItemFailedData{Reason: fmt.Sprintf("%s: the command for %s changed tracked files; it may write only ignored files", ConsumesReason, s.Repo), Output: log}, nil
		}
	}
	return nil, nil
}

// consumeIn applies repo's consumes in its integrator worktree integ, with
// snapshots of the other repos its items depend on at their unit branch
// tips, logging to logDir (consume).
func (l *runLoop) consumeIn(r *activeRun, repo, integ, logDir string) (*core.ItemFailedData, error) {
	l.mu.Lock()
	snaps, err := l.snapshotsLocked(r, otherRepos(r.unit, repoItems(r.unit, repo), repo), nil)
	l.mu.Unlock()
	if err != nil {
		return &core.ItemFailedData{Reason: ConsumesReason + ": " + err.Error()}, nil
	}
	return l.consume(r.profiles[repo], integ, logDir, snaps)
}

// promptSnapshots returns snaps by repo, for the item prompt.
func promptSnapshots(snaps []core.Snapshot) map[string]prompt.Snapshot {
	m := make(map[string]prompt.Snapshot, len(snaps))
	for _, s := range snaps {
		m[s.Repo] = prompt.Snapshot{Repo: s.Repo, Path: s.Path, Commit: s.Commit}
	}
	return m
}

// snapshotPaths returns the paths of snaps; nil when there are none.
func snapshotPaths(snaps []core.Snapshot) []string {
	var paths []string
	for _, s := range snaps {
		paths = append(paths, s.Path)
	}
	return paths
}

// isSnapshot reports whether a worktree named name is a snapshot.
func isSnapshot(name string) bool {
	return strings.HasPrefix(name, SnapshotPrefix)
}
