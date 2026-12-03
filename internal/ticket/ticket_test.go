package ticket

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

const sample = "---\r\nid: TKT-12\r\ntitle: Old title\r\ntype: task\r\nstatus: todo\r\npriority: high\r\nlabels: [tag]\r\ncreated_at: 2026-12-03T02:00:00Z\r\nupdated_at: 2026-12-03T02:00:00Z\r\ncustom:\r\n  nested: [true, text]\r\n---\r\n\r\n## Custom heading\r\nKeep me.\r\n"

func TestCanonicalID(t *testing.T) {
	for _, input := range []string{"TKT-42", "tkt-42", "42"} {
		id, err := ParseID(input, "TKT")
		if err != nil || id.String() != "TKT-42" || id.Number != 42 {
			t.Fatalf("%q: %+v %v", input, id, err)
		}
	}
	for _, input := range []string{"0", "042", "+42", "TKT-0", "TKT-042", "OTHER-42", "../TKT-42", "18446744073709551616", "４２"} {
		if _, err := ParseID(input, "TKT"); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
}

func TestEditPreservesUnknownData(t *testing.T) {
	file, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(file.OriginalBytes(), []byte(sample)) {
		t.Fatal("original bytes changed")
	}
	file.Title = "New title"
	data, err := file.Encode()
	if err != nil {
		t.Fatal(err)
	}
	result, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if result.Title != "New title" || result.Body != file.Body ||
		!bytes.Contains(data, []byte("custom:\r\n  nested: [true, text]")) {
		t.Fatalf("metadata or Markdown lost: %s", data)
	}
}

func TestSections(t *testing.T) {
	body := "## Description\n\n```md\n## Test Results\n```\n\n## Test Results\n\nOld result\n\n## User section\nKeep it.\n"
	after, err := UpdateSection(body, "test-results", "New result", false)
	if err != nil || !strings.Contains(after, "```md\n## Test Results\n```") ||
		!strings.HasSuffix(after, "## User section\nKeep it.\n") || strings.Contains(after, "Old result") {
		t.Fatalf("section edit: %q %v", after, err)
	}
	after, err = UpdateSection("## Test Results", "test-results", "New result", true)
	if err != nil || !strings.HasPrefix(after, "## Test Results\n\nNew result") {
		t.Fatalf("heading at EOF: %q %v", after, err)
	}
	_, err = UpdateSection("## Test Results\n\n## Test Results ###\n", "test-results", "New", false)
	if !errors.Is(err, ErrAmbiguousSection) {
		t.Fatalf("expected duplicate section, got %v", err)
	}
}

func FuzzTicketFile(f *testing.F) {
	f.Add([]byte(sample))
	f.Add([]byte("---\nid: [\n---\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		file, err := Parse(data)
		if err == nil && !bytes.Equal(file.OriginalBytes(), data) {
			t.Fatal("parse changed source bytes")
		}
	})
}

func FuzzTicketID(f *testing.F) {
	f.Add("TKT-12")
	f.Add("../")
	f.Fuzz(func(t *testing.T, input string) {
		id, err := ParseID(input, "TKT")
		if err == nil {
			if parsed, err := ParseID(id.String(), "TKT"); err != nil || parsed != id {
				t.Fatalf("canonical ID %v did not round-trip", id)
			}
		}
	})
}
