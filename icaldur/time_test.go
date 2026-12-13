package icaldur

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseIcalTime(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		want        time.Time
		expectError bool
	}{
		{
			name:        "Valid time with Z",
			input:       "20250928T183000Z",
			want:        time.Date(2025, 9, 28, 18, 30, 0, 0, time.UTC),
			expectError: false,
		},
		{
			name:        "Valid time without Z",
			input:       "20240101T000000",
			want:        time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
			expectError: false,
		},
		{
			name:        "UTC end of 2023",
			input:       "20231231T235959Z",
			want:        time.Date(2023, 12, 31, 23, 59, 59, 0, time.UTC),
			expectError: false,
		},
		{
			name:        "Y2K noon UTC",
			input:       "20000101T120000Z",
			want:        time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC),
			expectError: false,
		},
		{
			name:        "Invalid time with Z",
			input:       "20250928T1830Z",
			expectError: true,
		},
		{
			name:        "Invalid date February 31st",
			input:       "20250231T183000Z",
			expectError: true,
		},
		{
			name:        "valid leap year February 29th",
			input:       "20240229T183000Z",
			want:        time.Date(2024, 2, 29, 18, 30, 0, 0, time.UTC),
			expectError: false,
		},

		{
			name:        "Signed date digits",
			input:       "2026+1+1T010101Z",
			expectError: true,
		},
		{
			name:        "Signed time digits",
			input:       "20260101T+1-0+1Z",
			expectError: true,
		},
		{
			name:        "Invalid Format",
			input:       "2025-09-28T18:30:00Z",
			expectError: true,
		},
		{
			name:        "Empty input",
			input:       "",
			expectError: true,
		},
		{
			name:        "Invalid input",
			input:       "invalid",
			expectError: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ParseIcalTime(test.input)
			if test.expectError {
				require.Error(t, err, "expected error for input: %s", test.input)
				return
			}
			require.NoError(t, err, "unexpected error for input: %s", test.input)
			assert.Equal(t, test.want, got, "mismatch for input: %s", test.input)
		})
	}
}

func TestParseIcalDate(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		want        time.Time
		expectError bool
	}{
		{
			name:  "Valid date",
			input: "19971102",
			want:  time.Date(1997, 11, 2, 0, 0, 0, 0, time.UTC),
		},
		{
			name:  "Leap day",
			input: "20240229",
			want:  time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC),
		},
		{
			name:        "Invalid February 31st",
			input:       "20250231",
			expectError: true,
		},
		{
			name:        "Too short",
			input:       "1997110",
			expectError: true,
		},
		{
			name:        "DATE-TIME rejected",
			input:       "19971102T000000Z",
			expectError: true,
		},
		{
			name:        "Empty input",
			input:       "",
			expectError: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseIcalDate(test.input)
			if test.expectError {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, Temporal{Form: FormDate, Time: test.want}, got)
		})
	}
}

func TestParseIcalTimeOrDate(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		valueType   string
		want        time.Time
		expectError bool
	}{
		{
			name:      "DATE value type",
			input:     "20070628",
			valueType: valueTypeDate,
			want:      time.Date(2007, 6, 28, 0, 0, 0, 0, time.UTC),
		},
		{
			name:      "DATE value type lowercase",
			input:     "20070628",
			valueType: "date",
			want:      time.Date(2007, 6, 28, 0, 0, 0, 0, time.UTC),
		},
		{
			name:      "DATE value type mixed case",
			input:     "20070628",
			valueType: "Date",
			want:      time.Date(2007, 6, 28, 0, 0, 0, 0, time.UTC),
		},
		{
			name:      "DATE-TIME when value type empty",
			input:     "20250928T183000Z",
			valueType: "",
			want:      time.Date(2025, 9, 28, 18, 30, 0, 0, time.UTC),
		},
		{
			name:      "DATE-TIME when value type DATE-TIME",
			input:     "20250928T183000Z",
			valueType: "DATE-TIME",
			want:      time.Date(2025, 9, 28, 18, 30, 0, 0, time.UTC),
		},
		{
			name:        "DATE-TIME rejected as DATE",
			input:       "20250928T183000Z",
			valueType:   valueTypeDate,
			expectError: true,
		},
		{
			name:        "DATE rejected as DATE-TIME",
			input:       "20070628",
			valueType:   "",
			expectError: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ParseIcalTimeOrDate(test.input, test.valueType)
			if test.expectError {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestParseIcalLocalTime(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		want        time.Time
		expectError error
	}{
		{
			name:  "Valid local time",
			input: "20240101T020000",
			want:  time.Date(2024, 1, 1, 2, 0, 0, 0, time.UTC),
		},
		{
			name:        "UTC designator rejected",
			input:       "20240101T020000Z",
			expectError: ErrLocalTimeRequired,
		},
		{
			name:        "Invalid format",
			input:       "invalid",
			expectError: ErrInvalidTimeFormat,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ParseIcalLocalTime(test.input)
			if test.expectError != nil {
				require.ErrorIs(t, err, test.expectError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestParseUTCOffset(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		want        string
		expectError error
	}{
		{name: "Valid negative offset", input: "-0500", want: "-0500"},
		{name: "Valid positive offset", input: "+0100", want: "+0100"},
		{name: "Valid with seconds", input: "+010030", want: "+010030"},
		{name: "Positive zero allowed", input: "+0000", want: "+0000"},
		{name: "Negative zero rejected", input: "-0000", expectError: ErrInvalidUTCOffset},
		{name: "Negative zero with seconds rejected", input: "-000000", expectError: ErrInvalidUTCOffset},
		{name: "Non-digit rejected", input: "+-050", expectError: ErrInvalidUTCOffset},
		{name: "Signed digit group rejected", input: "+-500", expectError: ErrInvalidUTCOffset},
		{name: "Hour out of range", input: "+2400", expectError: ErrInvalidUTCOffset},
		{name: "Minute out of range", input: "+0560", expectError: ErrInvalidUTCOffset},
		{name: "Wrong length", input: "+050", expectError: ErrInvalidUTCOffset},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ParseUTCOffset(test.input)
			if test.expectError != nil {
				require.ErrorIs(t, err, test.expectError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func BenchmarkParseIcalTime(b *testing.B) {
	times := []string{
		"20250928T183000Z",
		"20240101T000000Z",
		"20231231T235959Z",
		"20000101T120000",
	}
	for b.Loop() {
		for _, t := range times {
			_, err := ParseIcalTime(t)
			if err != nil {
				b.Fatal(err)
			}
		}
	}
}
