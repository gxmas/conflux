package folder

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/graph"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/source"
)

// Kind is the folder source's kind.
const Kind = "folder"

type folderSource struct {
	cfg *config.Config
}

// New returns a source reading unit folders; a unit's key is its folder
// path. cfg maps remotes to local clones; nil is an empty config.
func New(cfg *config.Config) source.Source {
	if cfg == nil {
		cfg = &config.Config{}
	}
	return &folderSource{cfg: cfg}
}

func (s *folderSource) Kind() string { return Kind }

// Load parses the unit folder key, runs graph.Check and resolves every repo
// to a local directory in RepoRef.Path:
//   - a path is expanded ("~", and relative to the unit folder) and made
//     absolute; it wins over a remote when both are set;
//   - a remote is looked up in the config's clones by host/owner/repo.
//
// A remote with no clone, or a directory that doesn't exist, is a problem
// on field "repos.<name>". The folder is never written.
func (s *folderSource) Load(ctx context.Context, key string) (*model.Unit, []graph.Problem, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	u, err := ParseUnit(key)
	if err != nil {
		return nil, nil, err
	}
	problems := graph.Check(u)
	problems = append(problems, s.resolveRepos(u)...)
	sort.SliceStable(problems, func(i, j int) bool {
		a, b := problems[i], problems[j]
		if a.Item != b.Item {
			return a.Item < b.Item
		}
		if a.Field != b.Field {
			return a.Field < b.Field
		}
		return a.Message < b.Message
	})
	return u, problems, nil
}

func (s *folderSource) resolveRepos(u *model.Unit) []graph.Problem {
	var ps []graph.Problem
	names := make([]string, 0, len(u.Repos))
	for name := range u.Repos {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		r := u.Repos[name]
		field := "repos." + name
		var dir string
		switch {
		case r.Path != "":
			dir = r.Path
			if !filepath.IsAbs(dir) && dir != "~" && !strings.HasPrefix(dir, "~/") {
				dir = filepath.Join(u.Key, dir)
			}
			dir = config.ExpandPath(dir)
		case r.Remote != "":
			clone, ok := s.cfg.Clone(r.Remote)
			if !ok {
				msg := fmt.Sprintf("remote %q has no clone in the engine config (add it under clones: in %s)", r.Remote, config.Path())
				if _, valid := config.NormalizeRemote(r.Remote); !valid {
					msg = fmt.Sprintf("remote %q is not a host/owner/repo remote or git URL", r.Remote)
				}
				ps = append(ps, graph.Problem{Field: field, Message: msg})
				continue
			}
			dir = clone
		default:
			continue // graph.Check reports it
		}
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			ps = append(ps, graph.Problem{Field: field, Message: fmt.Sprintf("repo %q: directory %s does not exist", name, dir)})
		}
		r.Path = dir
		u.Repos[name] = r
	}
	return ps
}

// SpecHashes parses the unit folder key and returns each item's SpecHash.
func (s *folderSource) SpecHashes(ctx context.Context, key string) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	u, err := ParseUnit(key)
	if err != nil {
		return nil, err
	}
	hashes := make(map[string]string, len(u.Items))
	for id, it := range u.Items {
		hashes[id] = it.SpecHash
	}
	return hashes, nil
}
