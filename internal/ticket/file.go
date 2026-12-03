// Package ticket handles ticket identity, file encoding, and Markdown content.
package ticket

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

type Metadata struct {
	ID        string   `yaml:"id" json:"id"`
	Title     string   `yaml:"title" json:"title"`
	Type      string   `yaml:"type" json:"type"`
	Status    string   `yaml:"status" json:"status"`
	Priority  string   `yaml:"priority" json:"priority"`
	Labels    []string `yaml:"labels,omitempty" json:"labels"`
	DependsOn []string `yaml:"depends_on,omitempty" json:"depends_on"`
	CreatedAt string   `yaml:"created_at" json:"created_at"`
	UpdatedAt string   `yaml:"updated_at" json:"updated_at"`
}

type File struct {
	Metadata
	Body string `json:"body"`

	header []byte
	fields *yaml.Node
	eol    string
}

func Parse(data []byte) (File, error) {
	if !ValidText(string(data)) {
		return File{}, errors.New("ticket must contain valid UTF-8 text without NUL bytes")
	}
	first, remaining, ok := bytes.Cut(data, []byte("\n"))
	if !ok || string(bytes.TrimSuffix(first, []byte("\r"))) != "---" {
		return File{}, errors.New("ticket must start with a --- frontmatter delimiter")
	}
	headerEnd := len(first) + 1
	frontmatterStart := headerEnd
	for len(remaining) > 0 {
		line, rest, newline := bytes.Cut(remaining, []byte("\n"))
		if string(bytes.TrimSuffix(line, []byte("\r"))) == "---" {
			end := headerEnd + len(line)
			if newline {
				end++
			}
			file := File{Body: string(rest), header: bytes.Clone(data[:end]), eol: "\n"}
			if bytes.HasSuffix(first, []byte("\r")) {
				file.eol = "\r\n"
			}
			if err := file.decodeMetadata(data[frontmatterStart:headerEnd]); err != nil {
				return File{}, err
			}
			return file, nil
		}
		if !newline {
			break
		}
		headerEnd += len(line) + 1
		remaining = rest
	}
	return File{}, errors.New("ticket is missing its closing frontmatter delimiter")
}

func (f *File) decodeMetadata(data []byte) error {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := decoder.Decode(&doc); err != nil {
		return fmt.Errorf("decode ticket frontmatter: %w", err)
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return errors.New("ticket frontmatter must be a YAML mapping")
	}
	mapping := doc.Content[0]
	if err := validateMapping(mapping); err != nil {
		return err
	}
	known := make(map[string]*yaml.Node)
	for i := 0; i < len(mapping.Content); i += 2 {
		key, value := mapping.Content[i], mapping.Content[i+1]
		if key.ShortTag() != "!!str" {
			return errors.New("ticket frontmatter keys must be strings")
		}
		known[key.Value] = value
	}
	for _, field := range []struct {
		name   string
		target *string
	}{
		{"id", &f.ID}, {"title", &f.Title}, {"type", &f.Type}, {"status", &f.Status},
		{"priority", &f.Priority}, {"created_at", &f.CreatedAt}, {"updated_at", &f.UpdatedAt},
	} {
		node := known[field.name]
		if node == nil || node.Kind != yaml.ScalarNode ||
			(node.ShortTag() != "!!str" && !(strings.HasSuffix(field.name, "_at") && node.ShortTag() == "!!timestamp")) {
			return fmt.Errorf("ticket field %q must be a string", field.name)
		}
		*field.target = node.Value
	}
	f.Labels, f.DependsOn = []string{}, []string{}
	for _, pair := range []struct {
		name   string
		target *[]string
	}{{"labels", &f.Labels}, {"depends_on", &f.DependsOn}} {
		node := known[pair.name]
		if node == nil {
			continue
		}
		if node.Kind != yaml.SequenceNode {
			return fmt.Errorf("ticket field %q must be a list of strings", pair.name)
		}
		for _, child := range node.Content {
			if child.Kind != yaml.ScalarNode || child.ShortTag() != "!!str" {
				return fmt.Errorf("ticket field %q must contain only strings", pair.name)
			}
			*pair.target = append(*pair.target, child.Value)
		}
	}
	f.fields = mapping
	return nil
}

