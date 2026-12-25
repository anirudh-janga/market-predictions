package domain

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Note is something a person or an agent found out about a company or the market, with
// where it was found. No forecast uses notes.
type Note struct {
	subject, text, source string
	made                  Date
}

const maxNote = 2000

// NewNote returns a note. The source is the web address of the page it comes from.
func NewNote(subject, text, source string, made Date) (Note, error) {
	if subject == "" {
		return Note{}, fmt.Errorf("a note needs a subject")
	}
	text, err := prose(text, maxNote)
	if err != nil {
		return Note{}, fmt.Errorf("a note %w", err)
	}
	u, err := url.Parse(source)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return Note{}, fmt.Errorf("a note needs the web address of its source, starting with https://")
	}
	return Note{subject, text, u.String(), made}, nil // which writes unusual characters as codes
}

// prose returns text that is safe to show in a terminal, or an error if it is empty or too
// long. The error continues a sentence that begins with what the text is.
func prose(text string, most int) (string, error) {
	text = strings.TrimSpace(strings.Map(plain, strings.ReplaceAll(text, "\r\n", "\n")))
	if n := utf8.RuneCountInString(text); n == 0 || n > most || !utf8.ValidString(text) {
		return "", fmt.Errorf("needs 1 to %d characters; this has %d", most, n)
	}
	return text, nil
}

// plain replaces characters that could take over the terminal that shows a note, or
// reorder the text around them. Copied text often has some that are harmless.
func plain(r rune) rune {
	switch {
	case r == '\n':
		return r
	case unicode.IsControl(r):
		return ' '
	case unicode.Is(unicode.Bidi_Control, r):
		return -1
	default:
		return r
	}
}

// Subject returns the ticker, or the market, that the note is about.
func (n Note) Subject() string { return n.subject }

// Text returns what was found.
func (n Note) Text() string { return n.text }

// Source returns the web address where it was found.
func (n Note) Source() string { return n.source }

// Made returns the day of the note.
func (n Note) Made() Date { return n.made }
