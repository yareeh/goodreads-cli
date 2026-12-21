package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var finishedCmd = &cobra.Command{
	Use:   "finished <book-id>",
	Short: "Mark a book as finished",
	Long:  "Mark a book as read/finished on Goodreads",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		bookID := args[0]

		return runShelve(cmd, bookID, "read", fmt.Sprintf("Marking book %s as read...", bookID))
	},
}

func init() {
	addShelveJSONFlag(finishedCmd)
	rootCmd.AddCommand(finishedCmd)
}
