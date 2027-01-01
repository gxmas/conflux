package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/graph"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/source/folder"
)

// Folders of proposals in a run's directory. Each holds <id>.md files in
// the item file format, so an accepted one can be copied into a unit
// folder as it is.
const (
	// ProposalsDir holds the proposals waiting for an answer, and the
	// rejected ones.
	ProposalsDir = "proposals"
	// ProposedDir holds the accepted proposals, which are items of the run.
	ProposedDir = "proposed"
)

// Proposal IDs are the title in lower case, every run of other characters
// than letters and digits turned into one "-", cut to proposalIDMaxLen.
// A title with no letter or digit gives fallbackProposalID. A clash with
// an item or another proposal adds "-2", "-3"...
const (
	proposalIDMaxLen   = 48
	fallbackProposalID = "proposal"
)

// ExportArgs are the arguments of the "export-proposed" command. To is the
// folder whose items/ gets the files; empty means the run's unit folder.
// The CLI sends it as an absolute path, since the engine's working
// directory is not the caller's.
type ExportArgs struct {
	RunID string `json:"run_id"`
	To    string `json:"to"`
}

// ExportData is the reply to "export-proposed": the files written, sorted.
type ExportData struct {
	Files []string `json:"files"`
}

// takeProposalsLocked reads the proposals/<n>.md files of item's finished
// attempt folder out and hands each to proposeLocked, with the item's repo
// for a proposal that names none. A proposal that can't be read or
// recorded is logged and skipped. l.mu must be held.
func (l *runLoop) takeProposalsLocked(r *activeRun, item, out string) {
	paths, err := filepath.Glob(filepath.Join(out, agentcli.ProposalsDir, "*.md"))
	if err != nil {
		l.e.log.Printf("run %s: item %s: proposals: %v", r.id, item, err)
		return
	}
	for _, path := range paths {
		it, err := folder.ParseItem(path)
		if err == nil {
			if it.Repo == "" {
				it.Repo = r.unit.Items[item].Repo
			}
			err = l.proposeLocked(r, item, it)
		}
		if err != nil {
			l.e.log.Printf("run %s: item %s: proposal %s: %v", r.id, item, path, err)
		}
	}
}

// proposeLocked handles proposal it made by item. A title already proposed
// only adds item to that proposal's proposers. A new proposal gets an ID,
// is saved in ProposalsDir and recorded as item.proposed; then it is added
// at once when the unit sets auto_add_proposed and it fits the graph, and
// becomes a question otherwise. l.mu must be held.
func (l *runLoop) proposeLocked(r *activeRun, item string, it *model.Item) error {
	if p := r.state.ProposalByTitle(it.Title); p != nil {
		if slices.Contains(p.By, item) {
			return nil
		}
		return r.record(core.EvItemProposed, "", core.ItemProposedData{ID: p.ID, Title: p.Title, By: append(slices.Clone(p.By), item)})
	}
	if it.Title == "" {
		return errors.New("the proposal has no title")
	}
	it.ID = proposalID(r, it.Title)
	data, err := folder.FormatItem(it)
	if err != nil {
		return err
	}
	dir := filepath.Join(r.dir, ProposalsDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, it.ID+".md")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	if err := r.record(core.EvItemProposed, "", core.ItemProposedData{ID: it.ID, Title: it.Title, By: []string{item}}); err != nil {
		return err
	}
	problems := proposalProblems(r.unit, it)
	if r.unit.Settings.AutoAddProposed && len(problems) == 0 {
		return l.addProposalLocked(r, it.ID)
	}
	return l.raiseQuestionLocked(r, proposalQuestion(r, item, it, path, problems))
}

// proposalQuestion is the question asking whether to add proposal it, made
// by item and saved at path. A proposal with graph problems can only be
// rejected.
func proposalQuestion(r *activeRun, item string, it *model.Item, path string, problems []graph.Problem) core.QuestionAskedData {
	deps := "nothing"
	if len(it.DependsOn) > 0 {
		deps = strings.Join(it.DependsOn, ", ")
	}
	text := fmt.Sprintf("Item %s proposes a new item %q (ID %s, repo %s, depends on %s); its spec is in %s. ",
		item, it.Title, it.ID, it.Repo, deps, path)
	d := core.QuestionAskedData{ID: nextQuestionID(r.state), Proposal: it.ID}
	if len(problems) > 0 {
		d.Text = text + "It can't be added as written: " + problemList(problems) + ". Answer reject to close this question."
		d.Options = []string{core.AnswerReject}
		return d
	}
	d.Text = text + "Answer accept to add it to this run, or reject to leave it out."
	d.Options = []string{core.AnswerAccept, core.AnswerReject}
	return d
}

// answeredProposalLocked adds the proposal question q asks about when q is
// answered AnswerAccept; it does nothing for other questions and answers.
// l.mu must be held.
func (l *runLoop) answeredProposalLocked(r *activeRun, q *core.Question) error {
	if q.Proposal == "" || q.Answer != core.AnswerAccept {
		return nil
	}
	return l.addProposalLocked(r, q.Proposal)
}

