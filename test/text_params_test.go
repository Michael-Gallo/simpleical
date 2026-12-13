package test

import (
	_ "embed"
	"strings"
	"testing"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	//go:embed test_data/calendar/valid_text_params.ical
	testTextParamsInput string
	//go:embed test_data/events/invalid_display_alarm_empty_description.ical
	testDisplayAlarmEmptyDescriptionInput string
	//go:embed test_data/events/valid_audio_alarm_empty_description.ical
	testAudioAlarmEmptyDescriptionInput string
)

func TestTextParams(t *testing.T) {
	calendar, err := ical.ReadSingle(strings.NewReader(testTextParamsInput))
	require.NoError(t, err)

	event := calendar.Events[0]
	assert.Equal(t, model.TextValue{
		Value: "Summary", Language: "en", OtherParams: map[string]string{"X-COLOR": "red"},
	}, event.Summary)
	assert.Equal(t, []model.TextValue{
		{Value: "One", OtherParams: map[string]string{"X-FIRST": "1"}},
		{Value: "Two", OtherParams: map[string]string{"X-SECOND": "2"}},
		{Value: "Three"},
	}, event.Comment)
	assert.Equal(t, []model.TextValue{{
		Value: "Jim, ABC", Language: "en", Altrep: "CID:part1@example.com", OtherParams: map[string]string{"X-ROLE": "boss"},
	}}, event.Contacts)
	assert.Equal(t, []model.RelatedToValue{{
		Value: "2@example.com", RelType: "SIBLING", OtherParams: map[string]string{"X-WHY": "because"},
	}}, event.Related)

	alarm := event.Alarms[0]
	assert.Equal(t, model.TextValue{
		Value: "Line one\nLine two", Language: "en", OtherParams: map[string]string{"X-BODY": "1"},
	}, alarm.Description)
	assert.Equal(t, model.TextValue{Value: "Soon; be ready", Language: "en"}, alarm.Summary)

	contact := model.TextValue{Value: "Jim, ABC", Language: "en"}
	assert.Equal(t, []model.TextValue{contact}, calendar.Todos[0].Contacts)
	assert.Equal(t, []model.TextValue{contact}, calendar.Journals[0].Contacts)
	assert.Equal(t, contact, calendar.FreeBusys[0].Contact)

	assert.Equal(t, []model.TextValue{
		{Value: "Eastern, Standard", Language: "en"},
		{Value: "HNE", Language: "fr", OtherParams: map[string]string{"X-SHORT": "1"}},
	}, calendar.TimeZones[0].Standard[0].TimeZoneName)
}

// An empty DESCRIPTION counts as absent in an alarm, even when it has parameters.
func TestAlarmEmptyDescription(t *testing.T) {
	_, err := ical.ReadSingle(strings.NewReader(testDisplayAlarmEmptyDescriptionInput))
	require.ErrorIs(t, err, icalerr.ErrMissingAlarmDescriptionForDisplay)

	_, err = ical.ReadSingle(strings.NewReader(testAudioAlarmEmptyDescriptionInput))
	require.NoError(t, err)
}
