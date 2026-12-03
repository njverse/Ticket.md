// Package config defines the project configuration and workflow rules.
package config

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	Pending   = "pending"
	Active    = "active"
	Completed = "completed"
	Cancelled = "cancelled"
)

//go:embed default.yaml
var defaultYAML []byte

var identifier = regexp.MustCompile("^[a-z][a-z0-9_]*$")
var prefixPattern = regexp.MustCompile("^[A-Za-z]{2,8}$")

type Project struct {
	Name   string `yaml:"name" json:"name"`
	Prefix string `yaml:"prefix" json:"prefix"`
}

type Defaults struct {
	Type     string `yaml:"type" json:"type"`
	Priority string `yaml:"priority" json:"priority"`
}

type Priority struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name" json:"name"`
	Rank int    `yaml:"rank" json:"rank"`
}

type Type struct {
	ID       string `yaml:"id" json:"id"`
	Name     string `yaml:"name" json:"name"`
	Workflow string `yaml:"workflow" json:"workflow"`
}

type Status struct {
	ID       string `yaml:"id" json:"id"`
	Name     string `yaml:"name" json:"name"`
	Category string `yaml:"category" json:"category"`
}

type Workflow struct {
	Initial     string              `yaml:"initial" json:"initial"`
	Transitions map[string][]string `yaml:"transitions" json:"transitions"`
}

type Config struct {
	Version    int                 `yaml:"schema_version" json:"schema_version"`
	Project    Project             `yaml:"project" json:"project"`
	Defaults   Defaults            `yaml:"defaults" json:"defaults"`
	Priorities []Priority          `yaml:"priorities" json:"priorities"`
	Types      []Type              `yaml:"types" json:"types"`
	Statuses   []Status            `yaml:"statuses" json:"statuses"`
	Workflows  map[string]Workflow `yaml:"workflows" json:"workflows"`
}

func NormalizePrefix(value string) (string, error) {
	if !prefixPattern.MatchString(value) {
		return "", errors.New("project prefix must contain 2–8 ASCII letters")
	}
	return strings.ToUpper(value), nil
}

func ValidCategory(value string) bool {
	return slices.Contains([]string{Pending, Active, Completed, Cancelled}, value)
}

func Parse(data []byte) (Config, error) {
	var cfg Config
	var syntax yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&syntax); err != nil {
		return cfg, fmt.Errorf("decode YAML: %w", err)
	}
	if err := decoder.Decode(&yaml.Node{}); !errors.Is(err, io.EOF) {
		return cfg, errors.New("expected a single YAML document")
	}
	if err := validateYAML(&syntax); err != nil {
		return cfg, err
	}
	if err := validateScalarTypes(syntax.Content[0]); err != nil {
		return cfg, err
	}

	decoder = yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("decode configuration: %w", err)
	}
	prefix, err := NormalizePrefix(cfg.Project.Prefix)
	if err != nil {
		return cfg, err
	}
	cfg.Project.Prefix = prefix
	return cfg, cfg.validate()
}

func validateScalarTypes(root *yaml.Node) error {
	if root.Kind != yaml.MappingNode {
		return errors.New("configuration must be a YAML mapping")
	}
	if err := requireTag(root, "!!int", "schema_version"); err != nil {
		return err
	}
	if err := requireTag(field(root, "project"), "!!str", "name", "prefix"); err != nil {
		return err
	}
	if err := requireTag(field(root, "defaults"), "!!str", "type", "priority"); err != nil {
		return err
	}
	for _, name := range []string{"types", "statuses", "priorities"} {
		list := field(root, name)
		if list == nil || list.Kind != yaml.SequenceNode {
			continue
		}
		for _, entry := range list.Content {
			if err := requireTag(entry, "!!str", "id", "name", "workflow", "category"); err != nil {
				return err
			}
			if err := requireTag(entry, "!!int", "rank"); err != nil {
				return err
			}
		}
	}
	flows := field(root, "workflows")
	if flows == nil || flows.Kind != yaml.MappingNode {
		return nil
	}
	for i := 1; i < len(flows.Content); i += 2 {
		graph := flows.Content[i]
		if err := requireTag(graph, "!!str", "initial"); err != nil {
			return err
		}
		transitions := field(graph, "transitions")
		if transitions == nil || transitions.Kind != yaml.MappingNode {
			continue
		}
		for j := 1; j < len(transitions.Content); j += 2 {
			targets := transitions.Content[j]
			if targets.Kind != yaml.SequenceNode {
				continue
			}
			for _, target := range targets.Content {
				if target.ShortTag() != "!!str" {
					return fmt.Errorf("transition target at line %d must be a string", target.Line)
				}
			}
		}
	}
	return nil
}

func requireTag(mapping *yaml.Node, tag string, fields ...string) error {
	for _, name := range fields {
		if node := field(mapping, name); node != nil && node.ShortTag() != tag {
			return fmt.Errorf("field %q at line %d must be a YAML %s", name, node.Line, strings.TrimPrefix(tag, "!!"))
		}
	}
	return nil
}

