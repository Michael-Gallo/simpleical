package test

import (
	_ "embed"
	"net/url"
	"strings"
	"testing"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed test_data/events/valid_attendee_multi_value_params.ical
var testAttendeeMultiValueParamsInput string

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
