// Package cli implements the human and machine-facing command interface.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/njverse/Ticket.md/internal/config"
	"github.com/njverse/Ticket.md/internal/project"
	"github.com/njverse/Ticket.md/internal/store"
	"github.com/njverse/Ticket.md/internal/ticket"
)

type app struct {
	path    string
	format  string
	version string
}

type validationFailed struct{}

func (validationFailed) Error() string { return "validation failed" }

func Run(ctx context.Context, args []string, input io.Reader, output, diagnostics io.Writer, version string) int {
	a := app{format: "table", version: version}
	root := a.root()
	root.SetArgs(args)
	root.SetIn(input)
	root.SetOut(output)
	root.SetErr(diagnostics)

	if err := root.ExecuteContext(ctx); err != nil {
		var invalid validationFailed
		if errors.As(err, &invalid) {
			return 4
		}
		failure := project.FromError(err)
		if a.format == "json" {
			_ = json.NewEncoder(diagnostics).Encode(map[string]any{"error": failure})
		} else {
			fmt.Fprintf(diagnostics, "%s %s\n", failure.Code, printable(failure.Message))
		}
		return exitCode(failure.Code)
	}
	return 0
}

func exitCode(code string) int {
	switch code {
	case "INVALID_ARGUMENT", "INVALID_ID":
		return 2
	case "PROJECT_NOT_FOUND", "TICKET_NOT_FOUND":
		return 3
	case "PROJECT_BUSY", "EDIT_CONFLICT", "CONTENT_CONFLICT":
		return 5
	case "IO_ERROR", "EDITOR_FAILED":
		return 1
	default:
		return 4
	}
}

func (a *app) root() *cobra.Command {
	root := &cobra.Command{
		Use: "ticket", Short: "Manage local development tickets",
		SilenceErrors: true, SilenceUsage: true,
		Args: cobra.ArbitraryArgs,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if !slices.Contains([]string{"table", "markdown", "json"}, a.format) {
				return invalidArgument("choose --format table, markdown, or json")
			}
			if cmd.Flags().Changed("project") && a.path == "" {
				return invalidArgument("--project requires a directory")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return invalidArgument(fmt.Sprintf("unknown command %q; see ticket --help", args[0]))
			}
			return cmd.Help()
		},
	}
	root.PersistentFlags().StringVar(&a.path, "project", "", "Select an exact project directory")
	root.PersistentFlags().StringVar(&a.format, "format", "table", "Output format (table, markdown, json)")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return invalidArgument(err.Error()) })
	root.AddCommand(
		a.initCommand(), a.validationCommand(false), a.versionCommand(),
		a.createCommand(), a.listCommand(false), a.listCommand(true), a.showCommand(),
		a.updateCommand(), a.moveCommand(), a.nextCommand(), a.editCommand(false),
		a.contentCommand(), a.dependencyCommand(), a.configCommand(), a.workflowCommand(), agentCommand(),
	)
	return root
}

func command(use, short string, arguments int, run func(*cobra.Command, []string) error) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(arguments)(cmd, args); err != nil {
				return invalidArgument(err.Error())
			}
			return nil
		},
		RunE: run,
	}
}

func group(use, short string, children ...*cobra.Command) *cobra.Command {
	parent := command(use, short, 0, func(cmd *cobra.Command, _ []string) error { return cmd.Help() })
	parent.AddCommand(children...)
	return parent
}

func invalidArgument(message string) error {
	return project.Failure("INVALID_ARGUMENT", message, nil)
}

func (a *app) snapshot(cmd *cobra.Command) (project.Snapshot, error) {
	p, err := project.Discover(a.path)
	if err != nil {
		return project.Snapshot{}, err
	}
	return p.Read(cmd.Context())
}

func (a *app) initCommand() *cobra.Command {
	var name, prefix string
	cmd := command("init", "Initialize local ticket storage", 0, func(cmd *cobra.Command, _ []string) error {
		if cmd.Flags().Changed("name") && name == "" {
			return invalidArgument("--name cannot be empty")
		}
		result, err := project.Init(cmd.Context(), a.path, name, prefix)
		return a.result(cmd, result, err)
	})
	cmd.Flags().StringVar(&name, "name", "", "Project display name (defaults to the directory name)")
	cmd.Flags().StringVar(&prefix, "prefix", "TKT", "Project ticket prefix")
	return cmd
}

func (a *app) versionCommand() *cobra.Command {
	return command("version", "Show the build version", 0, func(cmd *cobra.Command, _ []string) error {
		return a.result(cmd, versionResult{Version: a.version}, nil)
	})
}

func (a *app) validationCommand(configOnly bool) *cobra.Command {
	return command("validate", "Validate stored project data", 0, func(cmd *cobra.Command, _ []string) error {
		p, err := project.Discover(a.path)
		if err != nil {
			return err
		}
		report, err := p.Validate(cmd.Context(), configOnly)
		if err := a.result(cmd, report, err); err != nil {
			return err
		}
		if !report.Valid {
			return validationFailed{}
		}
		return nil
	})
}