func field(mapping *yaml.Node, name string) *yaml.Node {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == name {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func validateYAML(node *yaml.Node) error {
	if node.Kind == yaml.AliasNode || node.Anchor != "" {
		return fmt.Errorf("YAML anchors and aliases are unsupported at line %d", node.Line)
	}
	if node.Kind == yaml.MappingNode {
		seen := make(map[string]bool)
		for index := 0; index < len(node.Content); index += 2 {
			key := node.Content[index]
			if key.ShortTag() != "!!str" || key.Value == "<<" {
				return fmt.Errorf("expected a string key at line %d", key.Line)
			}
			if seen[key.Value] {
				return fmt.Errorf("duplicate YAML key %q at line %d", key.Value, key.Line)
			}
			seen[key.Value] = true
		}
	}
	for _, child := range node.Content {
		if err := validateYAML(child); err != nil {
			return err
		}
	}
	return nil
}

func Starter(name, prefix string) ([]byte, error) {
	normalized, err := NormalizePrefix(prefix)
	if err != nil {
		return nil, err
	}
	data := bytes.Replace(defaultYAML, []byte("{name: Ticket.md, prefix: TKT}"),
		[]byte(fmt.Sprintf("{name: %q, prefix: %s}", name, normalized)), 1)
	_, err = Parse(data)
	return data, err
}

func (c Config) Type(id string) (Type, bool) {
	for _, item := range c.Types {
		if item.ID == id {
			return item, true
		}
	}
	return Type{}, false
}

func (c Config) Status(id string) (Status, bool) {
	for _, item := range c.Statuses {
		if item.ID == id {
			return item, true
		}
	}
	return Status{}, false
}

func (c Config) Priority(id string) (Priority, bool) {
	for _, item := range c.Priorities {
		if item.ID == id {
			return item, true
		}
	}
	return Priority{}, false
}

func (w Workflow) Contains(status string) bool {
	if status == w.Initial {
		return true
	}
	if _, found := w.Transitions[status]; found {
		return true
	}
	for _, targets := range w.Transitions {
		if slices.Contains(targets, status) {
			return true
		}
	}
	return false
}

func (w Workflow) Allowed(status string) []string {
	return append([]string{}, w.Transitions[status]...)
}

func (w Workflow) Allows(from, to string) bool {
	return (from == to && w.Contains(from)) || slices.Contains(w.Transitions[from], to)
}

func (c Config) validate() error {
	if c.Version != 1 {
		return fmt.Errorf("unsupported schema_version %d (expected 1)", c.Version)
	}
	if strings.TrimSpace(c.Project.Name) == "" {
		return errors.New("project.name is required")
	}
	ranks := make(map[int]bool)
	priorities := make(map[string]bool)
	for _, item := range c.Priorities {
		if err := checkDefinition("priority", item.ID, item.Name, priorities); err != nil {
			return err
		}
		if item.Rank <= 0 || ranks[item.Rank] {
			return fmt.Errorf("priority %q needs a positive, unique rank", item.ID)
		}
		ranks[item.Rank] = true
	}
	statuses := make(map[string]bool)
	for _, item := range c.Statuses {
		if err := checkDefinition("status", item.ID, item.Name, statuses); err != nil {
			return err
		}
		if !ValidCategory(item.Category) {
			return fmt.Errorf("status %q has unknown category %q", item.ID, item.Category)
		}
	}
	for _, id := range sortedKeys(c.Workflows) {
		if !identifier.MatchString(id) {
			return fmt.Errorf("invalid workflow ID %q", id)
		}
		if err := c.Workflows[id].validate(id, statuses); err != nil {
			return err
		}
	}
	types := make(map[string]bool)
	for _, item := range c.Types {
		if err := checkDefinition("type", item.ID, item.Name, types); err != nil {
			return err
		}
		if _, ok := c.Workflows[item.Workflow]; !ok {
			return fmt.Errorf("type %q references unknown workflow %q", item.ID, item.Workflow)
		}
	}
	if !types[c.Defaults.Type] {
		return fmt.Errorf("unknown default type %q", c.Defaults.Type)
	}
	if !priorities[c.Defaults.Priority] {
		return fmt.Errorf("unknown default priority %q", c.Defaults.Priority)
	}
	return nil
}

func checkDefinition(kind, id, name string, seen map[string]bool) error {
	if !identifier.MatchString(id) || strings.TrimSpace(name) == "" {
		return fmt.Errorf("%s %q needs a valid ID and a nonempty name", kind, id)
	}
	if seen[id] {
		return fmt.Errorf("duplicate %s ID %q", kind, id)
	}
	seen[id] = true
	return nil
}

func (w Workflow) validate(id string, statuses map[string]bool) error {
	if !statuses[w.Initial] {
		return fmt.Errorf("workflow %q has unknown initial status %q", id, w.Initial)
	}
	if w.Transitions == nil {
		return fmt.Errorf("workflow %q needs a transitions mapping", id)
	}
	members := map[string]bool{w.Initial: true}
	for _, from := range sortedKeys(w.Transitions) {
		if !statuses[from] {
			return fmt.Errorf("workflow %q references unknown status %q", id, from)
		}
		if w.Transitions[from] == nil {
			return fmt.Errorf("workflow %q needs a transition list for %q (use [] for terminal)", id, from)
		}
		members[from] = true
		targets := make(map[string]bool)
		for _, to := range w.Transitions[from] {
			if !statuses[to] || targets[to] {
				return fmt.Errorf("workflow %q has an unknown or repeated transition %q → %q", id, from, to)
			}
			targets[to], members[to] = true, true
		}
	}
	seen := map[string]bool{w.Initial: true}
	queue := []string{w.Initial}
	for len(queue) > 0 {
		from := queue[0]
		queue = queue[1:]
		for _, to := range w.Transitions[from] {
			if !seen[to] {
				seen[to] = true
				queue = append(queue, to)
			}
		}
	}
	for _, status := range sortedKeys(members) {
		if !seen[status] {
			return fmt.Errorf("workflow %q has unreachable status %q", id, status)
		}
	}
	return nil
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
