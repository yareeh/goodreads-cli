# goodreads-cli

[![CI](https://github.com/yareeh/goodreads-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/yareeh/goodreads-cli/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/yareeh/goodreads-cli/graph/badge.svg)](https://codecov.io/gh/yareeh/goodreads-cli)
[![Go](https://img.shields.io/github/go-mod/go-version/yareeh/goodreads-cli)](https://go.dev)
[![Release](https://img.shields.io/github/v/release/yareeh/goodreads-cli)](https://github.com/yareeh/goodreads-cli/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Report Card](https://goreportcard.com/badge/github.com/yareeh/goodreads-cli)](https://goreportcard.com/report/github.com/yareeh/goodreads-cli)
[![Built for AI Agents](https://img.shields.io/badge/built%20for-AI%20agents-blueviolet)](https://github.com/yareeh/goodreads-cli)

A command-line interface for Goodreads. Uses browser automation (rod) for login and shelf operations, and plain HTTP for search.

## Installation

### Homebrew (macOS/Linux)

```bash
brew install yareeh/tap/goodreads-cli
```

### Go install

```bash
go install github.com/yareeh/goodreads-cli@latest
```

### Binary download

Download pre-built binaries from the [Releases](https://github.com/yareeh/goodreads-cli/releases) page.

## Setup

1. **Linux only** — install Chromium dependencies:
   ```bash
   sudo apt install -y libnss3 libatk1.0-0 libatk-bridge2.0-0 libcups2 libxdamage1 \
     libxrandr2 libgbm1 libpango-1.0-0 libcairo2 libasound2 libxcomposite1 \
     libxfixes3 libxkbcommon0 libdrm2 libatspi2.0-0
   ```
   On macOS these are included with Chrome or downloaded automatically by rod.

2. Create `~/.goodreads-cli.yaml` with your Goodreads (Amazon) credentials:
   ```yaml
   email: you@example.com
   password: yourpassword
   ```

## Usage

### Login

```
./goodreads login
```

Launches a headless browser, navigates through Amazon's OpenID login flow, and saves the session to `~/.goodreads-cli-session`.

### Search

```
./goodreads search "project hail mary"
```

Searches Goodreads and displays results as a table with book IDs, titles, and authors. Works without login.

### Add to shelf

```
./goodreads shelf 55145261 --shelf want-to-read
./goodreads shelf 55145261 --shelf currently-reading
./goodreads shelf 55145261 --shelf read
./goodreads shelf 55145261 --shelf ebook
```

```

`want-to-read`, `currently-reading` and `read` are the reading-status
shelves. Any other name must be one of your own Goodreads shelves (matched
case-insensitively); a name you don't have is an error, so a typo never
creates a new shelf. Create new shelves on Goodreads first. The command
succeeds only once the book is listed on the target shelf.

A book that is **already on the target shelf is a success**, not an error: nothing is clicked and the
command says when it was added (`Already on 'want-to-read' (added 2018-03-04)`). A book on another
reading-status shelf is moved (`Moved from 'Want to Read' to 'currently-reading' (added 2018-03-04)`);
a book on no shelf is added (`Added to 'want-to-read'`). "Added" is the day the book first went on any
of your shelves, read from your review page's Reading Progress timeline (best effort: when it cannot be
read the date is left out; the shelving itself is never failed by it).

Slow pages are tolerated: the shelf button is waited for up to 15-20 s, and a failed shelving is
tried once more after reloading the book page (if the first click had landed after all, the second
look finds the book already on the shelf).

`--json` prints one object on stdout (progress goes to stderr), for scripts:

```
{"book_id":"35412097","shelf":"want-to-read","already_shelved":true,"date_added":"2018-03-04"}
```

`previous_shelf` (display name, e.g. `Want to Read`) is present when the book was moved. `new` and
`finished` take `--json` too.

### Start reading a book

```
./goodreads new 55145261
```

Shortcut for adding a book to the `currently-reading` shelf.

### Finish a book

```
./goodreads finished 55145261
```

Shortcut for adding a book to the `read` shelf.

### Remove a book from your shelves

```
./goodreads remove 55145261
```

Takes the book off every shelf. This also clears its rating, review and reading activity on Goodreads. A book that is on no shelf is left alone.

### Reply to a discussion topic

```
./goodreads post-reply 1585066 --message "Hello from the CLI!"
./goodreads post-reply 1585066 --message "Check out this book" --book 55145261
./goodreads post-reply 1585066 --message "Great author" --author 513351
```

Posts a reply to an existing discussion topic. The argument is the topic ID from the URL (e.g. `goodreads.com/topic/show/1585066`). Use `--book` or `--author` to add a reference link.

### Create a new discussion topic

```
./goodreads post-topic \
  --url "https://www.goodreads.com/topic/new?context_id=220-group&context_type=Group&topic[folder_id]=120471" \
  --subject "My topic title" \
  --message "The body of the topic"
./goodreads post-topic \
  --url "https://www.goodreads.com/topic/new?context_id=220-group&context_type=Group&topic[folder_id]=120471" \
  --subject "Book recommendation" \
  --message "You should read this" \
  --book 55145261
```

Creates a new topic in a group. The `--url` is the full new-topic URL from Goodreads (copy it from the "New topic" link in the group). Use `--book` or `--author` to add a reference link.

## Debugging

Add `--no-headless` to any command to open a visible browser window:

```
./goodreads login --no-headless
./goodreads shelf 55145261 --shelf want-to-read --no-headless
./goodreads post-reply 1585066 --message "test" --no-headless
```

This is useful for diagnosing issues (CAPTCHAs, 2FA prompts, changed page layouts). When any browser command fails, a debug screenshot is saved to `~/goodreads-cli-debug.png`.

## AI Agent Integration

This CLI is designed to be easily scriptable and can be used as a tool/skill by AI agents and automation frameworks. See [SKILL.md](SKILL.md) for the full agent reference including command documentation and common workflows like searching for a book by name and adding it to a shelf.

The CLI uses plain text output and standard exit codes, making it straightforward to integrate with any agent framework, shell script, or automation tool.

**Claude Code:** Add to `.claude/settings.json`:
```json
{ "skills": ["/path/to/goodreads-cli/SKILL.md"] }
```

**Other agents:** Point your agent's tool/skill config at `SKILL.md`, or include its contents in your system prompt.

## How it works

- **Search** uses Goodreads' JSON autocomplete endpoint (`/book/auto_complete?format=json`) via plain HTTP
- **Login** and **shelf operations** use [rod](https://github.com/go-rod/rod) for headless browser automation, since Goodreads routes login through Amazon's OpenID and shelf mutations go through Next.js/React internals
- Session cookies are persisted to `~/.goodreads-cli-session` so you only need to log in once
