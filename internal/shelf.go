package internal

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/go-rod/rod/lib/proto"
)

// shelfAriaLabels maps shelf names to the exact aria-label text in the Goodreads
// shelf dialog (verified by DOM inspection 2026-04).
var shelfAriaLabels = map[string]string{
	"want-to-read":      "Want to Read",
	"currently-reading": "Currently Reading",
	"read":              "Read",
}

// shelfSelectorFor builds a CSS selector for a shelf option button using
// exact matching (=) so "Read" never accidentally matches "Currently Reading".
func shelfSelectorFor(label string) string {
	return fmt.Sprintf(`button[aria-label="%s"]`, label)
}

// shelfClickJS returns a JavaScript snippet that finds a shelf option button
// by aria-label or text content and clicks it, returning true on success.
// This is used as a fallback when the CSS selector fails.
func shelfClickJS(label string) string {
	return fmt.Sprintf(`() => {
		const label = %q;
		const lower = label.toLowerCase();
		// Broad selector: any interactive-looking element inside a dialog/modal or the page
		const candidates = document.querySelectorAll(
			'button, [role="radio"], [role="option"], [role="menuitem"], ' +
			'[role="listbox"] > *, [data-testid], label, div[class*="shelf"], ' +
			'div[class*="Shelf"], span[class*="shelf"], span[class*="Shelf"]'
		);
		for (const el of candidates) {
			const ariaLabel = (el.getAttribute('aria-label') || '').toLowerCase();
			const textContent = el.textContent.trim().toLowerCase();
			const testId = (el.getAttribute('data-testid') || '').toLowerCase();
			if (ariaLabel.includes(lower) || textContent === lower ||
				textContent.includes(lower) || testId.includes(lower.replace(/ /g, ''))) {
				el.click();
				return true;
			}
		}
		return false;
	}`, label)
}

// AddToShelf adds a book to a shelf. The reading-status shelves
// (want-to-read, currently-reading, read) go through the book page's shelf
// dialog; any other name must be one of the user's own shelves and goes
// through addToCustomShelf.
func AddToShelf(b *Browser, bookID string, shelfName string) error {
	_, err := ShelveBook(b, bookID, shelfName)
	return err
}

// ShelveBook is AddToShelf with a report of what happened. A book already on
// the target shelf is a success, not an error: nothing is clicked and the
// result carries the day it was added. A book on another reading-status shelf
// is moved and the result names the shelf it came from. DateAdded is the day
// the book first went on any of the user's shelves (today for a book that was
// on none), read from the book's review page.
func ShelveBook(b *Browser, bookID string, shelfName string) (ShelveResult, error) {
	shelfName = strings.TrimSpace(shelfName)
	result := ShelveResult{BookID: bookID, Shelf: shelfName}
	if shelfName == "" {
		return result, fmt.Errorf("shelf name cannot be empty")
	}
	if !isBuiltinShelf(shelfName) {
		if err := addToCustomShelf(b, bookID, shelfName); err != nil {
			return result, err
		}
		return result, b.SaveCookies()
	}
	// A slow or half-rendered book page (the shelf button never became
	// clickable, the dialog never opened) fails one attempt, not the whole
	// operation: the page is loaded again and the state read afresh — if the
	// first click did land after all, the second attempt finds the book
	// already on the shelf and succeeds.
	return retryShelve(shelveAttempts, shelveRetryPause, func(attempt int, err error) {
		b.Log.Record("shelve_retry", map[string]any{"attempt": attempt, "bookID": bookID, "shelf": shelfName}, err)
	}, func() (ShelveResult, error) {
		return shelveOnce(b, bookID, shelfName)
	})
}

// How long to wait for the book page's shelf controls. A slow page (Goodreads
// behind the AWS WAF challenge) needs far more than the 4-5 s the first
// versions allowed: "no visible element … became clickable within 5s" failed
// real runs although the page rendered a few seconds later.
const (
	shelfButtonWait = 20 * time.Second // the shelf button exists on the page
	openerWait      = 15 * time.Second // the opener / chevron is visible and clickable
	optionWait      = 8 * time.Second  // the dialog's target option renders after the click
)

// shelveAttempts is how many times a whole shelving is tried; shelveRetryPause
// the wait before the next try.
const (
	shelveAttempts   = 2
	shelveRetryPause = 3 * time.Second
)

// retryShelve runs op up to `attempts` times, stopping at the first success.
// failed(n, err) is told about each failed attempt that will be retried.
// The last error is returned when every attempt fails.
func retryShelve(attempts int, pause time.Duration, failed func(attempt int, err error), op func() (ShelveResult, error)) (ShelveResult, error) {
	var res ShelveResult
	var err error
	for attempt := 1; attempt <= attempts; attempt++ {
		res, err = op()
		if err == nil {
			return res, nil
		}
		if attempt < attempts {
			if failed != nil {
				failed(attempt, err)
			}
			time.Sleep(pause)
		}
	}
	return res, err
}

