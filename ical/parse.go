// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package ical

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"sync"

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

// utf8BOMBytes is the UTF-8 byte order mark some producers write at the start of a file.
// RFC 5545 section 3.1 has no place for it, so Read rejects it and ReadLenient
// reports and skips it.
var utf8BOMBytes = []byte{0xef, 0xbb, 0xbf}

const (
	// initialBufSize is the default read buffer size pooled per parser (matches bufio.Scanner).
	initialBufSize = 4096
	// maxPooledBufBytes caps buffer retention in parserPool so one huge line does not pin memory.
	maxPooledBufBytes = 64 * 1024
	// maxReusableBegins caps componentBegin slice retention in parserPool.
	maxReusableBegins = 64
	// maxPhysicalLineBytes is the maximum size of a single physical line token.
	// RFC 5545 folds at 75 octets, but unfolded logical lines may be longer.
	maxPhysicalLineBytes = 4 * 1024 * 1024
	// maxConsecutiveEmptyReads guards against broken io.Readers returning (0, nil) forever.
	maxConsecutiveEmptyReads = 100
)

// parserPool reuses parser scratch buffers (read buffer, unfold buffer, param slice,
// begins slice) across Read/ReadSingle/ReadLenient calls to avoid per-call allocations.
var parserPool = sync.Pool{
	New: func() any {
		return &parser{
			buf: make([]byte, initialBufSize),
		}
	},
}

// getParser acquires a reset parser from parserPool bound to reader.
func getParser(reader io.Reader) *parser {
	p := parserPool.Get().(*parser)
	p.r = reader
	return p
}

