package ical

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnescapeText(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "newline", input: `Line1\nLine2`, want: "Line1\nLine2"},
		{name: "uppercase N", input: `Line1\NLine2`, want: "Line1\nLine2"},
		{name: "comma", input: `A\,B`, want: "A,B"},
		{name: "semicolon", input: `A\;B`, want: "A;B"},
		{name: "backslash", input: `A\\B`, want: `A\B`},
		{name: "trailing escape", input: `A\`, wantErr: true},
		{name: "invalid escape", input: `\x`, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := unescapeTextBytes([]byte(tc.input))
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestAppendTextListBytes(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    []string
		wantErr bool
	}{
		{name: "escaped comma then separator", input: `A\,B,C`, want: []string{"A,B", "C"}},
		{name: "newline escape", input: `A\nB,C`, want: []string{"A\nB", "C"}},
		{name: "no escapes", input: `A,B`, want: []string{"A", "B"}},
		{name: "empty entries", input: `,A\,B,,`, want: []string{"", "A,B", "", ""}},
		{name: "escapes at entry edges", input: `\,A\;,plain,\\,\N`, want: []string{",A;", "plain", `\`, "\n"}},
		{name: "invalid escape", input: `A\x,B`, wantErr: true},
		{name: "invalid escape after valid entries", input: `A\,B,C,D\x`, wantErr: true},
		{name: "trailing escape", input: `A\`, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			parts := []string{"earlier"}
			err := appendTextListBytes(&parts, []byte(tc.input))
			if tc.wantErr {
				require.Error(t, err)
				assert.Equal(t, []string{"earlier"}, parts)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, append([]string{"earlier"}, tc.want...), parts)
		})
	}
}
