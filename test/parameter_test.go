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

//go:embed test_data/events/valid_lowercase_param_values.ical
var testLowercaseParamValuesInput string

func TestParamValuesCaseInsensitive(t *testing.T) {
	calendars, err := ical.Read(strings.NewReader(testLowercaseParamValuesInput))
	require.NoError(t, err)

	event := calendars[0].Events[0]
	assert.Equal(t, "THISANDFUTURE", event.RecurrenceIDRange)
	assert.Equal(t, []model.Attachment{
		{Value: model.AttachValueBinary, Encoding: model.EncodingBase64, Binary: "AAAA"},
		{
			Value: model.AttachValueURI,
			URI:   &url.URL{Scheme: "https", Host: "example.com", Path: "/report.pdf"},
		},
	}, event.Attach)
}
