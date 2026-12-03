package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/njverse/Ticket.md/internal/config"
	"github.com/njverse/Ticket.md/internal/store"
	"github.com/njverse/Ticket.md/internal/ticket"
)

type Diagnostic struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Path     string `json:"path,omitempty"`
	TicketID string `json:"ticket_id,omitempty"`
}

type Report struct {
	Valid    bool         `json:"valid"`
	Errors   []Diagnostic `json:"errors"`
	Warnings []Diagnostic `json:"warnings"`
}

func newReport() Report {
	return Report{Valid: true, Errors: []Diagnostic{}, Warnings: []Diagnostic{}}
}

func (r *Report) add(code, message, path, id string) {
	r.Valid = false
	r.Errors = append(r.Errors, Diagnostic{Code: code, Message: message, Path: filepath.ToSlash(path), TicketID: id})
}

func (r *Report) orphan(path string) {
	r.Warnings = append(r.Warnings, Diagnostic{
		Code: "ORPHAN_TEMP", Message: "temporary file remains from an interrupted operation",
		Path: filepath.ToSlash(path),
	})
}

type Snapshot struct {
	Config   config.Config
	files    map[string]ticket.File
	ids      []ticket.ID
	sequence uint64
}

func (p Project) Validate(ctx context.Context, configOnly bool) (Report, error) {
	report := newReport()
	err := p.withStore(ctx, false, func(s *store.Store) error {
		_, report = load(s, configOnly)
		return nil
	})
	return report, err
}

func (p Project) Read(ctx context.Context) (Snapshot, error) {
	var snapshot Snapshot
	err := p.withStore(ctx, false, func(s *store.Store) error {
		var err error
		snapshot, err = loadValid(s)
		return err
	})
	return snapshot, err
}

func loadValid(s *store.Store) (Snapshot, error) {
	snapshot, report := load(s, false)
	if !report.Valid {
		first := report.Errors[0]
		return Snapshot{}, Failure(first.Code, first.Message, map[string]any{"errors": report.Errors})
	}
	return snapshot, nil
}

func load(s *store.Store, configOnly bool) (Snapshot, Report) {
	report := newReport()
	snapshot := Snapshot{files: make(map[string]ticket.File)}
	data, err := s.Read(store.Config)
	if err == nil {
		snapshot.Config, err = config.Parse(data)
	}
	if err != nil {
		report.add("CONFIG_INVALID", err.Error(), ".tickets/config.yaml", "")
	}
	entries, entriesErr := s.Entries(store.Issues)
	if entriesErr != nil {
		report.add("PROJECT_INVALID", entriesErr.Error(), ".tickets/issues", "")
	}
	readIssues(s, entries, &snapshot, &report, err == nil)
	if configOnly {
		if err == nil {
			checkFrozenPrefix(s, snapshot.Config.Project.Prefix, &report)
		}
		return snapshot, report
	}
	if err == nil {
		readSequence(s, &snapshot, &report)
	}
	validateGraph(snapshot, &report)
	if entries, err := s.Entries("."); err == nil {
		for _, entry := range entries {
			if store.IsTemporary(entry.Name()) {
				report.orphan(filepath.Join(store.Directory, entry.Name()))
			}
		}
	}
	return snapshot, report
}

func checkFrozenPrefix(s *store.Store, prefix string, report *Report) {
	data, err := s.Read(store.Sequence)
	if err != nil {
		return
	}
	frozen, _, ok := strings.Cut(string(data), " ")
	if !ok || frozen == prefix {
		return
	}
	normalized, err := config.NormalizePrefix(frozen)
	if err != nil || normalized != frozen {
		return
	}
	if _, err := parseSequence(string(data), frozen); err == nil {
		report.add("CONFIG_INVALID", fmt.Sprintf("project prefix %q differs from allocated prefix %q", prefix, frozen),
			".tickets/config.yaml", "")
	}
}

