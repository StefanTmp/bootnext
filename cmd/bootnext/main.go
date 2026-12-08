package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tensorworks/bootnext/internal/app"
	"github.com/tensorworks/bootnext/internal/constants"
	"github.com/tensorworks/bootnext/internal/process"
)

func main() {

	// Define our Cobra command
	command := &cobra.Command{

		Long: strings.Join([]string{
			fmt.Sprintf("bootnext v%s", constants.VERSION),
			"Copyright (c) 2023, TensorWorks Pty Ltd",
			"",
			"Sets the UEFI \"BootNext\" variable and triggers a reboot into the target operating system.",
			"This facilitates quickly switching to another OS without modifying the default boot order.",
		}, "\n"),

		Use: "bootnext pattern",

		SilenceUsage: true,

		Example: strings.Join([]string{
			"  bootnext windows   Selects the Windows Boot Manager and boots into it",
			"  bootnext ubuntu    Selects the GRUB bootloader installed by Ubuntu Linux and boots into it",
			"  bootnext USB       Selects the first available bootable USB device and boots into it",
			"  bootnext --list    Lists the boot entries, BootOrder, BootNext and any pending request",
			"  bootnext --cancel  Clears BootNext, so the next boot follows BootOrder again",
			"  bootnext ubuntu --toggle",
			"                     Switches the next boot between Ubuntu (once) and the default, without rebooting",
			"  bootnext --install Installs bootnext system-wide; under Linux also the shutdown hook",
			"  bootnext ubuntu --install --shortcut",
			"                     Under Windows, also adds the bootnext next boot desktop shortcut that toggles Ubuntu",
		}, "\n"),
	}

	// Inject the usage information for our command's positional arguments
	patternUsage := strings.Join([]string{
		"  pattern            A regular expression that will be used to select the target boot entry",
		"                     (case insensitive)",
	}, "\n")
	template := command.UsageTemplate()
	template = strings.Replace(template, "\nFlags:\n", fmt.Sprintf("\nPositional Arguments:\n%s\n\nFlags:\n", patternUsage), 1)
	command.SetUsageTemplate(template)

	// Define the command-line flags for our command
	dryRun := command.Flags().Bool("dry-run", false, "Describe the actions that would be performed but do not make any changes to the system")
	listOnly := command.Flags().Bool("list", false, "Print the list of UEFI boot entries but do not set the BootNext variable")
	noElevate := command.Flags().Bool("no-elevate", false, "Do not automatically prompt for elevated privileges when required")
	noReboot := command.Flags().Bool("no-reboot", false, "Do not automatically reboot after setting the BootNext variable")
	pause := command.Flags().Bool("pause", false, "Pause for input when the application is finished running")
	cancel := command.Flags().Bool("cancel", false, "Clear the BootNext variable and any pending boot request")
	toggle := command.Flags().Bool("toggle", false, "Switch the next boot between the matching entry and the default, without rebooting")
	force := command.Flags().Bool("force", false, "Reboot even if applications would delay or block it")
	installFlag := command.Flags().Bool("install", false, "Install bootnext system-wide (under Linux also the shutdown hook that sets BootNext only once a restart goes through)")
	uninstall := command.Flags().Bool("uninstall", false, "Remove the system-wide installation and clear the BootNext variable")
	shortcut := command.Flags().Bool("shortcut", false, "With --install and a pattern, under Windows: also create the bootnext next boot desktop shortcut that toggles that entry")
	gui := command.Flags().Bool("gui", false, "Report through dialogs and offer a restart after --toggle (used by the Windows desktop shortcut)")
	hook := command.Flags().Bool("hook", false, "Apply a pending boot request (run by the Linux shutdown hook)")
	logon := command.Flags().Bool("logon", false, "Reset the Windows desktop shortcut after a restart (run at sign-in)")
	for _, name := range []string{"gui", "hook", "logon"} {
		command.Flags().MarkHidden(name)
	}

	// Wire up the validation logic for our command-line flags and positional arguments
	command.RunE = func(cmd *cobra.Command, args []string) error {

		// If no flags or arguments were specified then print the usage message
		if len(os.Args) < 2 {
			cmd.Help()
			return nil
		}

		if *logon {
			return runLogon()
		}
		if *gui {
			prepareGUI()
		}

		pattern := ""
		if len(args) > 0 {
			pattern = args[0]
		}
		err := app.Run(app.Options{
			Pattern:   pattern,
			DryRun:    *dryRun,
			List:      *listOnly,
			NoElevate: *noElevate,
			NoReboot:  *noReboot,
			Cancel:    *cancel,
			Toggle:    *toggle,
			Force:     *force,
			Install:   *installFlag,
			Uninstall: *uninstall,
			Shortcut:  *shortcut,
			GUI:       *gui,
			Hook:      *hook,
		}, system{}, os.Stdout)

		// Propagate the exit code of an elevated child process
		var elevated app.ElevatedExit
		if errors.As(err, &elevated) {
			os.Exit(elevated.Code)
		}
		return err
	}

	// Execute the command
	err := command.Execute()
	if err != nil {
		if *gui {
			showError(err)
		}
		process.ExitWithPause(1, *pause)
	}

	process.ExitWithPause(0, *pause)
}
