// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package ical

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// parserState represents the current parsing state using a single integer.
type parserState uint8

const (
	stateCalendar parserState = iota
	stateEvent
	stateTimezone
	stateTodo
	stateJournal
	stateFreebusy
	stateAlarm
	stateStandard
	stateDaylight
	stateSkipComponent
	stateFinished
)

// component returns the name of the component a state is inside, or "" if it has none.
func (s parserState) component() string {
	switch s {
	case stateCalendar:
		return string(model.SectionTokenVCalendar)
	case stateEvent:
		return string(model.SectionTokenVEvent)
	case stateTimezone:
		return string(model.SectionTokenVTimezone)
	case stateTodo:
		return string(model.SectionTokenVTodo)
	case stateJournal:
		return string(model.SectionTokenVJournal)
	case stateFreebusy:
		return string(model.SectionTokenVFreebusy)
	case stateAlarm:
		return string(model.SectionTokenVAlarm)
	case stateStandard:
		return string(model.SectionTokenVStandard)
	case stateDaylight:
		return string(model.SectionTokenVDaylight)
	case stateSkipComponent, stateFinished:
	}
	return ""
}

// beginVCalendarLine is the content line that opens a VCALENDAR object.
const beginVCalendarLine = "BEGIN:VCALENDAR"

// utf8BOM is the byte order mark some producers write at the start of a file.
// RFC 5545 section 3.1 has no place for it, so Read rejects it and ReadLenient
// reports and skips it.
const utf8BOM = "\ufeff"

// maxPhysicalLineBytes is the maximum size of a single physical line token.
// RFC 5545 folds at 75 octets, but unfolded logical lines may be longer.
const maxPhysicalLineBytes = 4 * 1024 * 1024

// componentCursor caches pointers to the active component so property handlers
// avoid repeated &slice[len-1] indexing on every line.
type componentCursor struct {
	event       *model.Event
	todo        *model.Todo
	journal     *model.Journal
	freeBusy    *model.FreeBusy
	timeZone    *model.TimeZone
	alarm       *model.Alarm
	alarmParent parserState // stateEvent or stateTodo; valid while in stateAlarm
	tzProp      *model.TimeZoneProperty
	// durationHasTime is set when the open VEVENT or VTODO has a DURATION written with a
	// time part. model.Duration cannot show that when the part is zero, as in P1DT0H.
	durationHasTime bool
}

// noteDuration records whether a DURATION on the open VEVENT or VTODO has a time part.
// A valid dur-value only contains 'T' as the time marker.
func (c *componentCursor) noteDuration(propertyName, value string) {
	if propertyName == model.PropDuration {
		c.durationHasTime = strings.IndexByte(value, 'T') >= 0
	}
}

// checkDateDuration enforces RFC 5545 3.8.2.5: with a DATE DTSTART, DURATION must be a
// dur-day or dur-week, so it cannot have a time part, even a zero one. It also resets
// the cursor for the next component.
func (c *componentCursor) checkDateDuration(start model.DateTime) error {
	hasTime := c.durationHasTime
	c.durationHasTime = false
	if hasTime && start.IsDate() {
		return icalerr.ErrDateDurationMustBeDayOrWeek
	}
	return nil
}

// skipTracker tracks nested unknown x-comp / iana-comp blocks so they can be ignored.
type skipTracker struct {
	names       []string
	returnState parserState
}

// componentBegin records where a component starts, for errors that are only found
// once the component is complete.
type componentBegin struct {
	state parserState
	line  int
}

// parser reads one iCalendar stream and tracks the position that errors refer to.
type parser struct {
	scanner    bufio.Scanner // not a pointer, so it can live on the stack
	pending    string
	hasPending bool
	params     map[string]string // scratch space shared across lines and calendars

	physicalLines int // physical lines read so far
	line          int // physical line the current logical line starts on

	calendarLine       int              // BEGIN line of the current calendar
	secondCalendarLine int              // BEGIN line of the second calendar, 0 if there is none
	begins             []componentBegin // components of the current calendar, in file order
	// beginLines groups the lines in begins by state. Only an invalid calendar
	// needs it, so it is nil until then.
	beginLines map[parserState][]int

	lenient  bool // collect problems instead of stopping at the first
	problems []*ParseError
}

