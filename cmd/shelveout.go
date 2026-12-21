package cmd

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/yareeh/goodreads-cli/internal"
)

// shelveJSON makes shelf / new / finished print the result as one JSON object
// on stdout (progress lines go to stderr then).
var shelveJSON bool

func addShelveJSONFlag(c *cobra.Command) {
	c.Flags().BoolVar(&shelveJSON, "json", false,
		"print the result as JSON: {book_id, shelf, already_shelved, previous_shelf, date_added}")
}

// runShelve is the body of shelf / new / finished: log in, put the book on
// the shelf, report what happened. A book already on the shelf is a success;
// the result says so and carries the day it was added.
func runShelve(cmd *cobra.Command, bookID, shelf, progress string) error {
	say := func(format string, a ...any) {
		out := cmd.OutOrStdout()
		if shelveJSON {
			out = cmd.ErrOrStderr()
		}
		fmt.Fprintf(out, format+"\n", a...)
	}

	say("Launching browser...")
	browser, err := internal.NewBrowser(!noHeadless)
	if err != nil {
		return fmt.Errorf("launching browser: %w", err)
	}
	defer browser.Close()

	if !browser.IsLoggedIn() {
		return fmt.Errorf("not logged in — run 'goodreads login' first")
	}

	say("%s", progress)
	result, err := internal.ShelveBook(browser, bookID, shelf)
	if err != nil {
		return err
	}

	if shelveJSON {
		data, err := json.Marshal(result)
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), string(data))
		return nil
	}
	fmt.Fprintln(cmd.OutOrStdout(), result.Summary())
	fmt.Fprintln(cmd.OutOrStdout(), "Done!")
	return nil
}
