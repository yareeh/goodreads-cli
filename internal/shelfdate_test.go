package internal

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestReviewURLFromBookPage(t *testing.T) {
	html := readFixture(t, "book_35412097_shelved_wtr.html")
	got := reviewURLFromBookPage(html, "35412097")
	if got != "https://www.goodreads.com/review/show/2317031832" {
		t.Errorf("review URL = %q", got)
	}
	if got := reviewURLFromBookPage(html, "99"); got != "" {
		t.Errorf("another book id must find nothing, got %q", got)
	}
	if got := reviewURLFromBookPage("<html>no data</html>", "35412097"); got != "" {
		t.Errorf("a page without data must find nothing, got %q", got)
	}
}

func TestParseDateAddedFromReviewTimeline(t *testing.T) {
	got := ParseDateAdded(readFixture(t, "review_35412097_wtr.html"))
	if got != "2018-03-04" {
		t.Errorf("date added = %q, want 2018-03-04", got)
	}
}

func TestParseDateAddedIsTheEarliestShelvedRow(t *testing.T) {
	row := func(text string) string {
		return `<div class="readingTimeline__row"><div class="readingTimeline__text">` + "\n" + text + "\n" +
			`<!-- a comment --></div></div>`
	}
	html := `<div class="readingTimeline">` +
		row("December 21, 2026\n– Started Reading") +
		row("December 21, 2026\n– Shelved as:\n<a href=\"x\">currently-reading</a>") +
		row("March  4, 2018\n– Shelved as:\n<a href=\"x\">to-read</a>") +
		row("March  4, 2018\n– Shelved") +
		`</div>`
	if got := ParseDateAdded(html); got != "2018-03-04" {
		t.Errorf("date added = %q, want the earliest shelving, 2018-03-04", got)
	}
	if got := ParseDateAdded("<html>nothing</html>"); got != "" {
		t.Errorf("no timeline must give no date, got %q", got)
	}
}

func TestShelveResultJSON(t *testing.T) {
	r := ShelveResult{BookID: "35412097", Shelf: "want-to-read", AlreadyShelved: true, DateAdded: "2018-03-04"}
	b, _ := json.Marshal(r)
	for _, want := range []string{`"book_id":"35412097"`, `"shelf":"want-to-read"`, `"already_shelved":true`, `"date_added":"2018-03-04"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("JSON %s lacks %s", b, want)
		}
	}
	if strings.Contains(string(b), "previous_shelf") {
		t.Errorf("an empty previous_shelf must be left out: %s", b)
	}
}

func TestShelveResultSummary(t *testing.T) {
	cases := []struct {
		r    ShelveResult
		want string
	}{
		{ShelveResult{Shelf: "want-to-read", AlreadyShelved: true, DateAdded: "2018-03-04"},
			"Already on 'want-to-read' (added 2018-03-04)"},
		{ShelveResult{Shelf: "want-to-read", AlreadyShelved: true},
			"Already on 'want-to-read'"},
		{ShelveResult{Shelf: "currently-reading", PreviousShelf: "Want to Read", DateAdded: "2018-03-04"},
			"Moved from 'Want to Read' to 'currently-reading' (added 2018-03-04)"},
		{ShelveResult{Shelf: "want-to-read", DateAdded: "2026-12-21"},
			"Added to 'want-to-read'"},
	}
	for _, c := range cases {
		if got := c.r.Summary(); got != c.want {
			t.Errorf("Summary() = %q, want %q", got, c.want)
		}
	}
}

func TestIsOnShelf(t *testing.T) {
	if !isOnTargetShelf("Shelved as 'Want to Read'. Tap to edit shelf for this book", "Want to Read") {
		t.Error("the same shelf must count as already there")
	}
	if isOnTargetShelf("Shelved as 'Currently Reading'. Tap to edit shelf for this book", "Want to Read") {
		t.Error("another shelf is not the target")
	}
	if isOnTargetShelf("Want to Read", "Want to Read") {
		t.Error("an unshelved button is not 'already there'")
	}
}

func TestRetryShelveTriesAgainAndKeepsTheLastError(t *testing.T) {
	calls := 0
	var seen []int
	res, err := retryShelve(2, 0, func(attempt int, err error) { seen = append(seen, attempt) }, func() (ShelveResult, error) {
		calls++
		if calls == 1 {
			return ShelveResult{}, errors.New("shelf button not clickable")
		}
		return ShelveResult{BookID: "1", Shelf: "read", AlreadyShelved: true}, nil
	})
	if err != nil || calls != 2 || !res.AlreadyShelved {
		t.Fatalf("want success on the 2nd try, got res=%+v err=%v calls=%d", res, err, calls)
	}
	if len(seen) != 1 || seen[0] != 1 {
		t.Errorf("the failed first attempt must be reported once, got %v", seen)
	}

	calls = 0
	_, err = retryShelve(2, 0, nil, func() (ShelveResult, error) {
		calls++
		return ShelveResult{}, fmt.Errorf("attempt %d failed", calls)
	})
	if calls != 2 || err == nil || err.Error() != "attempt 2 failed" {
		t.Errorf("want 2 calls and the last error, got calls=%d err=%v", calls, err)
	}

	calls = 0
	if _, err := retryShelve(2, 0, nil, func() (ShelveResult, error) { calls++; return ShelveResult{}, nil }); err != nil || calls != 1 {
		t.Errorf("a success must not be retried: calls=%d err=%v", calls, err)
	}
}
