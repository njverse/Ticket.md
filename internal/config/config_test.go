package config

import (
	"strings"
	"testing"
)

func TestStarterAndWorkflow(t *testing.T) {
	data, err := Starter("A project with \"quotes\"", "abc")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Project.Name != "A project with \"quotes\"" || cfg.Project.Prefix != "ABC" {
		t.Fatalf("project: %+v", cfg.Project)
	}
	workflow := cfg.Workflows["development"]
	if workflow.Allows("backlog", "in_progress") || !workflow.Allows("todo", "in_progress") ||
		!workflow.Allows("done", "todo") || workflow.Contains("missing") {
		t.Fatalf("incorrect transition rules: %+v", workflow)
	}
}

func TestRejectInvalidConfig(t *testing.T) {
	tests := map[string]string{
		"unknown field":      strings.Replace(string(defaultYAML), "schema_version: 1", "schema_version: 1\nunknown: true", 1),
		"duplicate key":      "schema_version: 1\n" + string(defaultYAML),
		"version":            strings.Replace(string(defaultYAML), "schema_version: 1", "schema_version: 2", 1),
		"fractional version": strings.Replace(string(defaultYAML), "schema_version: 1", "schema_version: 1.5", 1),
		"unreachable":        strings.Replace(string(defaultYAML), "todo: [in_progress, cancelled]", "todo: [cancelled]", 1),
		"unknown category":   strings.Replace(string(defaultYAML), "category: pending", "category: unknown", 1),
		"unknown workflow":   strings.Replace(string(defaultYAML), "workflow: development", "workflow: absent", 1),
		"duplicate rank":     strings.Replace(string(defaultYAML), "rank: 40", "rank: 30", 1),
		"fractional rank":    strings.Replace(string(defaultYAML), "rank: 40", "rank: 40.5", 1),
		"invalid default":    strings.Replace(string(defaultYAML), "defaults: {type: task", "defaults: {type: absent", 1),
		"two documents":      string(defaultYAML) + "\n---\nextra: stuff\n",
	}
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(data)); err == nil {
				t.Fatal("accepted invalid config")
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	f.Add(defaultYAML)
	f.Add([]byte("schema_version: ["))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Parse(data)
	})
}
