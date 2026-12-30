package ical

import (
	"slices"
	"time"

	"github.com/michael-gallo/simpleical/model"
	"github.com/michael-gallo/simpleical/rrule"
)

const (
	hoursPerDay = 24
	oneDay      = hoursPerDay * time.Hour
	// maxGapOnsets caps the onsets a VTIMEZONE may list before its gaps are
	// ignored, so many events in a huge zone cannot make validation quadratic.
	// VTIMEZONEs that cover a zone's whole history stay well below it.
	maxGapOnsets = 512
)

// localOrder orders local times that share a TZID by the instants they mean.
//
// Clock order is instant order except around a gap, the local times skipped when
// the UTC offset goes up. RFC 5545 3.3.5 reads a skipped time with the offset
// from before the gap, so at the 02:00 to 03:00 change 02:30 means 03:30, which
// is later than 03:15. A repeated time means its first occurrence, so going back
// does not disturb the order.
type localOrder struct {
	timeZones []model.TimeZone
	widest    int64  // seconds in the widest gap of any zone
	hours     uint32 // bit h is set if some gap includes local hour h
	// byTZID is built only once a pair may be at a gap. A nil zone is one
	// whose rules are not used.
	byTZID map[string]*model.TimeZone
}

// newLocalOrder summarizes the gaps of timeZones, without allocating, so that
// elapsed can dismiss most pairs without looking at the rules.
func newLocalOrder(timeZones []model.TimeZone) localOrder {
	order := localOrder{timeZones: timeZones}
	for i := range timeZones {
		for _, observances := range [...][]model.TimeZoneProperty{timeZones[i].Standard, timeZones[i].Daylight} {
			for j := range observances {
				observance := &observances[j]
				from, to, ok := observanceOffsets(observance)
				if !ok || to <= from {
					continue
				}
				order.addGap(observance.DTStart.Time, to-from)
				for k := range observance.Rdate {
					order.addGap(observance.Rdate[k].Time, to-from)
				}
			}
		}
	}
	return order
}

// addGap records the width and local hours of a gap that begins at onset.
func (o *localOrder) addGap(onset time.Time, width time.Duration) {
	o.widest = max(o.widest, int64(width/time.Second))
	sinceHour := onset.Sub(onset.Truncate(time.Hour))
	first := onset.Hour()
	for i := range min(int((sinceHour+width+time.Hour-1)/time.Hour), hoursPerDay) {
		o.hours |= 1 << ((first + i) % hoursPerDay)
	}
}

// elapsed returns the seconds from start to end, which have the same TZID. If the
// VTIMEZONE does not settle whether one is in a gap, it goes by the clock. It
// uses whole seconds because time.Time arithmetic is slow for ordinary pairs.
func (o *localOrder) elapsed(start, end *model.DateTime) int64 {
	const secondsPerHour, secondsPerDay = 3600, hoursPerDay * 3600
	startSeconds, endSeconds := start.Time.Unix(), end.Time.Unix()
	clock := endSeconds - startSeconds
	if max(clock, -clock) > o.widest {
		return clock
	}
	secondOfDay := min(startSeconds, endSeconds) % secondsPerDay
	if secondOfDay < 0 {
		secondOfDay += secondsPerDay // before 1970
	}
	if o.hours>>(secondOfDay/secondsPerHour)&1 == 0 {
		return clock
	}
	zone := o.zone(start.TZID)
	if zone == nil {
		return clock
	}
	if clock < 0 {
		return clock + int64(gapBetween(zone, end.Time, start.Time)/time.Second)
	}
	return clock - int64(gapBetween(zone, start.Time, end.Time)/time.Second)
}

// zone returns the VTIMEZONE for tzid, or nil if it is missing, defined twice or
// too large.
func (o *localOrder) zone(tzid string) *model.TimeZone {
	if o.byTZID == nil {
		o.byTZID = make(map[string]*model.TimeZone, len(o.timeZones))
		for i := range o.timeZones {
			zone := &o.timeZones[i]
			if _, duplicate := o.byTZID[zone.TimeZoneID]; duplicate || onsetCount(zone) > maxGapOnsets {
				zone = nil
			}
			o.byTZID[o.timeZones[i].TimeZoneID] = zone
		}
	}
	return o.byTZID[tzid]
}

// onsetCount returns how many onsets zone lists, counting each RRULE as one.
func onsetCount(zone *model.TimeZone) int {
	count := 0
	for _, observances := range [...][]model.TimeZoneProperty{zone.Standard, zone.Daylight} {
		for i := range observances {
			count += 2 + len(observances[i].Rdate)
		}
	}
	return count
}

// gapBetween returns the width of the gap that the local time earlier is in and
// later is after. It returns 0 if there is none, or if the rules of zone are not
// understood or contradict each other near it.
func gapBetween(zone *model.TimeZone, earlier, later time.Time) time.Duration {
	var (
		found             bool
		onset             time.Time
		gapFrom, gapTo    time.Duration
		observancesByKind = [...][]model.TimeZoneProperty{zone.Standard, zone.Daylight}
	)
	for _, observances := range observancesByKind {
		for i := range observances {
			from, to, ok := observanceOffsets(&observances[i])
			if !ok {
				return 0
			}
			if to <= from {
				continue
			}
			instant := earlier.Add(-from)
			last, ok := lastOnset(&observances[i], from, instant)
			if !ok {
				return 0
			}
			if last.IsZero() || instant.Sub(last) >= to-from {
				continue
			}
			if found && (!last.Equal(onset) || from != gapFrom || to != gapTo) {
				return 0
			}
			found, onset, gapFrom, gapTo = true, last, from, to
		}
	}
	width := gapTo - gapFrom
	if !found || width > oneDay || later.Add(-gapFrom).Sub(onset) < width {
		return 0
	}

	// The gap is real only if gapFrom was in effect before it, and settles the
	// order only if no other change follows closely.
	var previous time.Time
	fromInEffect := true
	for _, observances := range observancesByKind {
		for i := range observances {
			from, to, _ := observanceOffsets(&observances[i])
			next, ok := lastOnset(&observances[i], from, onset.Add(2*oneDay))
			if !ok || next.After(onset) || (next.Equal(onset) && (from != gapFrom || to != gapTo)) {
				return 0
			}
			before, ok := lastOnset(&observances[i], from, onset.Add(-time.Second))
			switch {
			case !ok:
				return 0
			case before.IsZero() || before.Before(previous):
			case before.Equal(previous):
				fromInEffect = fromInEffect && to == gapFrom
			default:
				previous, fromInEffect = before, to == gapFrom
			}
		}
	}
	if !fromInEffect {
		return 0
	}
	return width
}