// putParser scrubs references and caps scratch capacities before returning p to parserPool.
func putParser(p *parser) {
	p.r = nil
	p.readErr = nil
	p.pos = 0
	p.end = 0
	p.eof = false
	p.physicalLines = 0
	p.line = 0
	p.calendarLine = 0
	p.componentLine = 0
	p.subLine = 0
	p.lenient = false
	p.sawLocalTZ = false
	p.sawRecurrenceID = false
	p.lastTZID = ""
	p.beginLines = nil
	p.problems = nil
	p.paramSeen = nil

	clear(p.params)
	if cap(p.params) > maxReusableParams {
		p.params = nil
	} else {
		p.params = p.params[:0]
	}

	if cap(p.begins) > maxReusableBegins {
		p.begins = nil
	} else {
		p.begins = p.begins[:0]
	}

	if cap(p.buf) > maxPooledBufBytes {
		p.buf = make([]byte, initialBufSize)
	} else {
		p.buf = p.buf[:cap(p.buf)]
	}

	if cap(p.unfoldBuf) > maxPooledBufBytes {
		p.unfoldBuf = nil
	} else {
		p.unfoldBuf = p.unfoldBuf[:0]
	}

	parserPool.Put(p)
}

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
func (c *componentCursor) noteDuration(id propID, value []byte) {
	if id == propDuration {
		c.durationHasTime = bytes.IndexByte(value, 'T') >= 0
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
	line  int32
	state parserState
}

// parser reads one iCalendar stream and tracks the position that errors refer to.
type parser struct {
	r         io.Reader
	buf       []byte
	pos       int
	end       int
	unfoldBuf []byte
	readErr   error

	params    paramList           // scratch slice reused across lines
	paramSeen map[string]struct{} // allocated only for lines with > paramLinearThreshold params
	lastTZID  string              // single-entry cache for repeated TZID parameters

	physicalLines int // physical lines read so far
	line          int // physical line the current logical line starts on

	calendarLine  int              // BEGIN line of the current calendar
	componentLine int              // BEGIN line of the active top-level component
	subLine       int              // BEGIN line of the active VALARM / STANDARD / DAYLIGHT
	begins        []componentBegin // top-level components of the current calendar, in file order
	// beginLines groups the lines in begins by state. Only an invalid calendar
	// needs it, so it is nil until then.
	beginLines map[parserState][]int

	problems []*ParseError

	eof             bool
	lenient         bool // collect problems instead of stopping at the first
	sawLocalTZ      bool // any DateTimeFormLocalTZ seen in the current calendar
	sawRecurrenceID bool // any RECURRENCE-ID seen in the current calendar
}

// ReadSingle takes an io.Reader containing iCalendar data and parses it into a Calendar.
// It asserts that the input contains exactly one VCALENDAR object; any content after
// END:VCALENDAR (including another BEGIN:VCALENDAR) is an error.
// Errors are returned as described for Read.
// Use Read to parse a stream that may contain multiple VCALENDAR objects.
func ReadSingle(reader io.Reader) (*model.Calendar, error) {
	p := getParser(reader)
	cal, err := p.readSingle()
	putParser(p)
	return cal, err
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
	p := getParser(reader)
	calendars, err := p.read()
	putParser(p)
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
	p := getParser(reader)
	p.lenient = true
	calendars, err = p.read()
	problems = p.problems
	putParser(p)
	return calendars, problems, err
}

// isBeginVCalendar reports whether line is BEGIN:VCALENDAR (case-insensitive,
// tolerating trailing spaces or tabs as real producers emit).
func isBeginVCalendar(line []byte) bool {
	if string(line) == beginVCalendarLine {
		return true
	}
	trimmed := trimRightSpaceTabBytes(line)
	if len(trimmed) != len(beginVCalendarLine) {
		return false
	}
	for i := range trimmed {
		if upperASCII(trimmed[i]) != beginVCalendarLine[i] {
			return false
		}
	}
	return true
}

// errReadingData wraps an io.Reader error consistently across Read entry points.
func errReadingData(err error) error {
	return fmt.Errorf("error reading iCalendar data: %w", err)
}

// readSingle parses one VCALENDAR without allocating a []*model.Calendar slice.
// If additional content follows END:VCALENDAR, it continues checking subsequent
// calendars (so parse errors inside them surface first) and returns
// ErrContentAfterEndBlock at the second calendar's BEGIN line if they are valid.
func (p *parser) readSingle() (*model.Calendar, error) {
	cal, err := p.readSingleCalendar()
	if p.maybeTruncated() {
		return nil, errReadingData(p.readErr)
	}
	return cal, err
}

// readSingleCalendar implements readSingle without checking p.maybeTruncated.
func (p *parser) readSingleCalendar() (*model.Calendar, error) {
	line, ok := p.nextLogicalLine()
	if !ok {
		return nil, &ParseError{Err: icalerr.ErrNoCalendarFound}
	}
	if bytes.HasPrefix(line, utf8BOMBytes) {
		return nil, &ParseError{Line: p.line, Err: icalerr.ErrInvalidCalendarByteOrderMark}
	}
	if len(line) == 0 {
		return nil, &ParseError{Line: p.line, Err: icalerr.ErrInvalidCalendarEmptyLine}
	}
	if !isBeginVCalendar(line) {
		return nil, &ParseError{Line: p.line, Err: icalerr.ErrInvalidCalendarFormatMissingBegin}
	}

	calendar, err := p.parseOneCalendar()
	if err != nil {
		return nil, err
	}

	secondCalendarLine := 0
	for {
		trailing, more := p.nextLogicalLine()
		if !more {
			break
		}
		if len(trailing) == 0 {
			return nil, &ParseError{Line: p.line, Err: icalerr.ErrInvalidCalendarEmptyLine}
		}
		if !isBeginVCalendar(trailing) {
			return nil, &ParseError{Line: p.line, Err: icalerr.ErrContentAfterEndBlock}
		}
		if secondCalendarLine == 0 {
			secondCalendarLine = p.line
		}
		if _, err := p.parseOneCalendar(); err != nil {
			return nil, err
		}
	}
	if secondCalendarLine != 0 {
		return nil, &ParseError{Line: secondCalendarLine, Err: icalerr.ErrContentAfterEndBlock}
	}
	return calendar, nil
}

// read parses the whole stream. An error from the reader takes precedence over a
// parse error on the line it may have cut off, but not over one on an earlier line.
// With an error it also returns the calendars completed before it.
func (p *parser) read() ([]*model.Calendar, error) {
	calendars, err := p.readCalendars()
	// When the reader fails mid-line, the buffer still yields the truncated line.
	// The reader's error is the real cause of any parse error that line produces.
	if p.maybeTruncated() {
		return calendars, errReadingData(p.readErr)
	}
	return calendars, err
}

// readCalendars parses every VCALENDAR the stream yields. It does not check
// p.maybeTruncated, so its result only stands if the caller finds that false.
func (p *parser) readCalendars() ([]*model.Calendar, error) {
	var calendars []*model.Calendar

	for first := true; ; first = false {
		line, ok := p.nextLogicalLine()
		if !ok {
			break
		}
		if first && bytes.HasPrefix(line, utf8BOMBytes) {
			if err := p.report(&ParseError{Line: p.line, Err: icalerr.ErrInvalidCalendarByteOrderMark}); err != nil {
				return nil, err
			}
			line = line[len(utf8BOMBytes):]
			if len(line) == 0 {
				continue
			}
		}
		if len(line) == 0 {
			return calendars, &ParseError{Line: p.line, Err: icalerr.ErrInvalidCalendarEmptyLine}
		}
		// Trailing whitespace on BEGIN/END is common in real producers; trim only
		// for the structural match so property values stay byte-exact.
		if !isBeginVCalendar(line) {
			if len(calendars) > 0 {
				return calendars, &ParseError{Line: p.line, Err: icalerr.ErrContentAfterEndBlock}
			}
			return nil, &ParseError{Line: p.line, Err: icalerr.ErrInvalidCalendarFormatMissingBegin}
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

// resetParams clears scratch parameter storage and discards oversized backing
// arrays/maps so one line with many parameters does not retain memory.
func (p *parser) resetParams() {
	if p.paramSeen != nil {
		p.paramSeen = nil
	}
	if len(p.params) == 0 {
		return
	}
	clear(p.params)
	if cap(p.params) > maxReusableParams {
		p.params = nil
		return
	}
	p.params = p.params[:0]
}

// parseOneCalendar parses a single VCALENDAR body, starting just after its
// BEGIN:VCALENDAR line, and returns as soon as END:VCALENDAR is validated.
func (p *parser) parseOneCalendar() (*model.Calendar, error) {
	p.calendarLine = p.line
	p.componentLine = 0
	p.subLine = 0
	p.begins = p.begins[:0]
	p.beginLines = nil
	p.sawLocalTZ = false
	p.sawRecurrenceID = false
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

		if len(line) == 0 {
			return nil, &ParseError{Line: p.line, Err: icalerr.ErrInvalidCalendarEmptyLine}
		}

		id, propertyName, params, value, err := p.parseContentLine(line)
		if err != nil {
			if err := p.dropLine(currentState, contentLineNameBytes(line), err); err != nil {
				return nil, err
			}
			continue
		}

		switch id { //nolint:exhaustive // BEGIN and END are structural; all other propIDs flow through default
		case propBegin:
			trimmed := trimRightSpaceTabBytes(value)
			if currentState == stateSkipComponent {
				skip.names = append(skip.names, upperASCIIString(trimmed))
				continue
			}
			if err := handleBeginBlock(trimmed, &currentState, calendar, &cursor, &skip, &sawComponent); err != nil {
				return nil, p.lineError(currentState, "", err)
			}
			if currentState != stateSkipComponent {
				switch currentState { //nolint:exhaustive // only newly opened component states record BEGIN lines
				case stateAlarm, stateStandard, stateDaylight:
					p.subLine = p.line
				default:
					p.componentLine = p.line
					p.begins = append(p.begins, componentBegin{line: int32(p.line), state: currentState}) //nolint:gosec // iCalendar files never exceed 2^31 lines
				}
			}
			seen.begin(currentState)
		case propEnd:
			trimmed := trimRightSpaceTabBytes(value)
			if currentState == stateSkipComponent {
				last := len(skip.names) - 1
				if !equalFoldASCII(trimmed, skip.names[last]) {
					return nil, p.lineError(currentState, "", fmt.Errorf("%w: END:%s", icalerr.ErrUnexpectedEndBlock, upperASCIIString(trimmed)))
				}
				skip.names[last] = ""
				skip.names = skip.names[:last]
				if last == 0 {
					currentState = skip.returnState
				}
				continue
			}
			if err := p.handleEndBlock(trimmed, &currentState, &cursor); err != nil {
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
			markedBit, err := seen.markID(currentState, id)
			if err != nil {
				if err := p.dropLine(currentState, propertyName, err); err != nil {
					return nil, err
				}
				continue
			}
			if err := p.parsePropertyLine(id, propertyName, value, params, currentState, calendar, &cursor); err != nil {
				// Dropping an invalid property must allow a later valid one.
				seen.unmark(currentState, markedBit)
				if err := p.dropLine(currentState, propertyName, err); err != nil {
					return nil, err
				}
			}
		}
	}

	return nil, &ParseError{Line: p.calendarLine, Component: stateCalendar.component(), Err: icalerr.ErrInvalidCalendarFormatMissingEnd}
}

// equalFoldASCII reports whether b matches upper (an already-uppercase ASCII string)
// ignoring ASCII case.
func equalFoldASCII(b []byte, upper string) bool {
	if len(b) != len(upper) {
		return false
	}
	for i := range b {
		if upperASCII(b[i]) != upper[i] {
			return false
		}
	}
	return true
}

// validate runs the checks that need the complete calendar.
func (p *parser) validate(calendar *model.Calendar, sawComponent bool) error {
	if err := p.componentError(stateCalendar, 0, validateCalendar(calendar, sawComponent)); err != nil {
		return err
	}
	if err := validateEvents(calendar, p.componentError); err != nil {
		return err
	}
	if p.sawRecurrenceID {
		if err := validateCalendarRecurrenceIDs(calendar, p.componentError); err != nil {
			return err
		}
	}
	if err := validateCalendarTZIDs(calendar, p.sawLocalTZ, p.componentError); err != nil {
		return err
	}
	if p.sawLocalTZ {
		return validateCalendarEndOrder(calendar, p.componentError)
	}
	return nil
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

// maybeTruncated reports whether the reader failed right after the current line. That
// line may then be incomplete, even if it has a line ending, because a folded
// continuation could have followed. A reader may return its error along with several
// lines, so p.readErr alone says nothing about lines that have input after them.
func (p *parser) maybeTruncated() bool {
	return p.readErr != nil && p.pos == p.end
}

// dropLine reports err, the reason the current line is not a usable property.
func (p *parser) dropLine(state parserState, propertyName string, err error) error {
	if p.maybeTruncated() {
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
	line := p.componentLine
	switch state { //nolint:exhaustive // sub-components track their own BEGIN line; top-level uses componentLine
	case stateAlarm, stateStandard, stateDaylight:
		line = p.subLine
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
				p.beginLines[begin.state] = append(p.beginLines[begin.state], int(begin.line))
			}
		}
		line = p.beginLines[state][index]
	}
	return p.report(&ParseError{Line: line, Component: state.component(), Err: err})
}

// contentLineNameBytes returns the property name of a content line that could not be
// parsed, or "" if it does not have one.
func contentLineNameBytes(line []byte) string {
	end := bytes.IndexAny(line, ";:")
	if end <= 0 || !isIANATokenBytes(line[:end]) {
		return ""
	}
	return upperASCIIString(line[:end])
}

// dropCR removes one trailing carriage return, matching bufio.ScanLines.
func dropCR(b []byte) []byte {
	if len(b) > 0 && b[len(b)-1] == '\r' {
		return b[:len(b)-1]
	}
	return b
}

// fill compacts unread bytes to the start of p.buf, growing p.buf if needed, and
// performs one read from p.r. It returns true if at least one new byte was read.
func (p *parser) fill() bool {
	if p.pos > 0 {
		copy(p.buf, p.buf[p.pos:p.end])
		p.end -= p.pos
		p.pos = 0
	}
	if p.end == len(p.buf) {
		if p.end >= maxPhysicalLineBytes {
			p.readErr = bufio.ErrTooLong
			p.pos = p.end
			p.eof = true
			return false
		}
		newSize := min(len(p.buf)*2, maxPhysicalLineBytes)
		grown := make([]byte, newSize)
		copy(grown, p.buf[:p.end])
		p.buf = grown
	}
	for range maxConsecutiveEmptyReads {
		n, err := p.r.Read(p.buf[p.end:])
		if n > 0 {
			p.end += n
			if err != nil {
				if !errors.Is(err, io.EOF) {
					p.readErr = err
				}
				p.eof = true
			}
			return true
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				p.readErr = err
			}
			p.eof = true
			return false
		}
	}
	p.readErr = io.ErrNoProgress
	p.eof = true
	return false
}

// ensurePeekByte ensures at least one unread byte is available at p.buf[p.pos].
func (p *parser) ensurePeekByte() bool {
	if p.pos < p.end {
		return true
	}
	if p.eof {
		return false
	}
	return p.fill()
}

// consumeLenientEmptyLine consumes an empty line at p.buf[p.pos] in lenient mode
// and records the parse problem. It returns false if p.buf[p.pos] is a '\r'
// followed by non-'\n' content.
func (p *parser) consumeLenientEmptyLine() bool {
	if p.buf[p.pos] == '\n' {
		p.pos++
		p.physicalLines++
		p.problems = append(p.problems, &ParseError{Line: p.physicalLines, Err: icalerr.ErrInvalidCalendarEmptyLine})
		return true
	}
	// p.buf[p.pos] == '\r'
	if p.end-p.pos < 2 && !p.eof {
		p.fill()
	}
	if p.end-p.pos >= 2 && p.buf[p.pos+1] == '\n' {
		p.pos += 2
		p.physicalLines++
		p.problems = append(p.problems, &ParseError{Line: p.physicalLines, Err: icalerr.ErrInvalidCalendarEmptyLine})
		return true
	}
	if p.end-p.pos == 1 && p.eof {
		p.pos++
		p.physicalLines++
		if p.readErr == nil { // otherwise more of the line may have followed the '\r'
			p.problems = append(p.problems, &ParseError{Line: p.physicalLines, Err: icalerr.ErrInvalidCalendarEmptyLine})
		}
		return true
	}
	return false
}

// nextPhysicalLine returns the next line of input as a slice into p.buf. A lenient
// parser skips empty lines, reporting each one; otherwise they are returned for the
// caller to reject.
func (p *parser) nextPhysicalLine() ([]byte, bool) {
	for {
		i := bytes.IndexByte(p.buf[p.pos:p.end], '\n')
		for i < 0 && !p.eof {
			// Search only the new bytes, so that short reads do not search a long line
			// again and again. The count is relative to p.pos because fill moves the
			// unread bytes.
			searched := p.end - p.pos
			if !p.fill() {
				break
			}
			if j := bytes.IndexByte(p.buf[p.pos+searched:p.end], '\n'); j >= 0 {
				i = searched + j
			}
		}
		if i >= 0 {
			line := dropCR(p.buf[p.pos : p.pos+i])
			p.pos += i + 1
			p.physicalLines++
			if len(line) != 0 || !p.lenient {
				return line, true
			}
			// RFC 5545 section 3.1 has no empty content lines. Treating one as absent
			// keeps a folded continuation after it with the line it continues.
			p.problems = append(p.problems, &ParseError{Line: p.physicalLines, Err: icalerr.ErrInvalidCalendarEmptyLine})
			continue
		}
		// The input has ended, so what is left is a line without a line ending.
		if p.pos == p.end {
			return nil, false
		}
		line := dropCR(p.buf[p.pos:p.end])
		p.pos = p.end
		p.physicalLines++
		if len(line) != 0 || !p.lenient {
			return line, true
		}
		if p.readErr == nil { // otherwise more of the line may have followed the '\r'
			p.problems = append(p.problems, &ParseError{Line: p.physicalLines, Err: icalerr.ErrInvalidCalendarEmptyLine})
		}
		return nil, false
	}
}

// nextLogicalLine returns the next RFC 5545 content line after unfolding.
// The returned slice is valid until the next call to nextLogicalLine.
// Trailing value whitespace is preserved. An empty line, which only a strict
// parser sees, is returned on its own so the caller can reject it.
func (p *parser) nextLogicalLine() ([]byte, bool) {
	line, ok := p.nextPhysicalLine()
	if !ok {
		return nil, false
	}
	p.line = p.physicalLines
	if len(line) == 0 {
		if p.buf[p.pos-1] == '\n' {
			// The caller stops at this line, which is invalid whatever follows it. An
			// error the reader returned along with it comes later in the input.
			p.readErr = nil
		}
		return line, true
	}

	// Fast path: the next byte is already buffered and cannot start a fold
	// (nor a blank line in lenient mode that might precede a fold).
	if p.pos < p.end {
		next := p.buf[p.pos]
		if next != ' ' && next != '\t' && (!p.lenient || (next != '\r' && next != '\n')) {
			return line, true
		}
	} else if p.eof {
		return line, true
	}

	// Copy line into unfoldBuf before any further buffer fill can overwrite p.buf.
	p.unfoldBuf = append(p.unfoldBuf[:0], line...)
	for p.ensurePeekByte() {
		next := p.buf[p.pos]
		if p.lenient && (next == '\r' || next == '\n') {
			if p.consumeLenientEmptyLine() {
				continue
			}
			break
		}
		if next != ' ' && next != '\t' {
			break
		}
		cont, ok := p.nextPhysicalLine()
		if !ok {
			break
		}
		p.unfoldBuf = append(p.unfoldBuf, cont[1:]...)
	}
	return p.unfoldBuf, true
}

// parsePropertyLine dispatches a content line to the handler for the current component state.
func (p *parser) parsePropertyLine(id propID, propertyName string, value []byte, params paramList, currentState parserState, calendar *model.Calendar, cursor *componentCursor) error {
	switch currentState {
	case stateAlarm:
		return parseAlarmProperty(id, propertyName, value, params, cursor.alarm)
	case stateEvent:
		if err := p.parseEventProperty(id, propertyName, value, params, cursor.event); err != nil {
			return err
		}
		cursor.noteDuration(id, value)
		return nil
	case stateTimezone:
		return parseTimezoneProperty(id, propertyName, value, params, cursor.timeZone)
	case stateTodo:
		if err := p.parseTodoProperty(id, propertyName, value, params, cursor.todo); err != nil {
			return err
		}
		cursor.noteDuration(id, value)
		return nil
	case stateJournal:
		return p.parseJournalProperty(id, propertyName, value, params, cursor.journal)
	case stateFreebusy:
		return p.parseFreeBusyProperty(id, propertyName, value, params, cursor.freeBusy)
	case stateStandard, stateDaylight:
		return parseTimeZonePropertySubComponent(id, propertyName, value, params, cursor.tzProp)
	case stateSkipComponent:
		return nil
	case stateFinished:
		return fmt.Errorf("%w: %s", icalerr.ErrPropertyWhenNotInCalendar, propertyName)
	case stateCalendar:
		return parseCalendarProperty(id, propertyName, value, params, calendar)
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

// lookupSectionToken matches a trimmed component name to its canonical SectionToken
// without allocating a string. Returns "" for unknown x-comp / iana-comp names.
func lookupSectionToken(raw []byte) model.SectionToken {
	var stack [16]byte
	if len(raw) > len(stack) {
		return ""
	}
	upper := upperASCIIBytes(stack[:], raw)
	switch string(upper) {
	case string(model.SectionTokenVEvent):
		return model.SectionTokenVEvent
	case string(model.SectionTokenVCalendar):
		return model.SectionTokenVCalendar
	case string(model.SectionTokenVTimezone):
		return model.SectionTokenVTimezone
	case string(model.SectionTokenVTodo):
		return model.SectionTokenVTodo
	case string(model.SectionTokenVJournal):
		return model.SectionTokenVJournal
	case string(model.SectionTokenVFreebusy):
		return model.SectionTokenVFreebusy
	case string(model.SectionTokenVAlarm):
		return model.SectionTokenVAlarm
	case string(model.SectionTokenVStandard):
		return model.SectionTokenVStandard
	case string(model.SectionTokenVDaylight):
		return model.SectionTokenVDaylight
	default:
		return ""
	}
}

// handleBeginBlock transitions parser state for a BEGIN: token and allocates the new component.
func handleBeginBlock(rawBegin []byte, currentState *parserState, calendar *model.Calendar, cursor *componentCursor, skip *skipTracker, sawComponent *bool) error {
	token := lookupSectionToken(rawBegin)

	switch token {
	case model.SectionTokenVCalendar:
		return icalerr.ErrNestedBeginVCalendar
	case model.SectionTokenVEvent:
		if err := requireCalendarComponent(currentState, sawComponent, string(token)); err != nil {
			return err
		}
		*currentState = stateEvent
		calendar.Events = append(calendar.Events, model.Event{})
		cursor.event = &calendar.Events[len(calendar.Events)-1]
	case model.SectionTokenVTimezone:
		if err := requireCalendarComponent(currentState, sawComponent, string(token)); err != nil {
			return err
		}
		*currentState = stateTimezone
		calendar.TimeZones = append(calendar.TimeZones, model.TimeZone{})
		cursor.timeZone = &calendar.TimeZones[len(calendar.TimeZones)-1]
	case model.SectionTokenVFreebusy:
		if err := requireCalendarComponent(currentState, sawComponent, string(token)); err != nil {
			return err
		}
		*currentState = stateFreebusy
		calendar.FreeBusys = append(calendar.FreeBusys, model.FreeBusy{})
		cursor.freeBusy = &calendar.FreeBusys[len(calendar.FreeBusys)-1]
	case model.SectionTokenVJournal:
		if err := requireCalendarComponent(currentState, sawComponent, string(token)); err != nil {
			return err
		}
		*currentState = stateJournal
		calendar.Journals = append(calendar.Journals, model.Journal{})
		cursor.journal = &calendar.Journals[len(calendar.Journals)-1]
	case model.SectionTokenVTodo:
		if err := requireCalendarComponent(currentState, sawComponent, string(token)); err != nil {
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
		skip.names = append(skip.names, upperASCIIString(rawBegin))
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

// handleEndBlock validates and closes the component matching rawEnd.
func (p *parser) handleEndBlock(rawEnd []byte, currentState *parserState, cursor *componentCursor) error {
	switch lookupSectionToken(rawEnd) {
	case model.SectionTokenVEvent:
		if *currentState != stateEvent || cursor.event == nil {
			return fmt.Errorf("%w: END:VEVENT", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, cursor.checkDateDuration(cursor.event.Start)); err != nil {
			return err
		}
		// Other validation is deferred to validateEvents so a late METHOD still applies.
		cursor.event = nil
		*currentState = stateCalendar
	case model.SectionTokenVCalendar:
		if *currentState != stateCalendar {
			return fmt.Errorf("%w: END:VCALENDAR", icalerr.ErrUnexpectedEndBlock)
		}
		*currentState = stateFinished
	case model.SectionTokenVTimezone:
		if *currentState != stateTimezone || cursor.timeZone == nil {
			return fmt.Errorf("%w: END:VTIMEZONE", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, validateTimeZone(cursor.timeZone)); err != nil {
			return err
		}
		cursor.timeZone = nil
		*currentState = stateCalendar
	case model.SectionTokenVFreebusy:
		if *currentState != stateFreebusy || cursor.freeBusy == nil {
			return fmt.Errorf("%w: END:VFREEBUSY", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, validateFreeBusy(cursor.freeBusy)); err != nil {
			return err
		}
		cursor.freeBusy = nil
		*currentState = stateCalendar
	case model.SectionTokenVAlarm:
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
	case model.SectionTokenVJournal:
		if *currentState != stateJournal || cursor.journal == nil {
			return fmt.Errorf("%w: END:VJOURNAL", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, validateJournal(cursor.journal)); err != nil {
			return err
		}
		cursor.journal = nil
		*currentState = stateCalendar
	case model.SectionTokenVTodo:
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
	case model.SectionTokenVStandard:
		if *currentState != stateStandard || cursor.timeZone == nil || cursor.tzProp == nil {
			return fmt.Errorf("%w: END:STANDARD", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, validateObservance(cursor.tzProp)); err != nil {
			return err
		}
		cursor.tzProp = nil
		*currentState = stateTimezone
	case model.SectionTokenVDaylight:
		if *currentState != stateDaylight || cursor.timeZone == nil || cursor.tzProp == nil {
			return fmt.Errorf("%w: END:DAYLIGHT", icalerr.ErrUnexpectedEndBlock)
		}
		if err := p.closingError(*currentState, validateObservance(cursor.tzProp)); err != nil {
			return err
		}
		cursor.tzProp = nil
		*currentState = stateTimezone
	default:
		return fmt.Errorf("%w: %s", icalerr.ErrTemplateInvalidEndBlock, upperASCIIString(rawEnd))
	}
	return nil
}
