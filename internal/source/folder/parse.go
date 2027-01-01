// Package folder reads a work unit from a folder: UNIT.md holds the unit's
// settings in YAML front matter and its goal in the body, and items/<id>.md
// holds one item each, with metadata in front matter and the spec in the
// body. See docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md, section 2.
package folder

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/gxmas/conflux/internal/model"
)

// UnitFile is the name of the unit file inside a unit folder.
const UnitFile = "UNIT.md"

// ItemsDir is the name of the items folder inside a unit folder.
const ItemsDir = "items"

type unitFront struct {
	Status     string               `yaml:"status"`
	Repos      map[string]repoFront `yaml:"repos"`
	UnitBranch string               `yaml:"unit_branch"`
	Settings   settingsFront        `yaml:"settings"`
}

type repoFront struct {
	Path   string `yaml:"path"`
	Remote string `yaml:"remote"`
	Base   string `yaml:"base"`
}

type settingsFront struct {
	OutsideActions  bool         `yaml:"outside_actions"`
	AutoAddProposed bool         `yaml:"auto_add_proposed"`
	MaxAgents       int          `yaml:"max_agents"`
	Priority        int          `yaml:"priority"`
	Verifier        *bool        `yaml:"verifier"`
	Batching        *bool        `yaml:"batching"`
	FinalCheck      string       `yaml:"final_check"`
	Budgets         budgetsFront `yaml:"budgets"`
}

type budgetsFront struct {
	Attempts    int     `yaml:"attempts"`
	AttemptTime string  `yaml:"attempt_time"` // Go duration, e.g. "45m"
	CostUSD     float64 `yaml:"cost_usd"`
}

type itemFront struct {
	Repo       string   `yaml:"repo,omitempty"`
	Title      string   `yaml:"title,omitempty"`
	DependsOn  []string `yaml:"depends_on,omitempty"`
	Touches    []string `yaml:"touches,omitempty"`
	Checks     []string `yaml:"checks,omitempty"`
	SerialWith []string `yaml:"serial_with,omitempty"`
	Done       bool     `yaml:"done,omitempty"`
}

// ParseUnit reads the unit folder dir. It only reads: it never writes to
// dir. It checks the file format only; the graph (dependencies, repos,
// Acceptance sections) is checked elsewhere.
func ParseUnit(dir string) (*model.Unit, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("unit folder %s: %w", dir, err)
	}

	unitPath := filepath.Join(abs, UnitFile)
	data, err := os.ReadFile(unitPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("unit folder %s: no %s", abs, UnitFile)
		}
		return nil, err
	}
	var uf unitFront
	body, err := parseFile(unitPath, data, &uf)
	if err != nil {
		return nil, err
	}

	attemptTime, err := parseDuration(uf.Settings.Budgets.AttemptTime)
	if err != nil {
		return nil, fmt.Errorf("%s: settings.budgets.attempt_time: %w", unitPath, err)
	}

	u := &model.Unit{
		Key:        abs,
		Name:       filepath.Base(abs),
		Status:     uf.Status,
		Goal:       body,
		UnitBranch: uf.UnitBranch,
		Repos:      make(map[string]model.RepoRef, len(uf.Repos)),
		Settings: model.Settings{
			OutsideActions:  uf.Settings.OutsideActions,
			AutoAddProposed: uf.Settings.AutoAddProposed,
			MaxAgents:       uf.Settings.MaxAgents,
			Priority:        uf.Settings.Priority,
			Verifier:        uf.Settings.Verifier,
			Batching:        uf.Settings.Batching,
			FinalCheck:      uf.Settings.FinalCheck,
			Budgets: model.Budgets{
				Attempts:    uf.Settings.Budgets.Attempts,
				AttemptTime: attemptTime,
				CostUSD:     uf.Settings.Budgets.CostUSD,
			},
		},
		Items: map[string]*model.Item{},
	}
	if u.UnitBranch == "" {
		u.UnitBranch = "conflux/" + u.Name
	}
	for name, r := range uf.Repos {
		u.Repos[name] = model.RepoRef{Name: name, Path: r.Path, Remote: r.Remote, Base: r.Base}
	}

	itemsDir := filepath.Join(abs, ItemsDir)
	entries, err := os.ReadDir(itemsDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		it, err := ParseItem(filepath.Join(itemsDir, e.Name()))
		if err != nil {
			return nil, err
		}
		u.Items[it.ID] = it
	}
	return u, nil
}

