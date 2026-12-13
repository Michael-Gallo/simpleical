package ical

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Tracking single-occurrence properties runs on every content line, so it must
// not allocate unless it reports a duplicate.
func TestSeenPropertiesDoesNotAllocate(t *testing.T) {
	ids := []propID{propUID, propSequence, propSummary, propAttendee, propXExtension}
	var seen seenProperties
	allocs := testing.AllocsPerRun(100, func() {
		seen.begin(stateEvent)
		for _, id := range ids {
			if _, err := seen.markID(stateEvent, id); err != nil {
				panic(err)
			}
		}
	})
	assert.Zero(t, allocs)
}

func TestSeenPropertiesResetsPerComponent(t *testing.T) {
	var seen seenProperties
	seen.begin(stateEvent)
	_, err := seen.markID(stateEvent, propSequence)
	require.NoError(t, err)
	seen.begin(stateAlarm)
	_, err = seen.markID(stateAlarm, propDescription)
	require.NoError(t, err)
	seen.begin(stateAlarm)
	_, err = seen.markID(stateAlarm, propDescription)
	require.NoError(t, err, "each alarm starts empty")
	_, err = seen.markID(stateEvent, propSequence)
	require.Error(t, err, "the event survives its alarms")
	seen.begin(stateEvent)
	_, err = seen.markID(stateEvent, propSequence)
	require.NoError(t, err, "each event starts empty")
	_, err = seen.markID(stateEvent, propContact)
	require.NoError(t, err)
	_, err = seen.markID(stateEvent, propContact)
	require.NoError(t, err, "CONTACT may repeat in a VEVENT")
}
