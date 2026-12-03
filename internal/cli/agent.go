package cli

import (
	_ "embed"
	"io"

	"github.com/spf13/cobra"
)

//go:embed agent-instructions.md
var agentInstructions string

func agentCommand() *cobra.Command {
	instructions := command("instructions", "Print the reusable AGENTS.md instructions", 0, func(cmd *cobra.Command, _ []string) error {
		_, err := io.WriteString(cmd.OutOrStdout(), agentInstructions)
		return err
	})
	return group("agent", "Get ticket management instructions for coding agents", instructions)
}
