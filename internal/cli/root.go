// Package cli implements the `flock` command.
package cli

import (
	"os"

	"github.com/spf13/cobra"
)

// Version is set at build time: go build -ldflags "-X flock/internal/cli.Version=1.2.3".
var Version = "dev"

// NewRootCommand builds the `flock` command tree.
func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "flock",
		Version:       Version,
		Short:         "Flock â€” a native local Laravel development environment",
		SilenceUsage:  true,
		SilenceErrors: false,
	}

	// Cobra adds a --version flag for Version on its own; defining it here gives it the -v
	// shorthand as well. No other root flag uses -v today; if one ever needs it, -v here has
	// to give way and --version keeps working on its own.
	root.Flags().BoolP("version", "v", false, "Print the Flock version")
	// Match the `flock version` subcommand's output ("flock <version>") instead of cobra's
	// default "flock version <version>".
	root.SetVersionTemplate("{{printf \"flock %s\\n\" .Version}}")

	// cmd.Print* defaults to stderr in cobra; regular output belongs on stdout.
	root.SetOut(os.Stdout)

	root.AddCommand(
		newInstallCommand(), newConflictsCommand(), newUninstallCommand(), newPrivilegedSetupCommand(),
		newDaemonCommand(), newRestartCommand(), newStartCommand(), newStopCommand(), newStatusCommand(), newLogsCommand(), newVersionCommand(), newUpdateCommand(),
		newAppCommand(), newSitesCommand(), newLinkCommand(), newUnlinkCommand(), newParkCommand(), newUnparkCommand(), newProxyCommand(), newUnproxyCommand(), newProxiesCommand(), newTypeCommand(),
		newSecureCommand(true), newSecureCommand(false), newDomainCommand(), newWorktreeCommand(), newShareCommand(), newUseCommand(),
		newIsolateCommand(), newUnisolateCommand(), newIsolatedCommand(), newPinCommand(), newUnpinCommand(), newRootCommand(),
		newPHPCommand(), newNodeCommand(), newRustCommand(), newGoCommand(), newServicesCommand(), newXdebugCommand(), newDebugCommand(), newFrankenPHPCommand(), newReverbCommand(), newDumpsCommand(), newEventsCommand(), newMailCommand(),
		newExecCommand(), newMCPCommand(), newBoostCommand(), newChannelCommand(), newExtCommand(),
	)

	return root
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the Flock version",
		Run: func(cmd *cobra.Command, _ []string) {
			cmd.Println("flock " + Version)
		},
	}
}
