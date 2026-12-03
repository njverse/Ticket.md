package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"

	"github.com/njverse/Ticket.md/internal/project"
)

type versionResult struct {
	Version string `json:"version"`
}

func (a *app) result(cmd *cobra.Command, value any, err error) error {
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if a.format == "json" {
		encoder := json.NewEncoder(out)
		encoder.SetEscapeHTML(false)
		return encoder.Encode(value)
	}
	markdown := a.format == "markdown"
	switch result := value.(type) {
	case project.Detail:
		return writeDetail(out, result, markdown)
	case *project.Detail:
		if result == nil {
			_, err := fmt.Fprintln(out, "No ready ticket.")
			return err
		}
		return writeDetail(out, *result, markdown)
	case []project.Summary:
		rows := make([][]string, 0, len(result))
		for _, item := range result {
			rows = append(rows, []string{item.ID, item.Type, item.Status, item.Priority,
				strconv.FormatBool(item.Blocked), strconv.FormatBool(item.Ready), item.Title})
		}
		return writeTable(out, markdown, []string{"ID", "Type", "Status", "Priority", "Blocked", "Ready", "Title"}, rows)
	case project.Dependencies:
		rows := make([][]string, 0, len(result.Dependencies))
		for _, item := range result.Dependencies {
			rows = append(rows, []string{item.ID, item.Status, item.Category, strconv.FormatBool(item.Resolved)})
		}
		return writeTable(out, markdown, []string{"ID", "Status", "Category", "Resolved"}, rows)
	case project.Transitions:
		_, err := fmt.Fprintf(out, "%s · %s · %s\nAllowed transitions: %s\n", result.TicketID, result.Workflow,
			result.CurrentStatus, strings.Join(result.AllowedTransitions, ", "))
		return err
	case project.InitResult:
		_, err := fmt.Fprintf(out, "Initialized %s (%s) at %s\n",
			printable(result.Name), result.Prefix, printable(result.ProjectPath))
		return err
	case versionResult:
		_, err := fmt.Fprintln(out, result.Version)
		return err
	case project.Report:
		return writeReport(cmd, result)
	default:
		data, err := yaml.Marshal(value)
		if err != nil {
			return err
		}
		if markdown {
			_, err = fmt.Fprintf(out, "```yaml\n%s```\n", data)
		} else {
			_, err = out.Write(data)
		}
		return err
	}
}

func writeDetail(out io.Writer, result project.Detail, markdown bool) error {
	if markdown {
		_, err := io.WriteString(out, result.Markdown)
		return err
	}
	_, err := fmt.Fprintf(out, "%s  %s\nType: %s  Status: %s  Priority: %s\nWorkflow: %s  Blocked: %t  Ready: %t\n%s",
		result.ID, printable(result.Title), result.Type, result.Status, result.Priority,
		result.Workflow, result.Blocked, result.Ready, terminalBody(result.Body))
	return err
}

func terminalBody(body string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return '�'
		}
		return r
	}, body)
}

func printable(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
}

func writeTable(out io.Writer, markdown bool, header []string, rows [][]string) error {
	if markdown {
		if _, err := fmt.Fprintf(out, "| %s |\n| %s |\n", strings.Join(header, " | "),
			strings.TrimSuffix(strings.Repeat("--- | ", len(header)), " | ")); err != nil {
			return err
		}
		for _, row := range rows {
			for i, value := range row {
				row[i] = strings.ReplaceAll(printable(value), "|", "\\|")
			}
			if _, err := fmt.Fprintf(out, "| %s |\n", strings.Join(row, " | ")); err != nil {
				return err
			}
		}
		return nil
	}
	table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(table, strings.ToUpper(strings.Join(header, "\t")))
	for _, row := range rows {
		for i, value := range row {
			row[i] = printable(value)
		}
		fmt.Fprintln(table, strings.Join(row, "\t"))
	}
	return table.Flush()
}

func writeReport(cmd *cobra.Command, report project.Report) error {
	for _, group := range []struct {
		level string
		items []project.Diagnostic
	}{{"error", report.Errors}, {"warning", report.Warnings}} {
		for _, issue := range group.items {
			location := issue.Path
			if location == "" {
				location = issue.TicketID
			}
			if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "%s %s %s %s\n",
				group.level, issue.Code, printable(location), printable(issue.Message)); err != nil {
				return err
			}
		}
	}
	if report.Valid {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), "Project data is valid.")
		return err
	}
	return nil
}