// ReadSingle takes an io.Reader containing iCalendar data and parses it into a Calendar.
// It asserts that the input contains exactly one VCALENDAR object; any content after
// END:VCALENDAR (including another BEGIN:VCALENDAR) is an error.
// Errors are returned as described for Read.
// Use Read to parse a stream that may contain multiple VCALENDAR objects.
func ReadSingle(reader io.Reader) (*model.Calendar, error) {
	p := newParser(reader)
	calendars, err := p.read()
	if err != nil {
		return nil, err
	}
	if len(calendars) != 1 {
		return nil, &ParseError{Line: p.secondCalendarLine, Err: icalerr.ErrContentAfterEndBlock}
	}
	return calendars[0], nil
}

// Read takes an io.Reader containing iCalendar data and parses it into a
// slice of Calendars. Per RFC 5545 section 3.4, a single iCalendar stream may
// contain multiple sequential VCALENDAR objects. Scanner state and internal
// buffers are shared across calendars, so parsing N calendars costs no more
// than parsing each individually.
// Use ReadSingle to assert that the input contains exactly one VCALENDAR object.
//
// Invalid input returns a *ParseError. An error from reader is returned wrapped,
// not as a *ParseError.
func Read(reader io.Reader) ([]*model.Calendar, error) {
	p := newParser(reader)
	calendars, err := p.read()
	if err != nil {
		return nil, err
	}
	return calendars, nil
}

// ReadLenient is like Read, but carries on past invalid data and lists it in
// problems.
//
// A property that is invalid or not allowed where it is gets left out of the
// result. A component or calendar that is invalid as a whole, such as one missing
// a required property or using an unknown TZID, is kept as it is. So one mistake
// can cause two problems: leaving out an invalid DTSTAMP also leaves its event
// without one.
//
// Empty lines and a byte order mark at the start of the input, which RFC 5545
// does not allow, are skipped and reported too. An empty line is treated as if it
// were not there, so a folded line after it still continues the line before it.
//
// If err is not nil, ReadLenient could not read the rest of the input, and
// calendars has those that were complete by then. Either reader failed, or BEGIN
// and END lines do not match up, or there is content outside of a calendar. As
// with Read, err is a *ParseError unless it came from reader.
//
// The number of problems is only limited by the size of the input. Use
// io.LimitReader for input from an untrusted source.
func ReadLenient(reader io.Reader) (calendars []*model.Calendar, problems []*ParseError, err error) {
	p := newParser(reader)
	p.lenient = true
	calendars, err = p.read()
	return calendars, p.problems, err
}

// newParser returns a parser for the stream in reader.
func newParser(reader io.Reader) parser {
	scanner := bufio.NewScanner(reader)
	// Start with the scanner's default lazy buffer; it grows only when a single
	// unfolded line exceeds it, up to maxPhysicalLineBytes. Preallocating a large
	// buffer per Read call dominated allocation counts for small calendars.
	scanner.Buffer(nil, maxPhysicalLineBytes)
	return parser{scanner: *scanner, begins: make([]componentBegin, 0, 8)}
}

// read parses the whole stream, giving an error from the reader precedence. With
// an error it also returns the calendars completed before it.
func (p *parser) read() ([]*model.Calendar, error) {
	calendars, err := p.readCalendars()
	// When the reader fails mid-line, the scanner still yields the truncated line.
	// The reader's error is the real cause of any parse error that line produces.
	if readErr := p.scanner.Err(); readErr != nil {
		return calendars, fmt.Errorf("error reading iCalendar data: %w", readErr)
	}
	return calendars, err
}