func (a *app) createCommand() *cobra.Command {
	var input project.CreateInput
	var stdin bool
	cmd := command("create TITLE", "Create a ticket", 1, func(cmd *cobra.Command, args []string) error {
		p, err := project.Discover(a.path)
		if err != nil {
			return err
		}
		input.Title = args[0]
		if (cmd.Flags().Changed("type") && input.Type == "") ||
			(cmd.Flags().Changed("priority") && input.Priority == "") {
			return invalidArgument("--type and --priority require nonempty IDs")
		}
		if stdin {
			input.Description, err = readText(cmd.InOrStdin())
			if err != nil {
				return err
			}
		}
		result, err := p.Create(cmd.Context(), input)
		return a.result(cmd, result, err)
	})
	cmd.Flags().StringVar(&input.Type, "type", "", "Ticket type ID")
	cmd.Flags().StringVar(&input.Priority, "priority", "", "Priority ID")
	cmd.Flags().StringArrayVar(&input.Labels, "label", nil, "Add a label (repeatable)")
	cmd.Flags().BoolVar(&stdin, "description-stdin", false, "Read the description from stdin")
	return cmd
}

func (a *app) showCommand() *cobra.Command {
	return command("show ID", "Show a ticket and its Markdown body", 1, func(cmd *cobra.Command, args []string) error {
		snapshot, err := a.snapshot(cmd)
		if err != nil {
			return err
		}
		result, err := snapshot.Show(args[0])
		return a.result(cmd, result, err)
	})
}

func (a *app) listCommand(search bool) *cobra.Command {
	use, help, n := "list", "List tickets", 0
	if search {
		use, help, n = "search QUERY", "Search titles, labels, and Markdown text", 1
	}
	var filters project.Filters
	cmd := command(use, help, n, func(cmd *cobra.Command, args []string) error {
		snapshot, err := a.snapshot(cmd)
		if err != nil {
			return err
		}
		query := ""
		if search {
			query = args[0]
			if query == "" {
				return invalidArgument("search requires a nonempty query")
			}
		}
		for _, name := range []string{"type", "status", "category", "priority", "label"} {
			if value, _ := cmd.Flags().GetString(name); value == "" && cmd.Flags().Changed(name) {
				return invalidArgument("--" + name + " requires a value")
			}
		}
		result, err := snapshot.List(filters, query)
		return a.result(cmd, result, err)
	})
	cmd.Flags().StringVar(&filters.Type, "type", "", "Ticket type ID")
	cmd.Flags().StringVar(&filters.Status, "status", "", "Status ID")
	cmd.Flags().StringVar(&filters.Category, "category", "", "Status category")
	cmd.Flags().StringVar(&filters.Priority, "priority", "", "Priority ID")
	cmd.Flags().StringVar(&filters.Label, "label", "", "Exact label")
	cmd.Flags().BoolVar(&filters.Ready, "ready", false, "Show ready tickets")
	cmd.Flags().BoolVar(&filters.Blocked, "blocked", false, "Show blocked tickets")
	return cmd
}

func (a *app) nextCommand() *cobra.Command {
	return command("next", "Show the highest-ranked ready ticket", 0, func(cmd *cobra.Command, _ []string) error {
		snapshot, err := a.snapshot(cmd)
		if err != nil {
			return err
		}
		return a.result(cmd, snapshot.Next(), nil)
	})
}

func (a *app) updateCommand() *cobra.Command {
	var input project.UpdateInput
	cmd := command("update ID", "Update ticket metadata", 1, func(cmd *cobra.Command, args []string) error {
		p, err := project.Discover(a.path)
		if err != nil {
			return err
		}
		for _, flag := range []struct {
			name   string
			target **string
		}{{"title", &input.Title}, {"type", &input.Type}, {"status", &input.Status}, {"priority", &input.Priority}} {
			if cmd.Flags().Changed(flag.name) {
				value, _ := cmd.Flags().GetString(flag.name)
				*flag.target = &value
			}
		}
		result, err := p.Update(cmd.Context(), args[0], input)
		return a.result(cmd, result, err)
	})
	cmd.Flags().String("title", "", "New title")
	cmd.Flags().String("type", "", "New ticket type ID")
	cmd.Flags().String("status", "", "Explicit destination status when changing type")
	cmd.Flags().String("priority", "", "New priority ID")
	cmd.Flags().StringArrayVar(&input.AddLabels, "add-label", nil, "Add a label (repeatable)")
	cmd.Flags().StringArrayVar(&input.RemoveLabels, "remove-label", nil, "Remove a label (repeatable)")
	return cmd
}

func (a *app) moveCommand() *cobra.Command {
	return command("move ID STATUS", "Move a ticket using its configured workflow", 2, func(cmd *cobra.Command, args []string) error {
		p, err := project.Discover(a.path)
		if err != nil {
			return err
		}
		result, err := p.Move(cmd.Context(), args[0], args[1])
		return a.result(cmd, result, err)
	})
}

func (a *app) contentCommand() *cobra.Command {
	return group("content", "Read or update ticket content through Markdown",
		a.contentEditCommand(false), a.contentEditCommand(true))
}

