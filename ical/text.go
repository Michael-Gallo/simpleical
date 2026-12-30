// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package ical

import (
	"bytes"
	"slices"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icalerr"
)

// unescapeTextBytes decodes RFC 5545 TEXT escapes directly from bytes, allocating
// only once for the resulting string.
func unescapeTextBytes(raw []byte) (string, error) {
	first := bytes.IndexByte(raw, '\\')
	if first < 0 {
		return string(raw), nil
	}
	var b strings.Builder
	b.Grow(len(raw))
	start := 0
	for idx := first; ; {
		if idx > start {
			b.Write(raw[start:idx])
		}
		esc := idx + 1
		if esc >= len(raw) {
			return "", icalerr.ErrInvalidTextEscape
		}
		switch raw[esc] {
		case '\\', ';', ',':
			b.WriteByte(raw[esc])
		case 'n', 'N':
			b.WriteByte('\n')
		default:
			return "", icalerr.ErrInvalidTextEscape
		}
		start = esc + 1
		rel := bytes.IndexByte(raw[start:], '\\')
		if rel < 0 {
			if start < len(raw) {
				b.Write(raw[start:])
			}
			return b.String(), nil
		}
		idx = start + rel
	}
}

// appendTextListBytes splits an RFC 5545 comma-separated TEXT list directly into
// *field. The entire list shares one backing string allocation and one slice growth.
func appendTextListBytes(field *[]string, raw []byte) error {
	if len(raw) == 0 {
		return nil
	}
	if bytes.IndexByte(raw, '\\') < 0 {
		s := string(raw)
		dst := slices.Grow(*field, strings.Count(s, ",")+1)
		rest := s
		for {
			part, after, more := strings.Cut(rest, ",")
			dst = append(dst, part)
			if !more {
				*field = dst
				return nil
			}
			rest = after
		}
	}

	// Slow path: decode escapes while splitting on unescaped commas. All entries share
	// one buffer: decoding never lengthens the text, so b never reallocates.
	// Build into a local slice header so *field stays unchanged if an escape is invalid.
	dst := growForList(field, maxListLen(raw, 0))
	var b strings.Builder
	b.Grow(len(raw))
	entryStart := 0 // in b
	runStart := 0   // in raw, first byte not yet copied to b
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case ',':
			b.Write(raw[runStart:i])
			runStart = i + 1
			dst = append(dst, b.String()[entryStart:])
			entryStart = b.Len()
		case '\\':
			b.Write(raw[runStart:i])
			i++
			if i >= len(raw) {
				return icalerr.ErrInvalidTextEscape
			}
			switch raw[i] {
			case '\\', ';', ',':
				b.WriteByte(raw[i])
			case 'n', 'N':
				b.WriteByte('\n')
			default:
				return icalerr.ErrInvalidTextEscape
			}
			runStart = i + 1
		}
	}
	b.Write(raw[runStart:])
	*field = append(dst, b.String()[entryStart:])
	return nil
}
