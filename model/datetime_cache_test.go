package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsCanonicalTZID(t *testing.T) {
	t.Parallel()
	for _, valid := range []string{"UTC", "EST5EDT", "America/New_York", "America/Argentina/Buenos_Aires", "Etc/GMT+5"} {
		assert.True(t, isCanonicalTZID(valid), valid)
	}
	for _, nonCanonical := range []string{
		"",
		"/",
		"/America/New_York",
		"America/New_York/",
		"America//New_York",
		"America/./New_York",
		"America/../America/New_York",
		"./UTC",
		"..",
		"America\\New_York",
	} {
		assert.False(t, isCanonicalTZID(nonCanonical), nonCanonical)
	}
}

func TestLoadTZIDDoesNotCacheAlternateSpellings(t *testing.T) {
	base := time.Date(2025, 1, 15, 9, 0, 0, 0, time.UTC)
	for _, spelling := range []string{"America/./New_York", "America//New_York", "America/././New_York"} {
		before := tzCacheSize.Load()
		got, err := NewLocalTZDateTime(base, spelling).Resolve(nil)
		// On systems where Go's tzdata loader accepts redundant path components,
		// Resolve still succeeds, but the spelling must never be stored in tzCache.
		if err == nil {
			assert.Equal(t, "2025-01-15T09:00:00-05:00", got.Format(time.RFC3339), spelling)
		}
		_, cached := tzCache.Load(spelling)
		assert.Falsef(t, cached, "alternate spelling %q must not be cached", spelling)
		assert.Equal(t, before, tzCacheSize.Load())
	}

	// Canonical spelling still caches and returns the same location instance.
	loc1, err := loadTZID("America/New_York")
	require.NoError(t, err)
	loc2, err := loadTZID("America/New_York")
	require.NoError(t, err)
	assert.Same(t, loc1, loc2)
}