// readCalendars parses every VCALENDAR the scanner yields. It does not check
// scanner.Err, so its result only stands if the caller finds that nil.
func (p *parser) readCalendars() ([]*model.Calendar, error) {
	p.params = make(map[string]string, 2)
	var calendars []*model.Calendar

	for first := true; ; first = false {
		line, ok := p.nextLogicalLine()
		if !ok {
			break
		}
		if first && strings.HasPrefix(line, utf8BOM) {
			if err := p.report(&ParseError{Line: p.line, Err: icalerr.ErrInvalidCalendarByteOrderMark}); err != nil {
				return nil, err
			}
			if line = strings.TrimPrefix(line, utf8BOM); line == "" {
				continue
			}
		}
		if line == "" {
			return calendars, &ParseError{Line: p.line, Err: icalerr.ErrInvalidCalendarEmptyLine}
		}
		// Trailing whitespace on BEGIN/END is common in real producers; trim only
		// for the structural match so property values stay byte-exact.
		if !strings.EqualFold(strings.TrimRight(line, " \t"), beginVCalendarLine) {
			if len(calendars) > 0 {
				return calendars, &ParseError{Line: p.line, Err: icalerr.ErrContentAfterEndBlock}
			}
			return nil, &ParseError{Line: p.line, Err: icalerr.ErrInvalidCalendarFormatMissingBegin}
		}
		if len(calendars) == 1 {
			p.secondCalendarLine = p.line
		}

		calendar, err := p.parseOneCalendar()
		if err != nil {
			return calendars, err
		}
		calendars = append(calendars, calendar)
	}

	if len(calendars) == 0 {
		return nil, &ParseError{Err: icalerr.ErrNoCalendarFound}
	}

	return calendars, nil
}

// resetParams reuses small maps. clear keeps the backing tables, which
// maps.Clone would then copy for every subsequent extension with parameters.
// Eight entries fit in a single Go map group.
func (p *parser) resetParams() {
	if len(p.params) > 8 {
		p.params = make(map[string]string)
		return
	}
	clear(p.params)
}

// parseOneCalendar parses a single VCALENDAR body, starting just after its
// BEGIN:VCALENDAR line, and returns as soon as END:VCALENDAR is validated.
func (p *parser) parseOneCalendar() (*model.Calendar, error) {
	p.calendarLine = p.line
	p.begins = p.begins[:0]
	p.beginLines = nil
	calendar := &model.Calendar{}
	currentState := stateCalendar
	var cursor componentCursor
	var skip skipTracker
	var sawComponent bool
	var seen seenProperties

	for {
		line, ok := p.nextLogicalLine()
		if !ok {
			break
		}

		if line == "" {
			return nil, &ParseError{Line: p.line, Err: icalerr.ErrInvalidCalendarEmptyLine}
		}

		p.resetParams()

		propertyName, params, value, err := parseIcalLineWithReusableMap(line, p.params)
		if err != nil {
			if err := p.dropLine(currentState, contentLineName(line), err); err != nil {
				return nil, err
			}
			continue
		}
		propertyName = strings.ToUpper(propertyName)
		switch propertyName {
		case "BEGIN":
			value = strings.ToUpper(strings.TrimRight(value, " \t"))
			if currentState == stateSkipComponent {
				skip.names = append(skip.names, value)
				continue
			}
			if err := handleBeginBlock(value, &currentState, calendar, &cursor, &skip, &sawComponent); err != nil {
				return nil, p.lineError(currentState, "", err)
			}
			if currentState != stateSkipComponent {
				p.begins = append(p.begins, componentBegin{state: currentState, line: p.line})
			}
			seen.begin(currentState)
		case "END":
			value = strings.ToUpper(strings.TrimRight(value, " \t"))
			if currentState == stateSkipComponent {
				last := len(skip.names) - 1
				if skip.names[last] != value {
					return nil, p.lineError(currentState, "", fmt.Errorf("%w: END:%s", icalerr.ErrUnexpectedEndBlock, value))
				}
				skip.names[last] = ""
				skip.names = skip.names[:last]
				if last == 0 {
					currentState = skip.returnState
				}
				continue
			}
			if err := p.handleEndBlock(value, &currentState, &cursor); err != nil {
				return nil, p.lineError(currentState, "", err)
			}
			if currentState == stateFinished {
				if err := p.validate(calendar, sawComponent); err != nil {
					return nil, err
				}
				return calendar, nil
			}
		default:
			if currentState == stateSkipComponent {
				continue
			}
			previous := seen
			if err := seen.mark(currentState, propertyName); err != nil {
				if err := p.dropLine(currentState, propertyName, err); err != nil {
					return nil, err
				}
				continue
			}
			if err := parsePropertyLine(propertyName, value, params, currentState, calendar, &cursor); err != nil {
				// Dropping an invalid property must allow a later valid one.
				seen = previous
				if err := p.dropLine(currentState, propertyName, err); err != nil {
					return nil, err
				}
			}
		}
	}

	return nil, &ParseError{Line: p.calendarLine, Component: stateCalendar.component(), Err: icalerr.ErrInvalidCalendarFormatMissingEnd}
}

