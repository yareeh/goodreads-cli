package internal

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"
)

// ShelveResult is what a shelf operation did: the book was put on the shelf,
// moved there from another one, or was already there. DateAdded is the day the
// book first went on any of the user's shelves (the "date added" column of the
// shelf list), read from the book's review page.
type ShelveResult struct {
	BookID         string `json:"book_id"`
	Shelf          string `json:"shelf"`
	AlreadyShelved bool   `json:"already_shelved"`
	PreviousShelf  string `json:"previous_shelf,omitempty"` // display name of the shelf it was moved from
	DateAdded      string `json:"date_added,omitempty"`     // YYYY-MM-DD; empty when it could not be read
}

// Summary is the one line the CLI prints for the result.
func (r ShelveResult) Summary() string {
	added := ""
	if r.DateAdded != "" && (r.AlreadyShelved || r.PreviousShelf != "") {
		added = " (added " + r.DateAdded + ")"
	}
	switch {
	case r.AlreadyShelved:
		return fmt.Sprintf("Already on '%s'%s", r.Shelf, added)
	case r.PreviousShelf != "":
		return fmt.Sprintf("Moved from '%s' to '%s'%s", r.PreviousShelf, r.Shelf, added)
	default:
		return fmt.Sprintf("Added to '%s'", r.Shelf)
	}
}

// isOnTargetShelf reports whether the shelf button's aria-label says the book
// is already on the target shelf ("Shelved as 'Want to Read'. Tap to edit ...").
func isOnTargetShelf(ariaLabel, targetLabel string) bool {
	current := parseShelvedAriaLabel(ariaLabel)
	return current != "" && shelfLabelsMatch(current, targetLabel)
}

var _nextDataRE = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__"[^>]*>(.*?)</script>`)

// reviewURLFromBookPage finds the logged-in user's own review page for the
// book (…/review/show/<id>) in the book page's Apollo state: the Book's
// viewerShelving points at a Shelving whose webUrl is that page. Empty when
// the book is not shelved or the page has no such data.
func reviewURLFromBookPage(pageHTML, bookID string) string {
	m := _nextDataRE.FindStringSubmatch(pageHTML)
	if m == nil {
		return ""
	}
	var doc struct {
		Props struct {
			PageProps struct {
				ApolloState map[string]json.RawMessage `json:"apolloState"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(m[1]), &doc); err != nil {
		return ""
	}
	state := doc.Props.PageProps.ApolloState
	for key, raw := range state {
		if !strings.HasPrefix(key, "Book:") {
			continue
		}
		var book struct {
			LegacyID       json.Number `json:"legacyId"`
			ViewerShelving *struct {
				Ref string `json:"__ref"`
			} `json:"viewerShelving"`
		}
		if json.Unmarshal(raw, &book) != nil || book.ViewerShelving == nil || book.LegacyID.String() != bookID {
			continue
		}
		var shelving struct {
			WebURL string `json:"webUrl"`
		}
		if json.Unmarshal(state[book.ViewerShelving.Ref], &shelving) == nil && shelving.WebURL != "" {
			return shelving.WebURL
		}
	}
	return ""
}

var (
	_timelineRowRE = regexp.MustCompile(`(?s)<div class="readingTimeline__text">(.*?)</div>`)
	_htmlCommentRE = regexp.MustCompile(`(?s)<!--.*?-->`)
	_htmlTagRE     = regexp.MustCompile(`(?s)<[^>]+>`)
	_spacesRE      = regexp.MustCompile(`\s+`)
	_timelineDate  = regexp.MustCompile(`^([A-Z][a-z]+ \d{1,2}, \d{4}) [–-] (.+)$`)
)

// ParseDateAdded reads the day the book was first shelved from the review
// page's "Reading Progress" timeline ("March 4, 2018 – Shelved as: to-read",
// "March 4, 2018 – Shelved"): the earliest row that is a shelving. Returns
// YYYY-MM-DD, or "" when the page has no such row.
func ParseDateAdded(reviewHTML string) string {
	earliest := ""
	for _, m := range _timelineRowRE.FindAllStringSubmatch(reviewHTML, -1) {
		text := _htmlCommentRE.ReplaceAllString(m[1], "")
		text = html.UnescapeString(_htmlTagRE.ReplaceAllString(text, " "))
		text = strings.TrimSpace(_spacesRE.ReplaceAllString(text, " "))
		row := _timelineDate.FindStringSubmatch(text)
		if row == nil || !strings.HasPrefix(row[2], "Shelved") {
			continue
		}
		day, err := time.Parse("January 2, 2006", row[1])
		if err != nil {
			continue
		}
		if iso := day.Format("2006-01-02"); earliest == "" || iso < earliest {
			earliest = iso
		}
	}
	return earliest
}

// dateAdded reads the day the book went on the user's shelves. The browser is
// on the book page: it finds the user's own review page there and reads its
// timeline. Best effort — the shelf operation has already succeeded, so any
// problem here only means "no date".
func (b *Browser) dateAdded(bookID string) string {
	pageHTML, err := b.Page.HTML()
	if err != nil {
		b.Log.Record("date_added_book_html", nil, err)
		return ""
	}
	url := reviewURLFromBookPage(pageHTML, bookID)
	if url == "" {
		b.Log.Record("date_added_review_url", map[string]any{"bookID": bookID}, fmt.Errorf("no review link on the book page"))
		return ""
	}
	reviewHTML, err := b.FetchRenderedHTML(url)
	if err != nil {
		b.Log.Record("date_added_review_page", map[string]any{"url": url}, err)
		return ""
	}
	date := ParseDateAdded(reviewHTML)
	b.Log.Record("date_added", map[string]any{"url": url, "date": date}, nil)
	return date
}