// shelveOnce is one attempt at putting the book on a reading-status shelf.
func shelveOnce(b *Browser, bookID string, shelfName string) (ShelveResult, error) {
	result := ShelveResult{BookID: bookID, Shelf: shelfName}
	url := fmt.Sprintf("https://www.goodreads.com/book/show/%s", bookID)
	b.Log.Record("navigate", map[string]any{"url": url, "bookID": bookID, "shelf": shelfName}, nil)
	b.Page.MustNavigate(url)
	b.Page.MustWaitStable()

	// Check if the book is already shelved
	editBtn, err := b.Page.Timeout(shelfButtonWait).Element(
		`button[aria-label*="Tap to edit shelf"], button.Button--wtr`,
	)
	b.Log.Record("find_shelf_button", map[string]any{"selector": `button[aria-label*="Tap to edit shelf"], button.Button--wtr`}, err)
	if err != nil {
		saveDebugArtifacts(b)
		return result, fmt.Errorf("could not find shelf button on book page: %w", err)
	}

	ariaLabel, _ := editBtn.Attribute("aria-label")
	alreadyShelved := ariaLabel != nil && strings.Contains(*ariaLabel, "Tap to edit shelf")
	b.Log.Record("shelf_button_state", map[string]any{
		"ariaLabel":      derefString(ariaLabel),
		"alreadyShelved": alreadyShelved,
	}, nil)

	// Select the target shelf from the dialog.
	label, ok := shelfAriaLabels[shelfName]
	if !ok {
		label = shelfName
	}

	// Already on the target shelf: nothing to do, and not an error. (The
	// dialog has no "add" to click for it, so the old flow failed here with
	// "could not find shelf option".) Report the day it was added instead.
	if alreadyShelved && isOnTargetShelf(derefString(ariaLabel), label) {
		result.AlreadyShelved = true
		result.DateAdded = b.dateAdded(bookID)
		b.Log.Record("already_on_shelf", map[string]any{"shelf": label, "dateAdded": result.DateAdded}, nil)
		return result, b.SaveCookies()
	}
	if alreadyShelved {
		result.PreviousShelf = parseShelvedAriaLabel(derefString(ariaLabel))
	}

	if err := openDialogAndSelect(b, alreadyShelved, label); err != nil {
		saveDebugArtifacts(b)
		return result, fmt.Errorf("could not find shelf option '%s' in dialog: %w", shelfName, err)
	}
	b.Page.MustWaitStable()

	// Post-action verification: the page button's aria-label flips to
	// "Shelved as '<shelf>'. Tap to edit shelf for this book" once Goodreads
	// commits the change server-side. Without this check the function used
	// to report success even when the click happened on a slow / WAF-walled
	// page and never reached the backend (issues #217, #218). If in-place
	// polling times out we do one page reload and re-poll: sometimes the
	// backend committed but the SPA never rerendered the button.
	if err := verifyShelf(b, label); err != nil {
		b.Log.Record("verify_reload", map[string]any{"url": url, "reason": "in-place verify timed out"}, nil)
		b.Page.MustNavigate(url)
		b.Page.MustWaitStable()
		if err2 := verifyShelf(b, label); err2 != nil {
			saveDebugArtifacts(b)
			return result, err2
		}
	}

	// A book that was on no shelf is added today; one that was moved keeps
	// the day it first went on a shelf (best effort: read from its review page).
	if result.PreviousShelf == "" {
		result.DateAdded = time.Now().Format("2006-01-02")
	} else {
		result.DateAdded = b.dateAdded(bookID)
	}
	return result, b.SaveCookies()
}