// validate runs the checks that need the complete calendar.
func (p *parser) validate(calendar *model.Calendar, sawComponent bool) error {
	if err := p.componentError(stateCalendar, 0, validateCalendar(calendar, sawComponent)); err != nil {
		return err
	}
	if err := validateEvents(calendar, p.componentError); err != nil {
		return err
	}
	if err := validateCalendarRecurrenceIDs(calendar, p.componentError); err != nil {
		return err
	}
	if err := validateCalendarTZIDs(calendar, p.componentError); err != nil {
		return err
	}
	return validateCalendarEndOrder(calendar, p.componentError)
}

// report handles a problem that a lenient parser can carry on after. It returns
// the problem if the parser is not lenient.
func (p *parser) report(problem *ParseError) error {
	if !p.lenient {
		return problem
	}
	p.problems = append(p.problems, problem)
	return nil
}

// dropLine reports err, the reason the current line is not a usable property.
func (p *parser) dropLine(state parserState, propertyName string, err error) error {
	if p.scanner.Err() != nil {
		// The line may be truncated, so it is not the input that is wrong.
		return nil
	}
	return p.report(p.lineError(state, propertyName, err))
}

// lineError returns err as a ParseError on the current line, unless it already is
// one from closingError.
func (p *parser) lineError(state parserState, propertyName string, err error) *ParseError {
	var parseErr *ParseError
	if errors.As(err, &parseErr) {
		return parseErr
	}
	return &ParseError{Line: p.line, Component: state.component(), Property: propertyName, Err: err}
}

// closingError reports err, the result of validating the component now being
// closed, on the line where that component begins.
func (p *parser) closingError(state parserState, err error) error {
	if err == nil {
		return nil
	}
	line := 0
	for _, begin := range slices.Backward(p.begins) {
		if begin.state == state {
			line = begin.line
			break
		}
	}
	return p.report(&ParseError{Line: line, Component: state.component(), Err: err})
}

// componentError reports err, the result of validating the calendar or its
// index-th component of one kind, on the line where that begins.
func (p *parser) componentError(state parserState, index int, err error) error {
	if err == nil {
		return nil
	}
	line := p.calendarLine
	if state != stateCalendar {
		// Every component may be invalid, so do not search begins for each of them.
		if p.beginLines == nil {
			p.beginLines = make(map[parserState][]int)
			for _, begin := range p.begins {
				p.beginLines[begin.state] = append(p.beginLines[begin.state], begin.line)
			}
		}
		line = p.beginLines[state][index]
	}
	return p.report(&ParseError{Line: line, Component: state.component(), Err: err})
}

// contentLineName returns the property name of a content line that could not be
// parsed, or "" if it does not have one.
func contentLineName(line string) string {
	end := strings.IndexAny(line, ";:")
	if end < 0 || !isIANAToken(line[:end]) {
		return ""
	}
	return strings.ToUpper(line[:end])
}

// nextPhysicalLine returns the next line of input. A lenient parser skips empty
// lines, reporting each one; otherwise they are returned for the caller to reject.
func (p *parser) nextPhysicalLine() (string, bool) {
	for p.scanner.Scan() {
		p.physicalLines++
		line := p.scanner.Text()
		if line != "" || !p.lenient {
			return line, true
		}
		// RFC 5545 section 3.1 has no empty content lines. Treating one as absent
		// keeps a folded continuation after it with the line it continues.
		p.problems = append(p.problems, &ParseError{Line: p.physicalLines, Err: icalerr.ErrInvalidCalendarEmptyLine})
	}
	return "", false
}

