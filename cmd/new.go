package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var newCmd = &cobra.Command{
	Use:   "new <book-id>",
	Short: "Start reading a new book",
	Long:  "Mark a book as currently reading on Goodreads",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		bookID := args[0]

		return runShelve(cmd, bookID, "currently-reading", fmt.Sprintf("Marking book %s as currently reading...", bookID))
	},
}

func init() {
	addShelveJSONFlag(newCmd)
	rootCmd.AddCommand(newCmd)
}