// openDialogAndSelect opens the shelf-picker dialog and clicks the option whose
// aria-label equals `targetLabel`. Both steps are wrapped in a retry loop
// because they are racy against React hydration on the Goodreads book page:
//
//   - The chevron button exists in the server-rendered HTML, but its onClick
//     handler is attached asynchronously by React after hydration. A click
//     that lands before hydration fires no dialog — no error, no visible
//     effect — and the caller times out looking for shelf options that never
//     rendered (issue #234, reproduced with an interaction log showing
//     click_dialog_opener ok=true followed by shelf_option_js_fallback
//     found=false 16s later).
//   - MustWaitStable + a fixed sleep doesn't cover this because the network
//     goes idle before React finishes attaching handlers.
//
// The loop treats "target option visible" as the ground truth that the dialog
// actually opened, and re-clicks the chevron up to `dialogOpenAttempts` times
// if it doesn't. Clicking a closed chevron is idempotent (opens the dialog);
// this loop does NOT re-click a chevron whose dialog is already open, because
// that would toggle the dialog closed — the poll inside each attempt clicks
// the target option as soon as it appears, ending the attempt.
//
// Falls back to the main WTR/edit button on the FIRST attempt only if the
// chevron isn't clickable at all (some layouts render only the main button).
// Falls back to the broad JS text-content matcher as a last resort so a
// Goodreads DOM shift on the option aria-label doesn't wedge the whole flow.
func openDialogAndSelect(b *Browser, alreadyShelved bool, targetLabel string) error {
	chevronSelectors := []string{
		`button[aria-label="Tap to choose a shelf for this book"]`,
		`button[aria-label*="edit shelf choice" i]`,
	}
	optionSelector := shelfSelectorFor(targetLabel)

	// Give React a moment to hydrate before the first click. On a fresh
	// page load Goodreads' JS bundle can take a few hundred ms to attach
	// handlers; a small pre-click wait removes ~half the flake.
	time.Sleep(500 * time.Millisecond)

	const dialogOpenAttempts = 3
	const perAttemptOptionWait = optionWait

	var lastErr error
	for attempt := 1; attempt <= dialogOpenAttempts; attempt++ {
		_, chevErr := clickFirstVisible(b, chevronSelectors, openerWait)
		b.Log.Record("click_dialog_opener", map[string]any{
			"attempt":        attempt,
			"alreadyShelved": alreadyShelved,
		}, chevErr)
		if chevErr != nil {
			if attempt == 1 {
				b.Log.Record("dialog_opener_fallback", map[string]any{
					"reason": "no visible chevron, using main button",
				}, nil)
				if _, mainErr := clickFirstVisible(
					b,
					[]string{`button[aria-label*="Tap to edit shelf"]`, `button.Button--wtr`},
					openerWait,
				); mainErr != nil {
					return fmt.Errorf("could not click any shelf-opener button: %w", mainErr)
				}
			} else {
				lastErr = chevErr
				continue
			}
		}

		// Poll for the target option to actually render — its presence
		// proves the dialog opened. If it doesn't appear within
		// perAttemptOptionWait, the click didn't take effect; retry.
		if clicked := pollAndClickOption(b, optionSelector, perAttemptOptionWait); clicked {
			b.Log.Record("click_shelf_option", map[string]any{
				"label": targetLabel, "attempt": attempt,
			}, nil)
			return nil
		}
		b.Log.Record("dialog_open_retry", map[string]any{
			"attempt": attempt,
			"reason":  "target option did not appear",
		}, nil)
		lastErr = fmt.Errorf("dialog option %q did not appear after chevron click", targetLabel)
	}

	// Last resort: broad JS text-content matcher scoped to dialog/menu.
	// Same guard as before — we do NOT let this hit the main page WTR
	// button (issue #230 re-open).
	res, jsErr := b.Page.Eval(dialogShelfClickJS(targetLabel))
	jsFound := jsErr == nil && res != nil && res.Value.Bool()
	b.Log.Record("shelf_option_js_fallback", map[string]any{
		"label": targetLabel, "found": jsFound,
	}, jsErr)
	if jsFound {
		return nil
	}
	return lastErr
}