// nextLogicalLine returns the next RFC 5545 content line after unfolding.
// Trailing value whitespace is preserved. An empty line, which only a strict
// parser sees, is returned on its own so the caller can reject it.
func (p *parser) nextLogicalLine() (string, bool) {
	var line string
	if p.hasPending {
		line = p.pending
		p.hasPending = false
	} else {
		var ok bool
		if line, ok = p.nextPhysicalLine(); !ok {
			return "", false
		}
	}
	// A pending line is always the last one read, so this holds for both.
	p.line = p.physicalLines
	if line == "" {
		return "", true
	}

	var b strings.Builder
	folded := false
	for {
		next, ok := p.nextPhysicalLine()
		if !ok {
			break
		}
		if next != "" && (next[0] == ' ' || next[0] == '\t') {
			if !folded {
				b.Grow(len(line) + len(next))
				b.WriteString(line)
				folded = true
			}
			b.WriteString(next[1:])
			continue
		}
		p.pending = next
		p.hasPending = true
		break
	}
	if folded {
		return b.String(), true
	}
	return line, true
}

// parsePropertyLine dispatches a content line to the handler for the current component state.
func parsePropertyLine(propertyName string, value string, params map[string]string, currentState parserState, calendar *model.Calendar, cursor *componentCursor) error {
	switch currentState {
	case stateAlarm:
		return parseAlarmProperty(propertyName, value, params, cursor.alarm)
	case stateEvent:
		if err := parseEventProperty(propertyName, value, params, cursor.event); err != nil {
			return err
		}
		cursor.noteDuration(propertyName, value)
		return nil
	case stateTimezone:
		return parseTimezoneProperty(propertyName, value, params, currentState, cursor.timeZone)
	case stateTodo:
		if err := parseTodoProperty(propertyName, value, params, cursor.todo); err != nil {
			return err
		}
		cursor.noteDuration(propertyName, value)
		return nil
	case stateJournal:
		return parseJournalProperty(propertyName, value, params, cursor.journal)
	case stateFreebusy:
		return parseFreeBusyProperty(propertyName, value, params, cursor.freeBusy)
	case stateStandard, stateDaylight:
		return parseTimeZonePropertySubComponent(propertyName, value, params, cursor.tzProp)
	case stateSkipComponent:
		return nil
	case stateFinished:
		return fmt.Errorf("%w: %s", icalerr.ErrPropertyWhenNotInCalendar, propertyName)
	case stateCalendar:
		return parseCalendarProperty(propertyName, value, params, calendar)
	}
	return nil
}

// requireCalendarComponent ensures a top-level component begins from calendar state.
func requireCalendarComponent(currentState *parserState, sawComponent *bool, beginValue string) error {
	if *currentState != stateCalendar {
		return fmt.Errorf("%w: %s", icalerr.ErrComponentNotAllowedHere, beginValue)
	}
	*sawComponent = true
	return nil
}