// ParseItem reads the item file at path. The item's ID is the file name
// without ".md". It checks the file format only, like ParseUnit.
func ParseItem(path string) (*model.Item, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f itemFront
	body, err := parseFile(path, data, &f)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	return &model.Item{
		ID:         strings.TrimSuffix(filepath.Base(path), ".md"),
		Repo:       f.Repo,
		Title:      f.Title,
		Spec:       body,
		SpecHash:   hex.EncodeToString(sum[:]),
		DependsOn:  f.DependsOn,
		Touches:    f.Touches,
		Checks:     f.Checks,
		SerialWith: f.SerialWith,
		Done:       f.Done,
	}, nil
}

// FormatItem renders it as an item file that ParseItem reads back: its
// front matter fields that are set, then its spec. The ID is not written:
// it is the file's name.
func FormatItem(it *model.Item) ([]byte, error) {
	front, err := yaml.Marshal(itemFront{
		Repo:       it.Repo,
		Title:      it.Title,
		DependsOn:  it.DependsOn,
		Touches:    it.Touches,
		Checks:     it.Checks,
		SerialWith: it.SerialWith,
		Done:       it.Done,
	})
	if err != nil {
		return nil, fmt.Errorf("item %s: %w", it.ID, err)
	}
	return []byte("---\n" + string(front) + "---\n" + it.Spec + "\n"), nil
}

// parseFile splits data into YAML front matter, decoded strictly into out,
// and the Markdown body, returned with surrounding blank space trimmed.
func parseFile(path string, data []byte, out any) (string, error) {
	front, body, err := splitFrontMatter(data)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(front))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil && !errors.Is(err, io.EOF) {
		if key, line, ok := unknownField(err); ok {
			// +1: yaml counts from the line after the opening "---".
			return "", fmt.Errorf("%s:%d: unknown front matter key %q", path, line+1, key)
		}
		return "", fmt.Errorf("%s: front matter: %w", path, err)
	}
	return strings.TrimSpace(string(body)), nil
}

// splitFrontMatter expects data to start with a "---" line and the front
// matter to end at the next "---" line.
func splitFrontMatter(data []byte) (front, body []byte, err error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // UTF-8 BOM
	first, rest, _ := cutLine(data)
	if strings.TrimRight(string(first), " \t\r") != "---" {
		return nil, nil, errors.New(`no front matter: the file must start with a "---" line`)
	}
	start := rest
	for len(rest) > 0 {
		line, next, _ := cutLine(rest)
		if strings.TrimRight(string(line), " \t\r") == "---" {
			return start[:len(start)-len(rest)], next, nil
		}
		rest = next
	}
	return nil, nil, errors.New(`front matter is not closed by a "---" line`)
}

// cutLine returns the first line of data without its "\n", and the rest.
func cutLine(data []byte) (line, rest []byte, found bool) {
	return bytes.Cut(data, []byte("\n"))
}

var unknownFieldRE = regexp.MustCompile(`line (\d+): field (\S+) not found in type`)

// unknownField reports the first unknown key in a yaml.v3 strict decode
// error.
func unknownField(err error) (key string, line int, ok bool) {
	var te *yaml.TypeError
	if !errors.As(err, &te) {
		return "", 0, false
	}
	for _, msg := range te.Errors {
		if m := unknownFieldRE.FindStringSubmatch(msg); m != nil {
			line, _ = strconv.Atoi(m[1])
			return m[2], line, true
		}
	}
	return "", 0, false
}

func parseDuration(s string) (time.Duration, error) {
	if s == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, err
	}
	if d < 0 {
		return 0, fmt.Errorf("negative duration %q", s)
	}
	return d, nil
}
