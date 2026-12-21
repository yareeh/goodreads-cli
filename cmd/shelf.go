package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var shelfName string

var shelfCmd = &cobra.Command{
	Use:   "shelf <book-id>",
	Short: "Add a book to a shelf",
	Long: `Add a book to a Goodreads shelf.

The reading-status shelves (want-to-read, currently-reading, read) are
chosen in the book page's shelf dialog. Any other name must be one of your
own shelves, such as ebook or audiobook (matched case-insensitively); a name
you don't have is an error, never a new shelf. The command fails unless the
book is on the shelf afterwards. A book already on the shelf is a
success; the result says when it was added (--json for scripts).`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		bookID := args[0]

		return runShelve(cmd, bookID, shelfName, fmt.Sprintf("Adding book %s to shelf '%s'...", bookID, shelfName))
	},
}

func init() {
	shelfCmd.Flags().StringVar(&shelfName, "shelf", "want-to-read", "want-to-read, currently-reading, read, or one of your own shelves")
	addShelveJSONFlag(shelfCmd)
	rootCmd.AddCommand(shelfCmd)
}
