package test

import (
	_ "embed"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	//go:embed test_data/events/valid_alarm_rfc9074_properties.ical
	testAlarmRFC9074PropertiesInput string
	//go:embed test_data/events/invalid_alarm_event_property.ical
	testAlarmEventPropertyInput string
)

func TestAlarmAcceptsRFC9074Properties(t *testing.T) {
	calendars, err := ical.Read(strings.NewReader(testAlarmRFC9074PropertiesInput))
	require.NoError(t, err)

	trigger := -15 * time.Hour
	// The fixture's second alarm has a UID and an unrecognized ACTION, so it is ignored.
	assert.Equal(t, []model.Alarm{
		{
			Action:  model.AlarmActionAudio,
			Trigger: model.Trigger{Duration: &trigger, Related: model.TriggerRelatedStart},
			Attach:  []model.Attachment{{Value: model.AttachValueURI, URI: &url.URL{Path: "Basso"}}},
			XProp: []model.ExtensionProperty{
				{Name: "X-WR-ALARMUID", Value: "00000000-0000-4000-8000-000000000001"},
				{Name: "X-APPLE-DEFAULT-ALARM", Value: "TRUE"},
			},
			IANAProp: []model.ExtensionProperty{
				{Name: "UID", Value: "00000000-0000-4000-8000-000000000001"},
				{Name: "ACKNOWLEDGED", Value: "19970101T090000Z"},
				{
					Name:   "RELATED-TO",
					Value:  "00000000-0000-4000-8000-000000000002",
					Params: map[string]string{"RELTYPE": "SNOOZE"},
				},
			},
		},
	}, calendars[0].Events[0].Alarms)
}

func TestAlarmRejectsEventProperty(t *testing.T) {
	_, err := ical.Read(strings.NewReader(testAlarmEventPropertyInput))
	require.ErrorIs(t, err, icalerr.ErrPropertyNotAllowedInAlarm)
}
