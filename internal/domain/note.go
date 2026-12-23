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
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if subject == "" {
		return Note{}, fmt.Errorf("a note needs a subject")
	}
	if n := utf8.RuneCountInString(text); n == 0 || n > maxNote || !utf8.ValidString(text) {
		return Note{}, fmt.Errorf("a note needs 1 to %d characters; this has %d", maxNote, n)
	}
	// Notes are shown in a terminal, which control characters could take over.
	if strings.ContainsFunc(strings.ReplaceAll(text, "\n", ""), hidden) || strings.ContainsFunc(source, hidden) {
		return Note{}, fmt.Errorf("a note cannot hold control characters")
	}
	u, err := url.Parse(source)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return Note{}, fmt.Errorf("a note needs the web address of its source, starting with https://")
	}
	return Note{subject, text, source, made}, nil
}

// hidden reports characters that do not show, or that reorder those around them.
func hidden(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }

// Subject returns the ticker, or the market, that the note is about.
func (n Note) Subject() string { return n.subject }

// Text returns what was found.
func (n Note) Text() string { return n.text }

// Source returns the web address where it was found.
func (n Note) Source() string { return n.source }

// Made returns the day of the note.
func (n Note) Made() Date { return n.made }