func validateMapping(node *yaml.Node) error {
	if node.Kind == yaml.AliasNode || node.Anchor != "" {
		return fmt.Errorf("unsupported YAML anchor or alias at frontmatter line %d", node.Line)
	}
	if node.Kind == yaml.MappingNode {
		keys := make(map[string]bool)
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind != yaml.ScalarNode || key.ShortTag() == "!!merge" {
				return fmt.Errorf("unsupported YAML mapping key at frontmatter line %d", key.Line)
			}
			identity := key.ShortTag() + "\x00" + key.Value
			if keys[identity] {
				return fmt.Errorf("duplicate YAML key %q at frontmatter line %d", key.Value, key.Line)
			}
			keys[identity] = true
		}
	}
	for _, child := range node.Content {
		if err := validateMapping(child); err != nil {
			return err
		}
	}
	return nil
}

func (f File) OriginalBytes() []byte {
	if len(f.header) == 0 {
		return nil
	}
	return append(bytes.Clone(f.header), f.Body...)
}

func (f File) Encode() ([]byte, error) {
	var generated yaml.Node
	if err := generated.Encode(f.Metadata); err != nil {
		return nil, err
	}
	mapping := &generated
	if f.fields != nil {
		mapping = mergeFields(f.fields, &generated)
	}
	var result bytes.Buffer
	result.WriteString("---\n")
	encoder := yaml.NewEncoder(&result)
	encoder.SetIndent(2)
	if err := encoder.Encode(mapping); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	result.WriteString("---\n")
	header := result.String()
	if f.eol == "\r\n" {
		header = strings.ReplaceAll(header, "\n", "\r\n")
	}
	return append([]byte(header), f.Body...), nil
}

func mergeFields(original, generated *yaml.Node) *yaml.Node {
	newFields := make(map[string]*yaml.Node)
	for i := 0; i < len(generated.Content); i += 2 {
		newFields[generated.Content[i].Value] = generated.Content[i+1]
	}
	remaining := maps.Clone(newFields)
	merged := *original
	merged.Content = nil
	for i := 0; i < len(original.Content); i += 2 {
		key, value := original.Content[i], original.Content[i+1]
		if replacement, known := newFields[key.Value]; known {
			if !sameField(value, replacement) {
				updated := *replacement
				updated.HeadComment, updated.LineComment, updated.FootComment =
					value.HeadComment, value.LineComment, value.FootComment
				value = &updated
			}
			delete(remaining, key.Value)
		} else if key.Value == "labels" || key.Value == "depends_on" {
			continue
		}
		merged.Content = append(merged.Content, key, value)
	}
	for i := 0; i < len(generated.Content); i += 2 {
		key, value := generated.Content[i], generated.Content[i+1]
		if _, missing := remaining[key.Value]; missing {
			merged.Content = append(merged.Content, key, value)
		}
	}
	return &merged
}

func sameField(old, replacement *yaml.Node) bool {
	if old.Kind != replacement.Kind || old.Value != replacement.Value || len(old.Content) != len(replacement.Content) {
		return false
	}
	for i, item := range old.Content {
		if item.Value != replacement.Content[i].Value {
			return false
		}
	}
	return true
}

func (m Metadata) Validate() error {
	if !ValidTitle(m.Title) {
		return errors.New("title must be nonempty and on a single line without control characters")
	}
	created, err := ParseTimestamp(m.CreatedAt)
	if err != nil {
		return fmt.Errorf("created_at: %w", err)
	}
	updated, err := ParseTimestamp(m.UpdatedAt)
	if err != nil {
		return fmt.Errorf("updated_at: %w", err)
	}
	if updated.Before(created) {
		return errors.New("updated_at must be on or after created_at")
	}
	seen := make(map[string]bool)
	for _, label := range m.Labels {
		if !ValidLabel(label) {
			return fmt.Errorf("invalid label %q", label)
		}
		if seen[label] {
			return fmt.Errorf("duplicate label %q", label)
		}
		seen[label] = true
	}
	return nil
}

func ParseTimestamp(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || !strings.HasSuffix(value, "Z") {
		return time.Time{}, errors.New("expected a UTC RFC 3339 timestamp ending in Z")
	}
	return parsed, nil
}

func ValidText(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

func ValidTitle(value string) bool {
	return ValidText(value) && strings.TrimSpace(value) != "" && !strings.ContainsFunc(value, unicode.IsControl)
}

func ValidLabel(value string) bool {
	return ValidTitle(value) && value == strings.TrimSpace(value)
}

func UniqueLabels(values []string) ([]string, error) {
	result := []string{}
	for _, value := range values {
		if !ValidLabel(value) {
			return nil, fmt.Errorf("invalid label %q", value)
		}
		if !slices.Contains(result, value) {
			result = append(result, value)
		}
	}
	return result, nil
}
