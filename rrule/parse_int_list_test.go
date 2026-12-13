package rrule

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseIntList(t *testing.T) {
	t.Run("BYWEEKNO", func(t *testing.T) {
		tests := []struct {
			name        string
			input       string
			want        []int
			expectError error
		}{
			{
				name:  "single positive value",
				input: "20",
				want:  []int{20},
			},
			{
				name:  "explicit positive sign",
				input: "+1",
				want:  []int{1},
			},
			{
				name:  "multiple values with explicit positive sign",
				input: "+1,-2,+53",
				want:  []int{1, -2, 53},
			},
			{
				name:  "single negative value",
				input: "-2",
				want:  []int{-2},
			},
			{
				name:  "multiple comma-separated values",
				input: "1,-2,53",
				want:  []int{1, -2, 53},
			},
			{
				name:  "minimum allowed negative value",
				input: "-53",
				want:  []int{-53},
			},
			{
				name:        "zero is rejected",
				input:       "0",
				expectError: errInvalidWeekno,
			},
			{
				name:        "zero in list is rejected",
				input:       "1,0,2",
				expectError: errInvalidWeekno,
			},
			{
				name:        "above max is rejected",
				input:       "54",
				expectError: errInvalidWeekno,
			},
			{
				name:        "far above max is rejected",
				input:       "130",
				expectError: errInvalidWeekno,
			},
			{
				name:        "below min is rejected",
				input:       "-54",
				expectError: errInvalidWeekno,
			},
			{
				name:        "non-numeric token is rejected",
				input:       "abc",
				expectError: strconv.ErrSyntax,
			},
			{
				name:        "empty input is rejected",
				input:       "",
				expectError: strconv.ErrSyntax,
			},
			{
				name:        "empty list element is rejected",
				input:       "1,,2",
				expectError: strconv.ErrSyntax,
			},
			{
				name:        "trailing comma is rejected",
				input:       "1,",
				expectError: strconv.ErrSyntax,
			},
			{
				name:        "bare minus is rejected",
				input:       "-",
				expectError: strconv.ErrSyntax,
			},
		}

		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				got, err := parseIntList(test.input, 1, 53, 2, signed, errInvalidWeekno)
				if test.expectError != nil {
					require.Error(t, err)
					require.ErrorContains(t, err, test.expectError.Error())
					assert.Nil(t, got)
					return
				}

				require.NoError(t, err)
				assert.Equal(t, test.want, got)
			})
		}
	})

	t.Run("BYSETPOS", func(t *testing.T) {
		tests := []struct {
			name        string
			input       string
			want        []int
			expectError error
		}{
			{
				name:  "single positive value",
				input: "3",
				want:  []int{3},
			},
			{
				name:  "explicit positive sign",
				input: "+366",
				want:  []int{366},
			},
			{
				name:  "multiple comma-separated values",
				input: "1,-1,366",
				want:  []int{1, -1, 366},
			},
			{
				name:  "minimum allowed negative value",
				input: "-366",
				want:  []int{-366},
			},
			{
				name:        "zero is rejected",
				input:       "0",
				expectError: errInvalidBySetPos,
			},
			{
				name:        "above max is rejected",
				input:       "367",
				expectError: errInvalidBySetPos,
			},
			{
				name:        "below min is rejected",
				input:       "-367",
				expectError: errInvalidBySetPos,
			},
		}

		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				got, err := parseIntList(test.input, 1, 366, 3, signed, errInvalidBySetPos)
				if test.expectError != nil {
					require.Error(t, err)
					require.ErrorContains(t, err, test.expectError.Error())
					assert.Nil(t, got)
					return
				}

				require.NoError(t, err)
				assert.Equal(t, test.want, got)
			})
		}
	})
}

func TestParseUnsignedIntList(t *testing.T) {
	got, err := parseIntList("0,15,59", 0, 59, 2, unsigned, errInvalidByMinute)
	require.NoError(t, err)
	assert.Equal(t, []int{0, 15, 59}, got)

	for _, input := range []string{"15,", "-1", "+1", ""} {
		_, err := parseIntList(input, 0, 59, 2, unsigned, errInvalidByMinute)
		require.ErrorIs(t, err, strconv.ErrSyntax, input)
	}
}