// pollAndClickOption polls the page for a visible element matching
// `selector` and clicks the first one it finds within `timeout`. Returns
// true if a click was dispatched successfully. Used by openDialogAndSelect
// to detect that the shelf dialog actually rendered — a straight
// b.Page.Timeout(...).Element() would wait for the element in the DOM
// but not verify it's visible/interactable, which matters here because
// the dialog markup can be pre-mounted but hidden.
func pollAndClickOption(b *Browser, selector string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		elems, err := b.Page.Elements(selector)
		if err == nil {
			for _, el := range elems {
				visible, verr := el.Visible()
				if verr != nil || !visible {
					continue
				}
				if clickErr := el.Click(proto.InputMouseButtonLeft, 1); clickErr == nil {
					return true
				}
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

// clickFirstVisible finds elements matching any of the given selectors,
// waits up to `timeout` for them to render, and clicks the first one that
// is visible + interactable. Returns the selector that actually clicked,
// or an error if no matching element became visible in time.
//
// Motivation: Goodreads renders duplicate desktop + mobile ButtonGroups
// and CSS-hides one per viewport. rod's Element().MustClick() picks
// whichever comes first in the DOM regardless of visibility, so it can
// deadlock trying to click a display:none button. This helper iterates
// with .Visible()/.Interactable() so we click the layout the user's
// browser would actually interact with — and rod's real synthesised
// pointer events then fire React handlers reliably (unlike raw
// element.click() from JS, which some Goodreads controls ignore).
func clickFirstVisible(b *Browser, selectors []string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	joined := strings.Join(selectors, ", ")
	// First wait for any matching element to render at all, so we don't
	// race a still-loading page.
	if _, err := b.Page.Timeout(timeout).Element(joined); err != nil {
		return "", fmt.Errorf("no element matched %q within %s: %w", joined, timeout, err)
	}
	for time.Now().Before(deadline) {
		for _, sel := range selectors {
			elems, err := b.Page.Elements(sel)
			if err != nil {
				continue
			}
			for _, el := range elems {
				visible, verr := el.Visible()
				if verr != nil || !visible {
					continue
				}
				if err := el.Click(proto.InputMouseButtonLeft, 1); err == nil {
					return sel, nil
				}
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	return "", fmt.Errorf("no visible element among selectors %q became clickable within %s", joined, timeout)
}

// dialogShelfClickJS scopes the JS text-content click to elements INSIDE
// an open shelf-picker dialog/menu, so we never accidentally click the
// main page's WTR button (which was the mis-match in issue #230's
// re-open). The Goodreads shelf dialog uses [role="menu"] / [role="dialog"]
// wrappers plus data-testids like "shelvesMenu"; scope the query there.
func dialogShelfClickJS(label string) string {
	return fmt.Sprintf(`() => {
		const label = %q;
		const lower = label.toLowerCase();
		const scopes = document.querySelectorAll(
			'[role="dialog"], [role="menu"], [data-testid*="helf"], ' +
			'[class*="ShelfDialog"], [class*="ShelvesDialog"]'
		);
		for (const scope of scopes) {
			const candidates = scope.querySelectorAll(
				'button, [role="menuitem"], [role="option"], label'
			);
			for (const el of candidates) {
				const al = (el.getAttribute('aria-label') || '').toLowerCase();
				const tc = el.textContent.trim().toLowerCase();
				if (al.includes(lower) || tc === lower || tc.includes(lower)) {
					el.click();
					return true;
				}
			}
		}
		return false;
	}`, label)
}

// derefString returns the value of s, or "" if s is nil. Used only to keep
// interaction-log details JSON-serialisable (a nil *string marshals to
// "null", which is fine but harder to eyeball in a bug report).
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// verifyShelf polls the page button's aria-label until it confirms the book
// is on `wantLabel`. Polls every 1s for up to 8s. Returns an error if the
// shelf state never matches — the caller should treat this as a failed
// shelf operation rather than a silent success.
func verifyShelf(b *Browser, wantLabel string) error {
	deadline := time.Now().Add(8 * time.Second)
	var last string
	for {
		el, err := b.Page.Timeout(2 * time.Second).Element(`button[aria-label*="Tap to edit shelf"]`)
		if err == nil {
			al, _ := el.Attribute("aria-label")
			if al != nil {
				last = parseShelvedAriaLabel(*al)
				b.Log.Record("verify_shelf_poll", map[string]any{
					"ariaLabel": *al, "parsed": last, "want": wantLabel,
				}, nil)
				if shelfLabelsMatch(last, wantLabel) {
					return nil
				}
			}
		} else {
			b.Log.Record("verify_shelf_poll", map[string]any{"want": wantLabel}, err)
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(1 * time.Second)
	}
	if last == "" {
		return fmt.Errorf("shelf operation could not be verified — button aria-label never read 'Shelved as ...'")
	}
	return fmt.Errorf("shelf operation appeared to land on %q, not %q", last, wantLabel)
}

// shelfLabelsMatch compares two shelf display names in a way that survives
// Goodreads shifting the aria-label's capitalisation or padding it with
// whitespace. The exact string match used previously flagged
// `Currently Reading` vs `currently reading` as a mismatch and made
// verifyShelf falsely report failure even when the shelf had actually
// changed (bug: "failed to add book to currently reading shelf").
func shelfLabelsMatch(got, want string) bool {
	return strings.EqualFold(strings.TrimSpace(got), strings.TrimSpace(want))
}

// _shelvedAriaLabelRE matches the post-action button's aria-label —
// "Shelved as 'Want to Read'. Tap to edit shelf for this book" — and
// captures the current shelf's display name.
var _shelvedAriaLabelRE = regexp.MustCompile(`Shelved as '([^']+)'`)

// parseShelvedAriaLabel returns the current shelf's display name from a
// shelf-button aria-label, or "" if the label doesn't indicate a shelved
// state. Issues #217 / #218.
func parseShelvedAriaLabel(label string) string {
	m := _shelvedAriaLabelRE.FindStringSubmatch(label)
	if m == nil {
		return ""
	}
	return m[1]
}

// MarkCurrentlyReading adds a book to the "currently-reading" shelf.
func MarkCurrentlyReading(b *Browser, bookID string) error {
	_, err := ShelveBook(b, bookID, "currently-reading")
	return err
}

// MarkRead adds a book to the "read" shelf.
func MarkRead(b *Browser, bookID string) error {
	_, err := ShelveBook(b, bookID, "read")
	return err
}
