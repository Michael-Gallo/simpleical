package ical

import (
	"testing"

	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Tracking single-occurrence properties runs on every content line, so it must
// not allocate unless it reports a duplicate.
func TestSeenPropertiesDoesNotAllocate(t *testing.T) {
	names := []string{model.PropUID, model.PropSequence, model.PropSummary, model.PropAttendee, "X-WR-CALNAME"}
	var seen seenProperties
	allocs := testing.AllocsPerRun(100, func() {
		seen.begin(stateEvent)
		for _, name := range names {
			if err := seen.mark(stateEvent, name); err != nil {
				panic(err)
			}
		}
	})
	assert.Zero(t, allocs)
}

func TestSeenPropertiesResetsPerComponent(t *testing.T) {
	var seen seenProperties
	seen.begin(stateEvent)
	require.NoError(t, seen.mark(stateEvent, model.PropSequence))
	seen.begin(stateAlarm)
	require.NoError(t, seen.mark(stateAlarm, model.PropDescription))
	seen.begin(stateAlarm)
	require.NoError(t, seen.mark(stateAlarm, model.PropDescription), "each alarm starts empty")
	require.Error(t, seen.mark(stateEvent, model.PropSequence), "the event survives its alarms")
	seen.begin(stateEvent)
	require.NoError(t, seen.mark(stateEvent, model.PropSequence), "each event starts empty")
	require.NoError(t, seen.mark(stateEvent, model.PropContact))
	require.NoError(t, seen.mark(stateEvent, model.PropContact), "CONTACT may repeat in a VEVENT")
}
