package test

import (
	_ "embed"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed test_data/lenient/invalid_lines_then_truncated.ical
var testLenientLinesThenTruncatedInput string

// chunkReader returns at most size bytes per Read.
type chunkReader struct {
	r    io.Reader
	size int
}

func (c chunkReader) Read(b []byte) (int, error) {
	return c.r.Read(b[:min(len(b), c.size)])
}

// failingReaders returns readers that yield input and then fail with errBoom, either
// together with the last bytes or on the read after them.
func failingReaders(input string) map[string]io.Reader {
	next := func() io.Reader {
		return io.MultiReader(strings.NewReader(input), errReader{err: errBoom})
	}
	return map[string]io.Reader{
		"error on next read":           next(),
		"error with data":              iotest.DataErrReader(next()),
		"one byte, error on next read": iotest.OneByteReader(next()),
		"one byte, error with data":    iotest.DataErrReader(iotest.OneByteReader(next())),
	}
}

// How a reader splits its input must not change the result, wherever the splits fall
// in a CRLF, a fold or a long line.
func TestReadLenientSameForAllReadSizes(t *testing.T) {
	longLines := strings.Replace(testValidCalendarFoldedLinesInput,
		"BEGIN:VEVENT", "X-LONG:"+strings.Repeat("a", 10_000)+"\n "+strings.Repeat("b", 10_000)+"\nBEGIN:VEVENT", 1)
	for name, input := range map[string]string{
		"folded lines":       testValidCalendarFoldedLinesInput,
		"long folded lines":  longLines,
		"full calendar":      testValidCalendarInput,
		"many problems":      testLenientManyProblemsInput,
		"empty line in fold": testLenientEmptyLineInFoldInput,
		"truncated":          testLenientLinesThenTruncatedInput,
	} {
		for ending, input := range map[string]string{"LF": input, "CRLF": strings.ReplaceAll(input, "\n", "\r\n")} {
			wantCalendars, wantProblems, wantErr := ical.ReadLenient(strings.NewReader(input))
			for _, size := range []int{1, 2, 3, 7, 64, 4095, 4096, 4097} {
				t.Run(fmt.Sprintf("%s %s %d", name, ending, size), func(t *testing.T) {
					calendars, problems, err := ical.ReadLenient(chunkReader{strings.NewReader(input), size})
					assert.Equal(t, wantErr, err)
					assert.Equal(t, wantProblems, problems)
					assert.Equal(t, wantCalendars, calendars)
				})
			}
		}
	}
}

// Only the problem on the line that may have been cut off is hidden.
func TestReadLenientIOErrorKeepsCompleteLineProblems(t *testing.T) {
	problems := []expectedProblem{
		{7, "VEVENT", "DTSTART", icalerr.ErrParseErrorInComponent},
		{8, "VEVENT", "SEQUENCE", icalerr.ErrParseErrorInComponent},
		{10, "VEVENT", "", icalerr.ErrInvalidPropertyLine},
	}
	beforeLine10, _, found := strings.Cut(testLenientLinesThenTruncatedInput, "NO COLON HERE")
	require.True(t, found)
	for _, tc := range []struct {
		name     string
		input    string
		problems []expectedProblem
	}{
		{"cut in a line", testLenientLinesThenTruncatedInput, problems},
		// The next line could have been a continuation of the last one.
		{"cut after a line", beforeLine10, problems[:1]},
		{"cut in a fold", strings.TrimSuffix(beforeLine10, "e\n"), problems[:1]},
		// The rest of the line may not have been empty.
		{"cut after a CR", beforeLine10 + "\r", problems[:1]},
	} {
		for name, reader := range failingReaders(tc.input) {
			t.Run(tc.name+", "+name, func(t *testing.T) {
				calendars, got, err := ical.ReadLenient(reader)
				require.ErrorIs(t, err, errBoom)
				assert.Empty(t, calendars)
				assertProblems(t, tc.problems, got)
			})
		}
	}
}

// Strict parsing returns whichever comes first in the input: an error on a complete
// line, or the reader's error.
func TestReadIOErrorAfterInvalidLine(t *testing.T) {
	beforeInvalid, _, found := strings.Cut(testLenientLinesThenTruncatedInput, " a date")
	require.True(t, found)
	read := map[string]func(io.Reader) error{
		"Read":       func(r io.Reader) error { _, err := ical.Read(r); return err },
		"ReadSingle": func(r io.Reader) error { _, err := ical.ReadSingle(r); return err },
	}
	for function, read := range read {
		for name, reader := range failingReaders(testLenientLinesThenTruncatedInput) {
			t.Run(function+", complete line, "+name, func(t *testing.T) {
				err := read(reader)
				var parseErr *ical.ParseError
				require.ErrorAs(t, err, &parseErr)
				assert.Equal(t, 7, parseErr.Line)
				assert.Equal(t, "DTSTART", parseErr.Property)
				assert.NotErrorIs(t, err, errBoom)
			})
		}
		for name, reader := range failingReaders(beforeInvalid) {
			t.Run(function+", cut line, "+name, func(t *testing.T) {
				err := read(reader)
				require.ErrorIs(t, err, errBoom)
				var parseErr *ical.ParseError
				assert.NotErrorAs(t, err, &parseErr)
			})
		}
	}
}

// Wherever the input is cut, when the reader returns its error does not matter.
func TestReadIOErrorTimingDoesNotMatter(t *testing.T) {
	for name, input := range map[string]string{
		"many problems":      testLenientManyProblemsInput,
		"empty line in fold": testLenientEmptyLineInFoldInput,
		"misplaced end":      testLenientMisplacedEndInput,
		"truncated":          testLenientLinesThenTruncatedInput,
		"byte order mark":    testCalendarBOMInput,
	} {
		t.Run(name, func(t *testing.T) {
			input = strings.ReplaceAll(strings.ReplaceAll(input, "\r\n", "\n"), "\n", "\r\n")
			for cut := range len(input) + 1 {
				type result struct{ calendars, problems, err, strictErr, singleErr any }
				var want *result
				const reference = "error on next read"
				run := func(reader string) *result {
					calendars, problems, err := ical.ReadLenient(failingReaders(input[:cut])[reader])
					_, strictErr := ical.Read(failingReaders(input[:cut])[reader])
					_, singleErr := ical.ReadSingle(failingReaders(input[:cut])[reader])
					return &result{calendars, problems, err, strictErr, singleErr}
				}
				want = run(reference)
				for reader := range failingReaders("") {
					require.Equal(t, want, run(reader), "%s, cut at byte %d", reader, cut)
				}
			}
		})
	}
}