// observanceOffsets returns the UTC offsets before and after an observance's
// onsets. It reports false if either is missing.
func observanceOffsets(observance *model.TimeZoneProperty) (from, to time.Duration, ok bool) {
	fromSeconds, fromOK := utcOffsetSeconds(observance.TimeZoneOffsetFrom)
	toSeconds, toOK := utcOffsetSeconds(observance.TimeZoneOffsetTo)
	return time.Duration(fromSeconds) * time.Second, time.Duration(toSeconds) * time.Second, fromOK && toOK
}

// lastOnset returns the instant of the observance's last onset that is not after
// limit, or the zero time if there is none. Onsets are local times at offset from.
// It reports false if it cannot tell, as with recurrence rules other than the
// yearly ones that time zones use.
func lastOnset(observance *model.TimeZoneProperty, from time.Duration, limit time.Time) (onset time.Time, ok bool) {
	start := observance.DTStart.Time
	if start.IsZero() || slices.ContainsFunc(observance.IANAProp, isExDate) {
		return time.Time{}, false
	}
	consider := func(local time.Time) {
		if instant := local.Add(-from); !instant.After(limit) && (onset.IsZero() || instant.After(onset)) {
			onset = instant
		}
	}
	consider(start)
	for i := range observance.Rdate {
		consider(observance.Rdate[i].Time)
	}
	rule := observance.RRule
	if rule == nil {
		return onset, true
	}
	if !isYearlyOnsetRule(rule) {
		return time.Time{}, false
	}

	if rule.Until != nil && rule.Until.Time.Before(limit) {
		limit = rule.Until.Time
	}
	month := start.Month()
	if len(rule.ByMonth) == 1 {
		month = time.Month(rule.ByMonth[0])
	}
	hour, minute, second := start.Clock()
	lastYear := limit.Add(from).Year()
	// The rule almost always has an onset in each year. If it has none in two,
	// give up rather than search on.
	for year := lastYear; year >= start.Year(); year-- {
		if year < lastYear-1 {
			return time.Time{}, false
		}
		daysInMonth := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
		for day := daysInMonth; day > 0; day-- {
			local := time.Date(year, month, day, hour, minute, second, 0, time.UTC)
			if local.Before(start) {
				return onset, true
			}
			if !local.Add(-from).After(limit) && isOnsetDay(rule, local, start.Day(), daysInMonth) {
				consider(local)
				return onset, true
			}
		}
	}
	return onset, true
}

// isExDate reports whether prop is an EXDATE, which observances keep as raw data.
func isExDate(prop model.ExtensionProperty) bool {
	return prop.Name == model.PropExDate
}

// isYearlyOnsetRule reports whether rule gives onsets in one month of every year
// at the time of DTSTART, and so is one that lastOnset can evaluate.
func isYearlyOnsetRule(rule *rrule.RRule) bool {
	return rule.Frequency == rrule.FrequencyYearly && rule.Interval == 1 && rule.Count == nil &&
		(rule.Until == nil || rule.Until.Form == rrule.UntilFormUTC) &&
		(len(rule.ByMonth) == 1 || (len(rule.ByMonth) == 0 && len(rule.ByDay) == 0 && len(rule.ByMonthDay) == 0)) &&
		len(rule.BySecond) == 0 && len(rule.ByMinute) == 0 && len(rule.ByHour) == 0 &&
		len(rule.ByYearDay) == 0 && len(rule.ByWeekNo) == 0 && len(rule.BySetPos) == 0
}

// isOnsetDay reports whether rule includes the date of local, which is in the
// rule's month. startDay is the day of the month to use if rule names none.
func isOnsetDay(rule *rrule.RRule, local time.Time, startDay, daysInMonth int) bool {
	day := local.Day()
	if len(rule.ByDay) == 0 && len(rule.ByMonthDay) == 0 {
		return day == startDay
	}
	if len(rule.ByMonthDay) > 0 && !slices.Contains(rule.ByMonthDay, day) &&
		!slices.Contains(rule.ByMonthDay, day-daysInMonth-1) {
		return false
	}
	if len(rule.ByDay) == 0 {
		return true
	}
	weekday := [...]rrule.Weekday{
		rrule.WeekdaySunday, rrule.WeekdayMonday, rrule.WeekdayTuesday, rrule.WeekdayWednesday,
		rrule.WeekdayThursday, rrule.WeekdayFriday, rrule.WeekdaySaturday,
	}[local.Weekday()]
	fromStart := (day-1)/7 + 1
	fromEnd := -((daysInMonth-day)/7 + 1)
	for _, byDay := range rule.ByDay {
		if byDay.Weekday == weekday && (byDay.Ordinal == 0 || byDay.Ordinal == fromStart || byDay.Ordinal == fromEnd) {
			return true
		}
	}
	return false
}
