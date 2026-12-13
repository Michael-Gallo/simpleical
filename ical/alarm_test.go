package ical

import (
	"testing"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/require"
)

func TestIsKnownAlarmAction(t *testing.T) {
	for _, action := range []model.AlarmAction{model.AlarmActionAudio, model.AlarmActionDisplay, model.AlarmActionEmail} {
		require.True(t, isKnownAlarmAction(action))
	}
	require.False(t, isKnownAlarmAction(model.AlarmAction("X-SMS")))
	require.False(t, isKnownAlarmAction(""))
}

func TestParseTriggerRejectsRelatedOnAbsolute(t *testing.T) {
	_, err := parseTriggerBytes([]byte("19980101T050000Z"), paramList{
		{key: model.ParamRelated, val: string(model.TriggerRelatedEnd)},
	})
	require.ErrorIs(t, err, icalerr.ErrInvalidAlarmTrigger)
}

func TestParseTriggerAllowsRelatedEndOnDuration(t *testing.T) {
	trig, err := parseTriggerBytes([]byte("-PT15M"), paramList{
		{key: model.ParamRelated, val: string(model.TriggerRelatedEnd)},
	})
	require.NoError(t, err)
	require.NotNil(t, trig.Duration)
	require.Equal(t, model.TriggerRelatedEnd, trig.Related)
}
