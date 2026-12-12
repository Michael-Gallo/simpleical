package test

import (
	_ "embed"
	"net/url"
	"strings"
	"testing"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	//go:embed test_data/events/valid_attendee_multi_value_params.ical
	testAttendeeMultiValueParamsInput string
	//go:embed test_data/events/invalid_attendee_member_unquoted.ical
	testAttendeeMemberUnquotedInput string
	//go:embed test_data/events/invalid_attendee_member_unquoted_list.ical
	testAttendeeMemberUnquotedListInput string
	//go:embed test_data/events/invalid_attendee_delegated_to_unquoted.ical
	testAttendeeDelegatedToUnquotedInput string
	//go:embed test_data/events/invalid_attendee_delegated_from_partly_quoted.ical
	testAttendeeDelegatedFromPartlyQuotedInput string
)

func TestAttendeeMultiValueQuotedParams(t *testing.T) {
	mailto := func(address string) *url.URL {
		return &url.URL{Scheme: "mailto", Opaque: address}
	}

	calendars, err := ical.Read(strings.NewReader(testAttendeeMultiValueParamsInput))
	require.NoError(t, err)
	assert.Equal(t, []model.Attendee{
		{
			CalAddress: mailto("janedoe@example.com"),
			Member:     []*url.URL{mailto("projectA@example.com"), mailto("projectB@example.com")},
		},
		{
			CalAddress:  mailto("jsmith@example.com"),
			DelegatedTo: []*url.URL{mailto("jdoe@example.com"), mailto("jqpublic@example.com")},
			RSVP:        true,
		},
		{
			CalAddress:    mailto("hcabot@example.com"),
			DelegatedFrom: []*url.URL{mailto("doe,jane@example.com"), mailto("bob@example.com")},
		},
		{
			CalAddress: mailto("iamboss@example.com"),
			Member:     []*url.URL{mailto("staff,all@example.com")},
		},
	}, calendars[0].Events[0].Attendees)
}

// MEMBER, DELEGATED-TO and DELEGATED-FROM take only DQUOTE-quoted addresses
// (RFC 5545 3.2.11, 3.2.5, 3.2.4), so an address without quotes is invalid.
func TestAttendeeAddressListParamsRequireQuotes(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"unquoted MEMBER", testAttendeeMemberUnquotedInput},
		{"unquoted MEMBER list", testAttendeeMemberUnquotedListInput},
		{"unquoted DELEGATED-TO", testAttendeeDelegatedToUnquotedInput},
		{"partly quoted DELEGATED-FROM", testAttendeeDelegatedFromPartlyQuotedInput},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ical.Read(strings.NewReader(test.input))
			require.ErrorIs(t, err, icalerr.ErrInvalidAttendee)
		})
	}
}
