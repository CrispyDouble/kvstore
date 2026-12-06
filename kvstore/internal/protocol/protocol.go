// Package protocol splits command lines into tokens and encodes tokens back
// into a single line. The same format is used for user input on STDIN and for
// records in the append-only log, so one parser serves both.
//
// Tokens are separated by whitespace. A token may be wrapped in double quotes
// to include spaces or be empty (""); inside quotes, Go-style backslash
// escapes such as \" \\ \n are understood.
package protocol

import (
	"errors"
	"strconv"
	"strings"
)

// ErrUnterminatedQuote is returned when a quoted token has no closing quote.
var ErrUnterminatedQuote = errors.New("unterminated quoted string")

// Split breaks a line into tokens.
func Split(line string) ([]string, error) {
	var tokens []string
	i := 0
	for {
		// Skip leading whitespace.
		for i < len(line) && isSpace(line[i]) {
			i++
		}
		if i >= len(line) {
			return tokens, nil
		}

		if line[i] == '"' {
			end, err := closingQuote(line, i)
			if err != nil {
				return nil, err
			}
			tok, err := strconv.Unquote(line[i : end+1])
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, tok)
			i = end + 1
			continue
		}

		start := i
		for i < len(line) && !isSpace(line[i]) {
			i++
		}
		tokens = append(tokens, line[start:i])
	}
}

// closingQuote returns the index of the quote that closes the one at start,
// skipping escaped characters.
func closingQuote(line string, start int) (int, error) {
	for j := start + 1; j < len(line); j++ {
		switch line[j] {
		case '\\':
			j++ // skip the escaped character
		case '"':
			return j, nil
		}
	}
	return 0, ErrUnterminatedQuote
}

// Join encodes tokens as one line that Split turns back into the same tokens.
// Every token is quoted so that spaces, empty strings and special characters
// survive a round trip.
func Join(tokens []string) string {
	var b strings.Builder
	for i, t := range tokens {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(strconv.Quote(t))
	}
	return b.String()
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}