// handleBeginBlock transitions parser state for a BEGIN: token and allocates the new component.
func handleBeginBlock(beginValue string, currentState *parserState, calendar *model.Calendar, cursor *componentCursor, skip *skipTracker, sawComponent *bool) error {
	token := model.SectionToken(beginValue)

	switch token {
	case model.SectionTokenVCalendar:
		return icalerr.ErrNestedBeginVCalendar
	case model.SectionTokenVEvent:
		if err := requireCalendarComponent(currentState, sawComponent, beginValue); err != nil {
			return err
		}
		*currentState = stateEvent
		calendar.Events = append(calendar.Events, model.Event{})
		cursor.event = &calendar.Events[len(calendar.Events)-1]
	case model.SectionTokenVTimezone:
		if err := requireCalendarComponent(currentState, sawComponent, beginValue); err != nil {
			return err
		}
		*currentState = stateTimezone
		calendar.TimeZones = append(calendar.TimeZones, model.TimeZone{})
		cursor.timeZone = &calendar.TimeZones[len(calendar.TimeZones)-1]
	case model.SectionTokenVFreebusy:
		if err := requireCalendarComponent(currentState, sawComponent, beginValue); err != nil {
			return err
		}
		*currentState = stateFreebusy
		calendar.FreeBusys = append(calendar.FreeBusys, model.FreeBusy{})
		cursor.freeBusy = &calendar.FreeBusys[len(calendar.FreeBusys)-1]
	case model.SectionTokenVJournal:
		if err := requireCalendarComponent(currentState, sawComponent, beginValue); err != nil {
			return err
		}
		*currentState = stateJournal
		calendar.Journals = append(calendar.Journals, model.Journal{})
		cursor.journal = &calendar.Journals[len(calendar.Journals)-1]
	case model.SectionTokenVTodo:
		if err := requireCalendarComponent(currentState, sawComponent, beginValue); err != nil {
			return err
		}
		*currentState = stateTodo
		calendar.Todos = append(calendar.Todos, model.Todo{})
		cursor.todo = &calendar.Todos[len(calendar.Todos)-1]
	case model.SectionTokenVAlarm:
		switch *currentState { //nolint:exhaustive // VALARM is only valid inside VEVENT/VTODO; other states share the default error
		case stateEvent:
			if cursor.event == nil {
				return fmt.Errorf("%w: VALARM", icalerr.ErrUnexpectedBeginBlock)
			}
			cursor.event.Alarms = append(cursor.event.Alarms, model.Alarm{})
			cursor.alarm = &cursor.event.Alarms[len(cursor.event.Alarms)-1]
		case stateTodo:
			if cursor.todo == nil {
				return fmt.Errorf("%w: VALARM", icalerr.ErrUnexpectedBeginBlock)
			}
			cursor.todo.Alarms = append(cursor.todo.Alarms, model.Alarm{})
			cursor.alarm = &cursor.todo.Alarms[len(cursor.todo.Alarms)-1]
		case stateJournal:
			return fmt.Errorf("%w: VALARM not supported inside VJOURNAL", icalerr.ErrUnexpectedBeginBlock)
		default:
			return fmt.Errorf("%w: VALARM must be inside VEVENT or VTODO", icalerr.ErrUnexpectedBeginBlock)
		}
		cursor.alarmParent = *currentState
		*currentState = stateAlarm
	case model.SectionTokenVStandard:
		if *currentState != stateTimezone || cursor.timeZone == nil {
			return fmt.Errorf("%w: STANDARD must be inside VTIMEZONE", icalerr.ErrUnexpectedBeginBlock)
		}
		*currentState = stateStandard
		cursor.timeZone.Standard = append(cursor.timeZone.Standard, model.TimeZoneProperty{})
		cursor.tzProp = &cursor.timeZone.Standard[len(cursor.timeZone.Standard)-1]
	case model.SectionTokenVDaylight:
		if *currentState != stateTimezone || cursor.timeZone == nil {
			return fmt.Errorf("%w: DAYLIGHT must be inside VTIMEZONE", icalerr.ErrUnexpectedBeginBlock)
		}
		*currentState = stateDaylight
		cursor.timeZone.Daylight = append(cursor.timeZone.Daylight, model.TimeZoneProperty{})
		cursor.tzProp = &cursor.timeZone.Daylight[len(cursor.timeZone.Daylight)-1]
	default:
		// RFC 5545: applications MUST ignore unrecognized x-comp / iana-comp.
		*sawComponent = true
		skip.returnState = *currentState
		skip.names = append(skip.names, beginValue)
		*currentState = stateSkipComponent
	}
	return nil
}

// dropAlarm removes the alarm the cursor points at from its parent component.
// cursor.alarm always addresses the last element of that parent's slice, since
// VALARM cannot nest.
func dropAlarm(cursor *componentCursor) {
	switch cursor.alarmParent { //nolint:exhaustive // VALARM only opens inside VEVENT or VTODO
	case stateEvent:
		if cursor.event != nil {
			cursor.event.Alarms = cursor.event.Alarms[:len(cursor.event.Alarms)-1]
		}
	case stateTodo:
		if cursor.todo != nil {
			cursor.todo.Alarms = cursor.todo.Alarms[:len(cursor.todo.Alarms)-1]
		}
	}
}