// addProposalLocked adds proposal id to the run's graph: its file moves
// from ProposalsDir to ProposedDir, the item, marked Proposed, joins
// r.unit.Items (which is also r.state.Unit) and unit.json is rewritten,
// then item.added gives it a status in r.state. It fails, changing
// nothing, when the proposal no longer fits the graph. l.mu must be held.
func (l *runLoop) addProposalLocked(r *activeRun, id string) error {
	pending := filepath.Join(r.dir, ProposalsDir, id+".md")
	it, err := folder.ParseItem(pending)
	if err != nil {
		return err
	}
	it.Proposed = true
	if problems := proposalProblems(r.unit, it); len(problems) > 0 {
		return fmt.Errorf("proposal %s can't be added: %s", id, problemList(problems))
	}
	dir := filepath.Join(r.dir, ProposedDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Rename(pending, filepath.Join(dir, id+".md")); err != nil {
		return err
	}
	r.unit.Items[id] = it
	if err := WriteUnit(r.dir, r.unit); err != nil {
		delete(r.unit.Items, id)
		return err
	}
	return r.record(core.EvItemAdded, id, core.ItemAddedData{ID: id})
}

// proposalProblems returns the problems the unit's graph would have with
// it added: an unknown repo or dependency, a missing Acceptance section, a
// cycle.
func proposalProblems(u *model.Unit, it *model.Item) []graph.Problem {
	with := *u
	with.Items = make(map[string]*model.Item, len(u.Items)+1)
	for id, other := range u.Items {
		with.Items[id] = other
	}
	with.Items[it.ID] = it
	return graph.Check(&with)
}

// problemList joins problems into one line.
func problemList(problems []graph.Problem) string {
	lines := make([]string, len(problems))
	for i, p := range problems {
		lines[i] = p.String()
	}
	return strings.Join(lines, "; ")
}

// proposalID returns a new proposal's ID, from its title, that no item or
// proposal of r has.
func proposalID(r *activeRun, title string) string {
	base := titleSlug(title)
	taken := func(id string) bool {
		_, item := r.unit.Items[id]
		_, proposal := r.state.Proposals[id]
		return item || proposal
	}
	id := base
	for n := 2; taken(id); n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	return id
}

// titleSlug is title in lower case with every run of characters other than
// ASCII letters and digits turned into one "-", trimmed of "-" and cut to
// proposalIDMaxLen; fallbackProposalID when nothing is left.
func titleSlug(title string) string {
	var b strings.Builder
	dash := false
	for _, c := range strings.ToLower(title) {
		if ('a' <= c && c <= 'z') || ('0' <= c && c <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(c)
			dash = false
			continue
		}
		dash = true
	}
	s := b.String()
	if len(s) > proposalIDMaxLen {
		s = strings.TrimRight(s[:proposalIDMaxLen], "-")
	}
	if s == "" {
		return fallbackProposalID
	}
	return s
}

// handleExportProposed serves "export-proposed": ExportArgs in, ExportData
// out.
func (e *Engine) handleExportProposed(ctx context.Context, raw json.RawMessage) (any, error) {
	var args ExportArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, fmt.Errorf("bad args: %w", err)
		}
	}
	if args.RunID == "" {
		return nil, errors.New("no run given")
	}
	files, err := ExportProposed(e.home, args.RunID, args.To)
	if err != nil {
		return nil, err
	}
	return ExportData{Files: files}, nil
}

// ExportProposed copies the accepted proposals of run runID in home into
// to/items, as <id>.md item files, and returns the paths written, sorted.
// An empty to means the run's unit folder. It writes nothing anywhere else,
// and nothing at all when a file it would write already exists. A run with
// no accepted proposal writes nothing and returns no paths. A failed copy
// returns the error; the files copied before it stay.
func ExportProposed(home, runID, to string) ([]string, error) {
	runDir := RunDir(home, runID)
	if to == "" {
		u, err := ReadUnit(runDir)
		if err != nil {
			return nil, err
		}
		to = u.Key
	}
	srcs, err := filepath.Glob(filepath.Join(runDir, ProposedDir, "*.md"))
	if err != nil || len(srcs) == 0 {
		return nil, err
	}
	dstDir := filepath.Join(to, folder.ItemsDir)
	var clashes, dsts []string
	for _, src := range srcs {
		dst := filepath.Join(dstDir, filepath.Base(src))
		if _, err := os.Lstat(dst); err == nil {
			clashes = append(clashes, dst)
		}
		dsts = append(dsts, dst)
	}
	if len(clashes) > 0 {
		return nil, fmt.Errorf("not exporting: these files already exist: %s", strings.Join(clashes, ", "))
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return nil, err
	}
	for i, src := range srcs {
		data, err := os.ReadFile(src)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(dsts[i], data, 0o644); err != nil {
			return nil, err
		}
	}
	return dsts, nil
}
