package project

import (
	"fmt"
	"slices"
	"strings"

	"github.com/njverse/Ticket.md/internal/config"
	"github.com/njverse/Ticket.md/internal/ticket"
)

type Summary struct {
	ticket.Metadata
	Workflow string `json:"workflow"`
	Category string `json:"category"`
	Blocked  bool   `json:"blocked"`
	Ready    bool   `json:"ready"`
}

type Detail struct {
	Summary
	Body     string `json:"body"`
	Markdown string `json:"-"`
}

type Filters struct {
	Type, Status, Category, Priority, Label string
	Ready, Blocked                          bool
}

type Transitions struct {
	TicketID           string   `json:"ticket_id"`
	Workflow           string   `json:"workflow"`
	CurrentStatus      string   `json:"current_status"`
	AllowedTransitions []string `json:"allowed_transitions"`
}

type Dependency struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Category string `json:"category"`
	Resolved bool   `json:"resolved"`
}

type Dependencies struct {
	TicketID     string       `json:"ticket_id"`
	Dependencies []Dependency `json:"dependencies"`
}

func (s Snapshot) lookup(input string) (ticket.File, error) {
	id, err := s.resolveID(input)
	if err != nil {
		return ticket.File{}, err
	}
	file, found := s.files[id.String()]
	if !found {
		return ticket.File{}, Failure("TICKET_NOT_FOUND", "ticket "+id.String()+" does not exist", map[string]any{"ticket_id": id.String()})
	}
	return file, nil
}

func (s Snapshot) resolveID(input string) (ticket.ID, error) {
	id, err := ticket.ParseID(input, s.Config.Project.Prefix)
	if err != nil {
		return ticket.ID{}, Failure("INVALID_ID", err.Error(), nil)
	}
	return id, nil
}

func (s Snapshot) detail(file ticket.File, raw []byte) Detail {
	return Detail{Summary: s.summary(file), Body: file.Body, Markdown: string(raw)}
}

func (s Snapshot) summary(file ticket.File) Summary {
	t, _ := s.Config.Type(file.Type)
	status, _ := s.Config.Status(file.Status)
	blocked := false
	for _, id := range file.DependsOn {
		dependencyStatus, _ := s.Config.Status(s.files[id].Status)
		if dependencyStatus.Category != config.Completed {
			blocked = true
			break
		}
	}
	ready := false
	if !blocked && status.Category == config.Pending {
		for _, target := range s.Config.Workflows[t.Workflow].Allowed(status.ID) {
			nextStatus, _ := s.Config.Status(target)
			if nextStatus.Category == config.Active {
				ready = true
				break
			}
		}
	}
	return Summary{Metadata: file.Metadata, Workflow: t.Workflow, Category: status.Category, Blocked: blocked, Ready: ready}
}

func (s Snapshot) Show(input string) (Detail, error) {
	file, err := s.lookup(input)
	if err != nil {
		return Detail{}, err
	}
	return s.detail(file, file.OriginalBytes()), nil
}

func (s Snapshot) Transitions(input string) (Transitions, error) {
	file, err := s.lookup(input)
	if err != nil {
		return Transitions{}, err
	}
	return s.transitions(file), nil
}

func (s Snapshot) transitions(file ticket.File) Transitions {
	t, _ := s.Config.Type(file.Type)
	return Transitions{
		TicketID: file.ID, Workflow: t.Workflow, CurrentStatus: file.Status,
		AllowedTransitions: s.Config.Workflows[t.Workflow].Allowed(file.Status),
	}
}

func (s Snapshot) Dependencies(input string) (Dependencies, error) {
	file, err := s.lookup(input)
	if err != nil {
		return Dependencies{}, err
	}
	result := Dependencies{TicketID: file.ID, Dependencies: []Dependency{}}
	for _, id := range file.DependsOn {
		status, _ := s.Config.Status(s.files[id].Status)
		result.Dependencies = append(result.Dependencies, Dependency{
			ID: id, Status: status.ID, Category: status.Category, Resolved: status.Category == config.Completed,
		})
	}
	return result, nil
}

func (s Snapshot) List(filters Filters, query string) ([]Summary, error) {
	if err := filters.validate(s.Config); err != nil {
		return nil, err
	}
	query = strings.ToLower(query)
	result := []Summary{}
	for _, id := range s.ids {
		file := s.files[id.String()]
		summary := s.summary(file)
		if filters.matches(summary) && matchesQuery(file, query) {
			result = append(result, summary)
		}
	}
	return result, nil
}

func (f Filters) validate(cfg config.Config) error {
	if f.Ready && f.Blocked {
		return Failure("INVALID_ARGUMENT", "--ready and --blocked are mutually exclusive", nil)
	}
	_, validType := cfg.Type(f.Type)
	_, validStatus := cfg.Status(f.Status)
	_, validPriority := cfg.Priority(f.Priority)
	for _, value := range []struct {
		field, value string
		valid        bool
	}{
		{"type", f.Type, validType}, {"status", f.Status, validStatus},
		{"priority", f.Priority, validPriority}, {"category", f.Category, config.ValidCategory(f.Category)},
		{"label", f.Label, ticket.ValidLabel(f.Label)},
	} {
		if value.value != "" && !value.valid {
			return Failure("INVALID_ARGUMENT", fmt.Sprintf("invalid %s filter %q", value.field, value.value), nil)
		}
	}
	return nil
}

func (f Filters) matches(summary Summary) bool {
	return (f.Type == "" || f.Type == summary.Type) &&
		(f.Status == "" || f.Status == summary.Status) &&
		(f.Category == "" || f.Category == summary.Category) &&
		(f.Priority == "" || f.Priority == summary.Priority) &&
		(f.Label == "" || slices.Contains(summary.Labels, f.Label)) &&
		(!f.Ready || summary.Ready) && (!f.Blocked || summary.Blocked)
}

func matchesQuery(file ticket.File, query string) bool {
	if query == "" || strings.Contains(strings.ToLower(file.Title), query) ||
		strings.Contains(strings.ToLower(file.Body), query) {
		return true
	}
	for _, label := range file.Labels {
		if strings.Contains(strings.ToLower(label), query) {
			return true
		}
	}
	return false
}

func (s Snapshot) Next() *Detail {
	var chosen *Summary
	for _, id := range s.ids {
		file := s.files[id.String()]
		candidate := s.summary(file)
		if candidate.Ready && (chosen == nil || s.outranks(candidate, *chosen)) {
			chosen = &candidate
		}
	}
	if chosen == nil {
		return nil
	}
	file := s.files[chosen.ID]
	result := s.detail(file, file.OriginalBytes())
	return &result
}

func (s Snapshot) outranks(a, b Summary) bool {
	aPriority, _ := s.Config.Priority(a.Priority)
	bPriority, _ := s.Config.Priority(b.Priority)
	if aPriority.Rank != bPriority.Rank {
		return aPriority.Rank > bPriority.Rank
	}
	aTime, _ := ticket.ParseTimestamp(a.CreatedAt)
	bTime, _ := ticket.ParseTimestamp(b.CreatedAt)
	return aTime.Before(bTime)
}