func readIssues(s *store.Store, entries []fs.DirEntry, snapshot *Snapshot, report *Report, hasConfig bool) {
	seen := make(map[string]string)
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(store.Issues, name)
		diagnosticPath := filepath.Join(store.Directory, path)
		if store.IsTemporary(name) {
			report.orphan(diagnosticPath)
			continue
		}
		if name == ".gitkeep" && entry.Type().IsRegular() {
			continue
		}
		if !strings.EqualFold(filepath.Ext(name), ".md") {
			report.Warnings = append(report.Warnings, Diagnostic{
				Code: "UNEXPECTED_ENTRY", Message: "entry is outside the ticket filename convention", Path: filepath.ToSlash(diagnosticPath),
			})
			continue
		}
		data, err := s.Read(path)
		var file ticket.File
		if err == nil {
			file, err = ticket.Parse(data)
		}
		if err != nil {
			report.add("TICKET_INVALID", err.Error(), diagnosticPath, "")
			continue
		}
		identity := strings.ToUpper(file.ID)
		if previous, duplicate := seen[identity]; duplicate {
			report.add("DUPLICATE_ID", fmt.Sprintf("ticket ID %s also appears in %s", identity, previous), diagnosticPath, "")
		} else {
			seen[identity] = name
		}
		if !hasConfig {
			continue
		}
		id, err := ticket.ParseID(file.ID, snapshot.Config.Project.Prefix)
		if err != nil || id.String() != file.ID || name != file.ID+".md" {
			report.add("TICKET_INVALID", fmt.Sprintf("filename %q and metadata ID %q must match the canonical ticket ID", name, file.ID), diagnosticPath, "")
			continue
		}
		if err := validateTicket(snapshot.Config, file.Metadata); err != nil {
			report.add("TICKET_INVALID", err.Error(), diagnosticPath, file.ID)
		}
		snapshot.ids = append(snapshot.ids, id)
		snapshot.files[file.ID] = file
	}
	slices.SortFunc(snapshot.ids, func(a, b ticket.ID) int {
		switch {
		case a.Number < b.Number:
			return -1
		case a.Number > b.Number:
			return 1
		default:
			return 0
		}
	})
}

func validateTicket(cfg config.Config, metadata ticket.Metadata) error {
	if err := metadata.Validate(); err != nil {
		return err
	}
	t, ok := cfg.Type(metadata.Type)
	if !ok {
		return fmt.Errorf("unknown ticket type %q", metadata.Type)
	}
	if _, ok := cfg.Priority(metadata.Priority); !ok {
		return fmt.Errorf("unknown priority %q", metadata.Priority)
	}
	if !cfg.Workflows[t.Workflow].Contains(metadata.Status) {
		return fmt.Errorf("status %q is outside workflow %q", metadata.Status, t.Workflow)
	}
	return nil
}

func readSequence(s *store.Store, snapshot *Snapshot, report *Report) {
	data, err := s.Read(store.Sequence)
	if err == nil {
		snapshot.sequence, err = parseSequence(string(data), snapshot.Config.Project.Prefix)
	}
	if err == nil && len(snapshot.ids) > 0 && snapshot.sequence < snapshot.ids[len(snapshot.ids)-1].Number {
		err = errors.New("sequence is behind the highest ticket ID")
	}
	if err != nil {
		report.add("SEQUENCE_INVALID", err.Error(), ".tickets/sequence", "")
	}
}

func parseSequence(data, prefix string) (uint64, error) {
	line := strings.TrimSuffix(strings.TrimSuffix(data, "\n"), "\r")
	if line == "0" {
		return 0, nil
	}
	frozen, digits, ok := strings.Cut(line, " ")
	number, err := ticket.ParseNumber(digits)
	if !ok || err != nil || number == 0 {
		return 0, errors.New("expected 0 or a frozen prefix and a positive sequence")
	}
	if frozen != prefix {
		return 0, fmt.Errorf("project prefix %q differs from allocated prefix %q", prefix, frozen)
	}
	return number, nil
}

func validateGraph(snapshot Snapshot, report *Report) {
	for _, id := range snapshot.ids {
		file := snapshot.files[id.String()]
		seen := make(map[string]bool)
		for _, dependency := range file.DependsOn {
			_, exists := snapshot.files[dependency]
			if !exists || dependency == file.ID || seen[dependency] {
				report.add("DEPENDENCY_INVALID", fmt.Sprintf("invalid dependency %q for %s", dependency, file.ID), "", file.ID)
			}
			seen[dependency] = true
		}
	}
	state := make(map[string]uint8, len(snapshot.files))
	var visit func(string)
	visit = func(id string) {
		switch state[id] {
		case 1:
			report.add("DEPENDENCY_CYCLE", "dependency cycle reaches "+id, "", id)
			return
		case 2:
			return
		}
		state[id] = 1
		for _, next := range snapshot.files[id].DependsOn {
			if _, exists := snapshot.files[next]; exists && next != id {
				visit(next)
			}
		}
		state[id] = 2
	}
	for _, id := range snapshot.ids {
		visit(id.String())
	}
}