func (a *app) contentEditCommand(appendText bool) *cobra.Command {
	var stdin, clear bool
	verb, help := "set", "Replace a section from stdin"
	if appendText {
		verb, help = "append", "Append to a section from stdin"
	}
	cmd := command(verb+" ID SECTION", help, 2, func(cmd *cobra.Command, args []string) error {
		if stdin == clear {
			return invalidArgument("provide exactly one of --stdin or --clear (set only)")
		}
		p, err := project.Discover(a.path)
		if err != nil {
			return err
		}
		var text string
		if stdin {
			text, err = readText(cmd.InOrStdin())
			if err != nil {
				return err
			}
			if strings.TrimRight(text, "\r\n") == "" {
				return invalidArgument("stdin is empty; use content set --clear to clear a section")
			}
		}
		result, err := p.Content(cmd.Context(), args[0], args[1], text, appendText)
		return a.result(cmd, result, err)
	})
	cmd.ValidArgsFunction = func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 1 {
			return ticket.SectionNames(), cobra.ShellCompDirectiveNoFileComp
		}
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	cmd.Flags().BoolVar(&stdin, "stdin", false, "Read multiline text from stdin")
	if !appendText {
		cmd.Flags().BoolVar(&clear, "clear", false, "Clear the selected section")
	}
	return cmd
}

func readText(input io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(input, store.MaxFile+1))
	if len(data) > store.MaxFile {
		return "", invalidArgument("input exceeds the maximum file size")
	}
	if err != nil {
		return "", err
	}
	if !ticket.ValidText(string(data)) {
		return "", invalidArgument("input must be UTF-8 text without NUL bytes")
	}
	return string(data), nil
}

func (a *app) dependencyCommand() *cobra.Command {
	list := command("list ID", "Show direct dependencies and resolution", 1, func(cmd *cobra.Command, args []string) error {
		snapshot, err := a.snapshot(cmd)
		if err != nil {
			return err
		}
		result, err := snapshot.Dependencies(args[0])
		return a.result(cmd, result, err)
	})
	return group("dependency", "Manage ticket dependencies", a.dependencyEditCommand(true), a.dependencyEditCommand(false), list)
}

func (a *app) dependencyEditCommand(add bool) *cobra.Command {
	verb, help := "remove", "Remove a dependency"
	if add {
		verb, help = "add", "Add a dependency"
	}
	return command(verb+" ID DEPENDENCY", help, 2, func(cmd *cobra.Command, args []string) error {
		p, err := project.Discover(a.path)
		if err != nil {
			return err
		}
		result, err := p.ChangeDependency(cmd.Context(), args[0], args[1], add)
		return a.result(cmd, result, err)
	})
}

func (a *app) configCommand() *cobra.Command {
	show := &cobra.Command{
		Use: "show [types|statuses|priorities]", Short: "Show configuration or definitions",
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.MaximumNArgs(1)(cmd, args); err != nil {
				return invalidArgument(err.Error())
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := project.Discover(a.path)
			if err != nil {
				return err
			}
			cfg, err := p.Config(cmd.Context())
			if err != nil {
				return err
			}
			if len(args) == 0 {
				return a.result(cmd, cfg, nil)
			}
			switch args[0] {
			case "types":
				return a.result(cmd, cfg.Types, nil)
			case "statuses":
				return a.result(cmd, cfg.Statuses, nil)
			case "priorities":
				return a.result(cmd, cfg.Priorities, nil)
			default:
				return invalidArgument("choose types, statuses, or priorities")
			}
		},
	}
	return group("config", "Inspect and edit project settings", show, a.editCommand(true), a.validationCommand(true))
}

type workflowResult struct {
	ID              string `json:"id" yaml:"id"`
	config.Workflow `yaml:",inline"`
}

func (a *app) workflowCommand() *cobra.Command {
	list := command("list", "List configured workflows", 0, func(cmd *cobra.Command, _ []string) error {
		p, err := project.Discover(a.path)
		if err != nil {
			return err
		}
		cfg, err := p.Config(cmd.Context())
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(cfg.Workflows))
		for id := range cfg.Workflows {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		result := make([]workflowResult, 0, len(ids))
		for _, id := range ids {
			result = append(result, workflowResult{ID: id, Workflow: cfg.Workflows[id]})
		}
		return a.result(cmd, result, nil)
	})
	show := command("show WORKFLOW", "Show a workflow graph", 1, func(cmd *cobra.Command, args []string) error {
		p, err := project.Discover(a.path)
		if err != nil {
			return err
		}
		cfg, err := p.Config(cmd.Context())
		if err != nil {
			return err
		}
		workflow, found := cfg.Workflows[args[0]]
		if !found {
			return invalidArgument(fmt.Sprintf("unknown workflow %q", args[0]))
		}
		return a.result(cmd, workflowResult{ID: args[0], Workflow: workflow}, nil)
	})
	next := command("next ID", "List allowed transitions for a ticket", 1, func(cmd *cobra.Command, args []string) error {
		snapshot, err := a.snapshot(cmd)
		if err != nil {
			return err
		}
		result, err := snapshot.Transitions(args[0])
		return a.result(cmd, result, err)
	})
	return group("workflow", "Discover configured transitions", list, show, next)
}
