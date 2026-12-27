package main

import "github.com/spf13/cobra"

// newMessagesUnpinCmd is `messages pin --unpin` as its own command. Our callers
// use it, and its presence tells this fork from an upstream build.
func newMessagesUnpinCmd(flags *rootFlags) *cobra.Command {
	cmd := newMessagesPinCmd(flags)
	cmd.Use = "unpin"
	cmd.Short = "Unpin a message in a chat for everyone (same as pin --unpin)"
	cmd.Long = ""
	unpin := cmd.Flags().Lookup("unpin")
	_ = unpin.Value.Set("true")
	unpin.Hidden = true
	cmd.Flags().Lookup("for").Hidden = true
	cmd.Flags().Lookup("duration").Hidden = true
	return cmd
}

// addPinDurationAlias accepts --duration as another name for --for.
func addPinDurationAlias(cmd *cobra.Command) {
	cmd.Flags().Var(cmd.Flags().Lookup("for").Value, "duration", "same as --for")
	cmd.MarkFlagsMutuallyExclusive("for", "duration")
}
