package project

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/njverse/Ticket.md/internal/config"
	"github.com/njverse/Ticket.md/internal/store"
	"github.com/njverse/Ticket.md/internal/ticket"
)

type CreateInput struct {
	Title, Type, Priority, Description string
	Labels                             []string
}

func (p Project) Create(ctx context.Context, input CreateInput) (Detail, error) {
	if !ticket.ValidTitle(input.Title) {
		return Detail{}, Failure("INVALID_ARGUMENT", "title must be nonempty and on a single line without control characters", nil)
	}
	if !ticket.ValidText(input.Description) {
		return Detail{}, Failure("INVALID_ARGUMENT", "description must be UTF-8 text without NUL bytes", nil)
	}
	labels, err := ticket.UniqueLabels(input.Labels)
	if err != nil {
		return Detail{}, Failure("INVALID_ARGUMENT", err.Error(), nil)
	}
	var result Detail
	err = p.withStore(ctx, true, func(s *store.Store) error {
		snapshot, err := loadValid(s)
		if err != nil {
			return err
		}
		cfg := snapshot.Config
		if input.Type == "" {
			input.Type = cfg.Defaults.Type
		}
		if input.Priority == "" {
			input.Priority = cfg.Defaults.Priority
		}
		t, ok := cfg.Type(input.Type)
		if !ok {
			return Failure("INVALID_ARGUMENT", fmt.Sprintf("unknown ticket type %q", input.Type), nil)
		}
		if snapshot.sequence == math.MaxUint64 {
			return Failure("SEQUENCE_EXHAUSTED", "ticket sequence is exhausted", nil)
		}
		id := ticket.ID{Prefix: cfg.Project.Prefix, Number: snapshot.sequence + 1}
		now := time.Now().UTC().Format(time.RFC3339Nano)
		file := ticket.File{
			Metadata: ticket.Metadata{
				ID: id.String(), Title: input.Title, Type: t.ID,
				Status: cfg.Workflows[t.Workflow].Initial, Priority: input.Priority,
				Labels: labels, DependsOn: []string{}, CreatedAt: now, UpdatedAt: now,
			},
			Body: ticket.NewBody(input.Description),
		}
		if err := validateTicket(cfg, file.Metadata); err != nil {
			return Failure("INVALID_ARGUMENT", err.Error(), nil)
		}
		data, err := file.Encode()
		if err != nil {
			return err
		}
		if len(data) > store.MaxFile {
			return Failure("INVALID_ARGUMENT", "ticket exceeds the maximum file size", nil)
		}
		sequence := fmt.Appendf(nil, "%s %d\n", id.Prefix, id.Number)
		if err := s.Publish(store.Sequence, sequence, true); err != nil {
			return err
		}
		if err := s.Publish(ticketPath(id.String()), data, false); err != nil {
			return Failure("IO_ERROR", "allocated "+id.String()+"; check whether ticket publication succeeded: "+err.Error(),
				map[string]any{"ticket_id": id.String()})
		}
		result = snapshot.detail(file, data)
		return nil
	})
	return result, err
}

type UpdateInput struct {
	Title, Type, Status, Priority *string
	AddLabels, RemoveLabels       []string
}

func (p Project) Update(ctx context.Context, id string, input UpdateInput) (Detail, error) {
	if input.Title == nil && input.Type == nil && input.Status == nil && input.Priority == nil &&
		len(input.AddLabels) == 0 && len(input.RemoveLabels) == 0 {
		return Detail{}, Failure("INVALID_ARGUMENT", "provide at least one update flag", nil)
	}
	return p.change(ctx, id, func(snapshot Snapshot, file *ticket.File) error {
		if err := applyType(snapshot, file, input.Type, input.Status); err != nil {
			return err
		}
		if input.Title != nil {
			file.Title = *input.Title
		}
		if input.Priority != nil {
			file.Priority = *input.Priority
		}
		add, err := ticket.UniqueLabels(input.AddLabels)
		if err != nil {
			return Failure("INVALID_ARGUMENT", err.Error(), nil)
		}
		remove, err := ticket.UniqueLabels(input.RemoveLabels)
		if err != nil {
			return Failure("INVALID_ARGUMENT", err.Error(), nil)
		}
		for _, label := range add {
			if slices.Contains(remove, label) {
				return Failure("INVALID_ARGUMENT", "cannot add and remove the same label", nil)
			}
		}
		labels := append([]string{}, file.Labels...)
		labels = slices.DeleteFunc(labels, func(label string) bool { return slices.Contains(remove, label) })
		for _, label := range add {
			if !slices.Contains(labels, label) {
				labels = append(labels, label)
			}
		}
		file.Labels = labels
		return nil
	})
}

