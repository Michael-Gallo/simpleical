package ical

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// paramsFromMap converts a test map into a paramList.
func paramsFromMap(m map[string]string) paramList {
	if len(m) == 0 {
		return nil
	}
	ps := make(paramList, 0, len(m))
	for k, v := range m {
		ps = append(ps, paramKV{key: k, val: v})
	}
	return ps
}

func TestParseIcalLine(t *testing.T) {
	testCases := []struct {
		name                 string
		line                 string
		expectedPropertyName string
		expectedParams       map[string]string
		expectedValue        string
		expectedError        error
	}{
		{
			name:                 "Valid line",
			line:                 "DTSTART:20250928T183000Z",
			expectedPropertyName: "DTSTART",
			expectedParams:       nil,
			expectedValue:        "20250928T183000Z",
			expectedError:        nil,
		},
		{
			name:                 "Valid line with params",
			line:                 "DTSTART;VALUE=DATE:20250928",
			expectedPropertyName: "DTSTART",
			expectedParams:       map[string]string{"VALUE": "DATE"},
			expectedValue:        "20250928",
			expectedError:        nil,
		},
		{
			name:                 "Valid line with quote string",
			line:                 "ATTENDEE;ROLE=REQ-PARTICIPANT;SENT-BY=\"mailto:bob@example.com\";PARTSTAT=ACCEPTED;CN=Jane Doe:mailto:jdoe@example.com",
			expectedPropertyName: "ATTENDEE",
			expectedParams:       map[string]string{"ROLE": "REQ-PARTICIPANT", "SENT-BY": "mailto:bob@example.com", "PARTSTAT": "ACCEPTED", "CN": "Jane Doe"},
			expectedValue:        "mailto:jdoe@example.com",
			expectedError:        nil,
		},
		{
			name:                 "Address list parameter keeps its quotes",
			line:                 "ATTENDEE;DELEGATED-FROM=\"mailto:bob@example.com\":mailto:jdoe@example.com",
			expectedPropertyName: "ATTENDEE",
			expectedParams:       map[string]string{"DELEGATED-FROM": "\"mailto:bob@example.com\""},
			expectedValue:        "mailto:jdoe@example.com",
			expectedError:        nil,
		},
		{
			name:                 "valid Geo Line",
			line:                 "GEO:37.386013;-122.082932",
			expectedPropertyName: "GEO",
			expectedParams:       nil,
			expectedValue:        "37.386013;-122.082932",
			expectedError:        nil,
		},
	}
	var p parser
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, propertyName, params, value, err := p.parseContentLine([]byte(testCase.line))
			assert.Equal(t, testCase.expectedPropertyName, propertyName)
			assert.Equal(t, testCase.expectedParams, params.toMap())
			assert.Equal(t, testCase.expectedValue, string(value))
			assert.Equal(t, testCase.expectedError, err)
		})
	}
}

func TestFindUnquotedColonIndex(t *testing.T) {
	testCases := []struct {
		name          string
		line          string
		expectedIndex int
	}{
		{
			name:          "Valid line",
			line:          "DTSTART:20250928T183000Z",
			expectedIndex: 7,
		},
		{
			name:          "Valid line with quote string",
			line:          "\":\":",
			expectedIndex: 3,
		},
		{
			name:          "No colon",
			line:          "no colon here",
			expectedIndex: -1,
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			index := findUnquotedColonIndexBytes([]byte(testCase.line))
			assert.Equal(t, testCase.expectedIndex, index)
		})
	}
}

func TestParseFloat(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want float64
	}{
		{"0", 0},
		{"37.386013", 37.386013},
		{"-122.082932", -122.082932},
		{"+1.5", 1.5},
		{"1000000.0000001", 1000000.0000001},
	} {
		got, err := parseFloatBytes([]byte(tc.in))
		require.NoError(t, err, tc.in)
		assert.InDelta(t, tc.want, got, 1e-12, tc.in)
	}
	for _, invalid := range []string{"", "-", "+-1", "NaN", "Inf", "0x1p4", "1e2", "1_0", ".5", "5."} {
		_, err := parseFloatBytes([]byte(invalid))
		require.Error(t, err, invalid)
	}
}

func TestParseURIMatchesNetURL(t *testing.T) {
	inputs := []string{
		"mailto:jdoe@example.com",
		"MAILTO:dc@example.com",
		"MailTo:dc@example.com:8080",
		"mailto:user@example.com?subject=hello",
		"mailto:user@example.com#frag",
		"mailto:user%20name@example.com",
		"mailto://example.com/user",
		"mailto:",
		"mailto:bad\x00char@example.com",
		"https://example.com/path?a=1",
	}
	for _, in := range inputs {
		want, wantErr := url.Parse(in)
		got, gotErr := parseURIBytes([]byte(in))
		if wantErr != nil {
			require.Error(t, gotErr, in)
			continue
		}
		require.NoError(t, gotErr, in)
		assert.Equal(t, want, got, in)
	}
}
