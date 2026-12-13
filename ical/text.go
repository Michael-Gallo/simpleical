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

// unescapeText decodes RFC 5545 TEXT escapes: \\ \; \, \n \N.
// https://datatracker.ietf.org/doc/html/rfc5545#section-3.3.11
func unescapeText(s string) (string, error) {
	first := strings.IndexByte(s, '\\')
	if first < 0 {
		return s, nil
	}
	var b strings.Builder
	b.Grow(len(s))
	start := 0
	for idx := first; ; {
		if idx > start {
			b.WriteString(s[start:idx])
		}
		esc := idx + 1
		if esc >= len(s) {
			return "", icalerr.ErrInvalidTextEscape
		}
		switch s[esc] {
		case '\\', ';', ',':
			b.WriteByte(s[esc])
		case 'n', 'N':
			b.WriteByte('\n')
		default:
			return "", icalerr.ErrInvalidTextEscape
		}
		start = esc + 1
		rel := strings.IndexByte(s[start:], '\\')
		if rel < 0 {
			if start < len(s) {
				b.WriteString(s[start:])
			}
			return b.String(), nil
		}
		idx = start + rel
	}
}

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
// *field. When no backslash escapes exist (the common case), the entire list shares
// one backing string allocation and one slice growth.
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

	// Slow path: decode escapes while splitting on unescaped commas.
	// Build into a local slice header so *field stays unchanged if an escape is invalid.
	dst := slices.Grow(*field, bytes.Count(raw, []byte{','})+1)
	var b strings.Builder
	segStart := 0
	hasEscape := false
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\\' {
			if !hasEscape {
				b.Reset()
				b.Grow(len(raw) - segStart)
				if i > segStart {
					b.Write(raw[segStart:i])
				}
				hasEscape = true
			}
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
			continue
		}
		if raw[i] == ',' {
			if hasEscape {
				dst = append(dst, b.String())
				hasEscape = false
			} else {
				dst = append(dst, string(raw[segStart:i]))
			}
			segStart = i + 1
			continue
		}
		if hasEscape {
			b.WriteByte(raw[i])
		}
	}
	if hasEscape {
		dst = append(dst, b.String())
	} else {
		dst = append(dst, string(raw[segStart:]))
	}
	*field = dst
	return nil
}

// splitUnescapedComma splits a TEXT list on unescaped commas and decodes
// RFC 5545 TEXT escapes in the same pass. An escaped comma (\,) is data.
func splitUnescapedComma(s string) ([]string, error) {
	if s == "" {
		return nil, nil
	}
	var parts []string
	if err := appendTextListBytes(&parts, []byte(s)); err != nil {
		return nil, err
	}
	return parts, nil
}