func applyType(snapshot Snapshot, file *ticket.File, newType, newStatus *string) error {
	if newType == nil || *newType == file.Type {
		if newStatus != nil {
			return Failure("INVALID_ARGUMENT", "--status requires a change to a different ticket type; use ticket move for status changes", nil)
		}
		return nil
	}
	destination, exists := snapshot.Config.Type(*newType)
	if !exists {
		return Failure("INVALID_ARGUMENT", fmt.Sprintf("unknown ticket type %q", *newType), nil)
	}
	previous, _ := snapshot.Config.Type(file.Type)
	status := file.Status
	workflow := snapshot.Config.Workflows[destination.Workflow]
	if newStatus != nil {
		status = *newStatus
	}
	if !workflow.Contains(status) {
		return Failure("INCOMPATIBLE_STATUS", fmt.Sprintf("status %q is outside destination workflow %q; supply --status with a member of that workflow", status, destination.Workflow),
			map[string]any{"ticket_id": file.ID, "workflow": destination.Workflow, "current_status": file.Status, "requested_status": status})
	}
	if previous.Workflow == destination.Workflow && !workflow.Allows(file.Status, status) {
		return transitionError(snapshot.transitions(*file), status)
	}
	file.Type, file.Status = destination.ID, status
	return nil
}

func (p Project) Move(ctx context.Context, id, status string) (Detail, error) {
	return p.change(ctx, id, func(snapshot Snapshot, file *ticket.File) error {
		transitions := snapshot.transitions(*file)
		if !snapshot.Config.Workflows[transitions.Workflow].Allows(file.Status, status) {
			return transitionError(transitions, status)
		}
		file.Status = status
		return nil
	})
}

func transitionError(transitions Transitions, status string) error {
	message := fmt.Sprintf("cannot move %s from %s to %s in workflow %s (allowed: %s)",
		transitions.TicketID, transitions.CurrentStatus, status, transitions.Workflow,
		strings.Join(transitions.AllowedTransitions, ", "))
	return Failure("INVALID_TRANSITION", message, map[string]any{
		"ticket_id": transitions.TicketID, "workflow": transitions.Workflow,
		"current_status": transitions.CurrentStatus, "requested_status": status,
		"allowed_transitions": transitions.AllowedTransitions,
	})
}

func (p Project) Content(ctx context.Context, id, section, text string, appendText bool) (Detail, error) {
	if !slices.Contains(ticket.SectionNames(), section) || !ticket.ValidText(text) {
		return Detail{}, Failure("INVALID_ARGUMENT", "provide a known section and UTF-8 text without NUL bytes", nil)
	}
	return p.change(ctx, id, func(_ Snapshot, file *ticket.File) error {
		body, err := ticket.UpdateSection(file.Body, section, text, appendText)
		if errors.Is(err, ticket.ErrAmbiguousSection) {
			return Failure("CONTENT_CONFLICT", err.Error(), map[string]any{"ticket_id": file.ID, "section": section})
		}
		if err != nil {
			return err
		}
		file.Body = body
		return nil
	})
}

func (p Project) ChangeDependency(ctx context.Context, id, other string, add bool) (Detail, error) {
	return p.change(ctx, id, func(snapshot Snapshot, file *ticket.File) error {
		target, err := snapshot.lookup(other)
		if err != nil {
			return err
		}
		if add {
			if slices.Contains(file.DependsOn, target.ID) {
				return nil
			}
			if target.ID == file.ID {
				return Failure("DEPENDENCY_INVALID", "a ticket cannot depend on itself", map[string]any{"ticket_id": file.ID})
			}
			if snapshot.reaches(target.ID, file.ID) {
				return Failure("DEPENDENCY_CYCLE", fmt.Sprintf("adding %s as a dependency of %s would create a cycle", target.ID, file.ID),
					map[string]any{"ticket_id": file.ID, "dependency_id": target.ID})
			}
			file.DependsOn = append(slices.Clone(file.DependsOn), target.ID)
		} else {
			file.DependsOn = slices.DeleteFunc(slices.Clone(file.DependsOn), func(value string) bool { return value == target.ID })
		}
		return nil
	})
}

