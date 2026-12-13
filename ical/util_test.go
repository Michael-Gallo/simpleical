package ical

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			propertyName, params, value, err := parseIcalLineWithReusableMap(testCase.line, make(map[string]string))
			assert.Equal(t, testCase.expectedPropertyName, propertyName)
			assert.Equal(t, testCase.expectedParams, params)
			assert.Equal(t, testCase.expectedValue, value)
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
			index := findUnquotedColonIndex(testCase.line)
			assert.Equal(t, testCase.expectedIndex, index)
		})
	}
}

func TestParseFloat(t *testing.T) {
	for _, valid := range []string{"0", "37.386013", "-122.082932", "+1.5", "1000000.0000001"} {
		_, err := parseFloat(valid)
		require.NoError(t, err, valid)
	}
	for _, invalid := range []string{"", "-", "+-1", "NaN", "Inf", "0x1p4", "1e2", "1_0", ".5", "5."} {
		_, err := parseFloat(invalid)
		require.Error(t, err, invalid)
	}
}