// handleEndBlock validates and closes the component matching endLineValue.
func (p *parser) handleEndBlock(endLineValue string, currentState *parserState, cursor *componentCursor) error {
	switch endLineValue {
	case string(model.SectionTokenVEvent):
		if *currentState != stateEvent || cursor.event == nil {
			return fmt.Errorf("%w: END:VEVENT", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, cursor.checkDateDuration(cursor.event.Start)); err != nil {
			return err
		}
		// Other validation is deferred to validateEvents so a late METHOD still applies.
		cursor.event = nil
		*currentState = stateCalendar
	case string(model.SectionTokenVCalendar):
		if *currentState != stateCalendar {
			return fmt.Errorf("%w: END:VCALENDAR", icalerr.ErrUnexpectedEndBlock)
		}
		*currentState = stateFinished
	case string(model.SectionTokenVTimezone):
		if *currentState != stateTimezone || cursor.timeZone == nil {
			return fmt.Errorf("%w: END:VTIMEZONE", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, validateTimeZone(cursor.timeZone)); err != nil {
			return err
		}
		cursor.timeZone = nil
		*currentState = stateCalendar
	case string(model.SectionTokenVFreebusy):
		if *currentState != stateFreebusy || cursor.freeBusy == nil {
			return fmt.Errorf("%w: END:VFREEBUSY", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, validateFreeBusy(cursor.freeBusy)); err != nil {
			return err
		}
		cursor.freeBusy = nil
		*currentState = stateCalendar
	case string(model.SectionTokenVAlarm):
		if *currentState != stateAlarm || cursor.alarm == nil {
			return fmt.Errorf("%w: END:VALARM", icalerr.ErrUnexpectedEndBlock)
		}
		// An absent ACTION is a missing required property, which validateAlarm
		// reports; a present but unrecognized one means the alarm is ignored.
		if cursor.alarm.Action != "" && !isKnownAlarmAction(cursor.alarm.Action) {
			dropAlarm(cursor)
		} else if err := p.closingError(*currentState, validateAlarm(cursor.alarm)); err != nil {
			return err
		}
		cursor.alarm = nil
		*currentState = cursor.alarmParent
		cursor.alarmParent = 0
	case string(model.SectionTokenVJournal):
		if *currentState != stateJournal || cursor.journal == nil {
			return fmt.Errorf("%w: END:VJOURNAL", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, validateJournal(cursor.journal)); err != nil {
			return err
		}
		cursor.journal = nil
		*currentState = stateCalendar
	case string(model.SectionTokenVTodo):
		if *currentState != stateTodo || cursor.todo == nil {
			return fmt.Errorf("%w: END:VTODO", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, validateTodo(cursor.todo)); err != nil {
			return err
		}
		if err := p.closingError(*currentState, cursor.checkDateDuration(cursor.todo.DTStart)); err != nil {
			return err
		}
		cursor.todo = nil
		*currentState = stateCalendar
	case string(model.SectionTokenVStandard):
		if *currentState != stateStandard || cursor.timeZone == nil || cursor.tzProp == nil {
			return fmt.Errorf("%w: END:STANDARD", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, validateObservance(cursor.tzProp)); err != nil {
			return err
		}
		cursor.tzProp = nil
		*currentState = stateTimezone
	case string(model.SectionTokenVDaylight):
		if *currentState != stateDaylight || cursor.timeZone == nil || cursor.tzProp == nil {
			return fmt.Errorf("%w: END:DAYLIGHT", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, validateObservance(cursor.tzProp)); err != nil {
			return err
		}
		cursor.tzProp = nil
		*currentState = stateTimezone
	default:
		return fmt.Errorf("%w: %s", icalerr.ErrTemplateInvalidEndBlock, endLineValue)
	}
	return nil
}