func (s Snapshot) reaches(start, target string) bool {
	seen := make(map[string]bool)
	pending := []string{start}
	for len(pending) > 0 {
		id := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if id == target {
			return true
		}
		if !seen[id] {
			seen[id] = true
			pending = append(pending, s.files[id].DependsOn...)
		}
	}
	return false
}

func (p Project) change(ctx context.Context, id string, apply func(Snapshot, *ticket.File) error) (Detail, error) {
	var detail Detail
	err := p.withStore(ctx, true, func(s *store.Store) error {
		snapshot, err := loadValid(s)
		if err != nil {
			return err
		}
		file, err := snapshot.lookup(id)
		if err != nil {
			return err
		}
		original := file
		if err := apply(snapshot, &file); err != nil {
			return err
		}
		if original.Body == file.Body && reflect.DeepEqual(original.Metadata, file.Metadata) {
			detail = snapshot.detail(original, original.OriginalBytes())
			return nil
		}
		file.UpdatedAt = updatedTime(original.UpdatedAt)
		if err := validateTicket(snapshot.Config, file.Metadata); err != nil {
			return Failure("INVALID_ARGUMENT", err.Error(), nil)
		}
		data, err := file.Encode()
		if err != nil {
			return err
		}
		if err := s.Publish(ticketPath(file.ID), data, true); err != nil {
			return err
		}
		detail = snapshot.detail(file, data)
		return nil
	})
	return detail, err
}

func ticketPath(id string) string { return filepath.Join(store.Issues, id+".md") }

func updatedTime(previous string) string {
	last, _ := ticket.ParseTimestamp(previous)
	now := time.Now().UTC()
	if !now.After(last) {
		now = last.Add(time.Nanosecond)
	}
	return now.Format(time.RFC3339Nano)
}

func (p Project) ReplaceBody(ctx context.Context, id string, before []byte, body string) (Detail, error) {
	if !ticket.ValidText(body) {
		return Detail{}, Failure("INVALID_ARGUMENT", "ticket body must be UTF-8 text without NUL bytes", nil)
	}
	return p.change(ctx, id, func(_ Snapshot, file *ticket.File) error {
		if !bytes.Equal(file.OriginalBytes(), before) {
			return Failure("EDIT_CONFLICT", "ticket changed while the editor was open", map[string]any{"ticket_id": file.ID})
		}
		file.Body = body
		return nil
	})
}

func (p Project) ConfigBytes(ctx context.Context) ([]byte, error) {
	var data []byte
	err := p.withStore(ctx, false, func(s *store.Store) error {
		var err error
		data, err = s.Read(store.Config)
		return err
	})
	return data, err
}

func (p Project) ReplaceConfig(ctx context.Context, before, after []byte) (config.Config, error) {
	cfg, err := config.Parse(after)
	if err != nil {
		return config.Config{}, Failure("CONFIG_INVALID", err.Error(), nil)
	}
	err = p.withStore(ctx, true, func(s *store.Store) error {
		current, err := s.Read(store.Config)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, before) {
			return Failure("EDIT_CONFLICT", "configuration changed while the editor was open", nil)
		}
		snapshot, err := loadValid(s)
		if err != nil {
			return err
		}
		if cfg.Project.Prefix != snapshot.Config.Project.Prefix && snapshot.sequence > 0 {
			return Failure("CONFIG_INVALID", "project prefix is frozen by ticket allocation", nil)
		}
		for _, id := range snapshot.ids {
			t := snapshot.files[id.String()]
			if err := validateTicket(cfg, t.Metadata); err != nil {
				return Failure("CONFIG_INVALID", t.ID+": "+err.Error(), map[string]any{"ticket_id": t.ID})
			}
			previous, _ := snapshot.Config.Type(t.Type)
			replacement, _ := cfg.Type(t.Type)
			if previous.Workflow != replacement.Workflow {
				return Failure("CONFIG_INVALID", fmt.Sprintf("cannot remap workflow for in-use type %q", t.Type), map[string]any{"ticket_id": t.ID})
			}
		}
		if bytes.Equal(before, after) {
			return nil
		}
		return s.Publish(store.Config, after, true)
	})
	return cfg, err
}
