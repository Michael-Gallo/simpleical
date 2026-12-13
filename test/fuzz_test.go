package test

import (
	"bytes"
	"embed"
	"io/fs"
	"strings"
	"testing"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/stretchr/testify/require"
)

//go:embed test_data
var fuzzSeeds embed.FS

// FuzzRead feeds arbitrary input to both parser modes, starting from every fixture.
// Besides not panicking, Read must return either calendars or an error, and
// must not care whether lines end in LF or CRLF.
func FuzzRead(f *testing.F) {
	err := fs.WalkDir(fuzzSeeds, "test_data", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fuzzSeeds.ReadFile(path)
		f.Add(data)
		return err
	})
	require.NoError(f, err)

	f.Fuzz(func(t *testing.T, data []byte) {
		calendars, err := ical.Read(bytes.NewReader(data))
		if err != nil {
			require.Nil(t, calendars)
		} else {
			require.NotEmpty(t, calendars)
		}

		recovered, problems, fatal := ical.ReadLenient(bytes.NewReader(data))
		if err == nil {
			require.NoError(t, fatal)
			require.Empty(t, problems)
			require.Len(t, recovered, len(calendars))
		} else {
			require.True(t, fatal != nil || len(problems) > 0, "lenient parser silently accepted invalid input")
		}

		if bytes.ContainsRune(data, '\r') {
			return
		}
		crlf := strings.ReplaceAll(string(data), "\n", "\r\n")
		crlfCalendars, crlfErr := ical.Read(strings.NewReader(crlf))
		require.Equal(t, err == nil, crlfErr == nil, "LF error %v, CRLF error %v", err, crlfErr)
		require.Len(t, crlfCalendars, len(calendars))
	})
}
