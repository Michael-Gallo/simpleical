package model_test

import (
	"testing"
	"time"

	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDateTimeResolve(t *testing.T) {
	t.Parallel()
	berlin, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	civil := func(value string) time.Time {
		parsed, err := time.Parse("2006-01-02T15:04:05", value)
		require.NoError(t, err)
		return parsed
	}

	testCases := []struct {
		name     string
		dateTime model.DateTime
		floating *time.Location
		expected string
	}{
		{"UTC", model.NewUTCDateTime(civil("2025-01-01T09:00:00")), berlin, "2025-01-01T09:00:00Z"},
		{"floating", model.NewFloatingDateTime(civil("2025-01-01T09:00:00")), berlin, "2025-01-01T09:00:00+01:00"},
		{"floating, nil location", model.NewFloatingDateTime(civil("2025-01-01T09:00:00")), nil, "2025-01-01T09:00:00Z"},
		{"DATE", model.NewDate(civil("2025-01-01T00:00:00")), berlin, "2025-01-01T00:00:00+01:00"},
		{"DATE, nil location", model.NewDate(civil("2025-01-01T00:00:00")), nil, "2025-01-01T00:00:00Z"},
		{"TZID in winter", model.NewLocalTZDateTime(civil("2025-01-01T09:00:00"), "America/New_York"), berlin, "2025-01-01T09:00:00-05:00"},
		{"TZID in summer", model.NewLocalTZDateTime(civil("2025-07-01T09:00:00"), "America/New_York"), nil, "2025-07-01T09:00:00-04:00"},
		{"TZID UTC", model.NewLocalTZDateTime(civil("2025-07-01T09:00:00"), "UTC"), nil, "2025-07-01T09:00:00Z"},

		// The first two results are the examples in RFC 5545 3.3.5. Berlin is
		// here because time.Date picks differently east and west of UTC.
		{"repeated, New York", model.NewLocalTZDateTime(civil("2007-11-04T01:30:00"), "America/New_York"), nil, "2007-11-04T01:30:00-04:00"},
		{"skipped, New York", model.NewLocalTZDateTime(civil("2007-03-11T02:30:00"), "America/New_York"), nil, "2007-03-11T03:30:00-04:00"},
		{"repeated, Berlin", model.NewLocalTZDateTime(civil("2023-10-29T02:30:00"), "Europe/Berlin"), nil, "2023-10-29T02:30:00+02:00"},
		{"skipped, Berlin", model.NewLocalTZDateTime(civil("2023-03-26T02:30:00"), "Europe/Berlin"), nil, "2023-03-26T03:30:00+02:00"},
		{"skipped day, Apia", model.NewLocalTZDateTime(civil("2011-12-30T23:00:00"), "Pacific/Apia"), nil, "2011-12-31T23:00:00+14:00"},

		// The edges of the repeated and skipped hours.
		{"last before repeated", model.NewLocalTZDateTime(civil("2007-11-04T00:59:59"), "America/New_York"), nil, "2007-11-04T00:59:59-04:00"},
		{"first repeated", model.NewLocalTZDateTime(civil("2007-11-04T01:00:00"), "America/New_York"), nil, "2007-11-04T01:00:00-04:00"},
		{"first after repeated", model.NewLocalTZDateTime(civil("2007-11-04T02:00:00"), "America/New_York"), nil, "2007-11-04T02:00:00-05:00"},
		{"last before skipped", model.NewLocalTZDateTime(civil("2007-03-11T01:59:59"), "America/New_York"), nil, "2007-03-11T01:59:59-05:00"},
		{"first skipped", model.NewLocalTZDateTime(civil("2007-03-11T02:00:00"), "America/New_York"), nil, "2007-03-11T03:00:00-04:00"},
		{"first after skipped", model.NewLocalTZDateTime(civil("2007-03-11T03:00:00"), "America/New_York"), nil, "2007-03-11T03:00:00-04:00"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			instant, err := tc.dateTime.Resolve(tc.floating)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, instant.Format(time.RFC3339))
		})
	}
}

func TestDateTimeResolveErrors(t *testing.T) {
	t.Parallel()
	_, err := model.DateTime{}.Resolve(nil)
	require.Error(t, err)
	require.NotErrorIs(t, err, model.ErrUnknownTimeZone)

	for _, tzid := range []string{"W. Europe Standard Time", "Local", "localtime", "", "../UTC", "/etc/localtime"} {
		_, err := model.NewLocalTZDateTime(time.Now(), tzid).Resolve(nil)
		require.ErrorIs(t, err, model.ErrUnknownTimeZone)
		require.ErrorContains(t, err, tzid)
	}
}

func TestDateTimeResolveCachedZeroAllocs(t *testing.T) {
	dt := model.NewLocalTZDateTime(time.Date(2025, 1, 15, 9, 0, 0, 0, time.UTC), "America/New_York")
	_, err := dt.Resolve(nil)
	require.NoError(t, err)

	allocs := testing.AllocsPerRun(100, func() {
		if _, err := dt.Resolve(nil); err != nil {
			panic(err)
		}
	})
	assert.Zero(t, allocs)
}
