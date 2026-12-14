# Simple-ical

A fast iCalendar parser for Go that follows the iCalendar 2.0 spec, [RFC 5545](https://datatracker.ietf.org/doc/html/rfc5545), as closely as is reasonable.

As of v1.0.0 the public API follows [semantic versioning](https://semver.org/): breaking changes only come with a new major version.

It returns typed RFC 5545 objects (`Calendar`, `Event`, `Todo`, `DateTime`, `rrule.RRule`, and so on), not a bag of property names and raw strings, and not a list of expanded event instances. Recurrence rules are parsed and stored; expanding them is left to the caller.

Focused on ease of use and good documentation, with frequent links to the spec.

[![Go Reference](https://pkg.go.dev/badge/github.com/michael-gallo/simpleical.svg)](https://pkg.go.dev/github.com/michael-gallo/simpleical)

## Documentation

Full API documentation is available on [pkg.go.dev](https://pkg.go.dev/github.com/michael-gallo/simpleical).

## Working with times

Do not use `DateTime.Time` as an instant: it holds the date and time exactly as written, so `DTSTART;TZID=America/New_York:20250101T090000` has a `Time` of 09:00 UTC. Call `Resolve` to get the real instant. Its argument is the location for floating and all-day values, which have no time zone; `nil` means UTC.

```go
start, err := event.Start.Resolve(time.Local)
if errors.Is(err, model.ErrUnknownTimeZone) {
	// The TZID is not in Go's time zone database (for example
	// "W. Europe Standard Time"). Use the calendar's VTIMEZONE instead.
}
```

## License

This project is licensed under the Mozilla Public License 2.0. See the [LICENSE](LICENSE) file for details.

## Installation

```sh
go get github.com/michael-gallo/simpleical
```

## Usage

`ical.Read` parses an iCalendar stream from any `io.Reader` into a `[]*model.Calendar`. Per [RFC 5545 section 3.4](https://datatracker.ietf.org/doc/html/rfc5545#section-3.4), a stream may contain multiple sequential `VCALENDAR` objects, and `Read` handles any number of them.

```go
file, err := os.Open("calendars.ics")
if err != nil {
	return err
}
defer file.Close()

calendars, err := ical.Read(file)
```

If you expect exactly one `VCALENDAR`, use `ical.ReadSingle`, which returns a single `*model.Calendar` and fails if anything (including a second calendar) follows `END:VCALENDAR`:

```go
calendar, err := ical.ReadSingle(strings.NewReader(icalData))
```

Invalid input returns an `*ical.ParseError`, which says where the problem is:

```go
var parseErr *ical.ParseError
if errors.As(err, &parseErr) {
	fmt.Println(parseErr) // line 12: VEVENT SUMMARY: invalid TEXT escape sequence
}
```

Both functions reject the whole input if any of it is invalid. Many published feeds are, so use `ical.ReadLenient` to read as much as possible:

```go
calendars, problems, err := ical.ReadLenient(io.LimitReader(file, 10<<20))
```

It leaves out properties it cannot parse, keeps components that break a rule (such as a missing `UID`), skips empty lines and a leading byte order mark, and lists all of these in `problems`. If `err` is not nil, for example because an `END` line is missing, `calendars` has those completed before it. `problems` can grow with the input, so limit the size of input you do not trust.

## Performance

![Complex Calendar benchmark comparison: simpleical v1.0.1 vs emersion/go-ical and golang-ical](benchmarks/complex_calendar_benchmark.png)

These numbers measure each library’s public parse entrypoint on the same ICS bytes.

**This is not the same amount of work.** simple-ical parses into typed fields (`Event.Summary`, `DateTime`, `rrule.RRule`, and so on) and checks RFC 5545 rules (required properties, duplicates, DTEND vs DURATION, TZID references, enums). [golang-ical](https://github.com/arran4/golang-ical/releases/tag/v0.4.0) and [emersion/go-ical](https://pkg.go.dev/github.com/emersion/go-ical@v0.0.0-20261112170022-46c5b53a1723) do not map properties into typed fields and they do not validate the calendar.

[gocal v0.9.1](https://github.com/apognu/gocal/releases/tag/v0.9.1) is in many ways a different product: VEVENT-only, and it expands recurrences during `Parse()`. Because of this we only compare it to VEVENT-only calendars without recurrence rules. golang-ical and emersion can serialize; that is not measured here. simple-ical is v1.0.1.

### What each parser returns

| | simple-ical | gocal | golang-ical | emersion/go-ical |
|---|---|---|---|---|
| After parse | Go structs with typed fields (`Event.Summary`, `DateTime`, …) | A list of `Event`s with `time.Time` values | Nested `BEGIN`/`END` blocks; each property is a name and a raw string | Same: nested `BEGIN`/`END` blocks; properties stay strings |
| RFC 5545 checks on parse | Required props, duplicates, enums, TZID refs | UID / DTSTART / DTSTAMP (optional strictness) | Line/structure syntax | `BEGIN`/`END` matching |
| `VEVENT` | Yes | Yes | Yes | Yes |
| `VTODO`, `VJOURNAL`, `VALARM`, `VTIMEZONE`, `VFREEBUSY` | Yes | Ignored | Kept as nested blocks | Kept as nested blocks |
| `RRULE` | Parsed into a struct, not expanded | Parsed and expanded during `Parse()` | Left as a string until getters | Left as a string until `RecurrenceSet()` |
| Serialize | No | No | Yes | Yes |
| Multiple sequential `VCALENDAR`s | `ical.Read` | No | One calendar per `ParseCalendar` | One calendar per `Decode` (loop for more) |

### Specs

All benchmarks were run on a 5700X3D processor with 32 GB of RAM.

### VEVENT parse

VEVENT-only calendars with no `RRULE`, `VTIMEZONE`, `VTODO`, `VALARM`, or `VJOURNAL`.

#### Simple Event

|           | SimpleIcal | Gocal   | GolangIcal | Emersion |
| --------- | ---------- | ------- | ---------- | -------- |
| sec/op    | 863.3n     | 4.228µ  | 9.232µ     | 2.403µ   |
| B/op      | 1.297Ki    | 7.028Ki | 8.308Ki    | 6.477Ki  |
| allocs/op | 5          | 70      | 149        | 49       |

#### Rich Event

|           | SimpleIcal | Gocal   | GolangIcal | Emersion |
| --------- | ---------- | ------- | ---------- | -------- |
| sec/op    | 2.836µ     | 8.738µ  | 23.13µ     | 7.312µ   |
| B/op      | 2.267Ki    | 10.90Ki | 16.69Ki    | 12.31Ki  |
| allocs/op | 26         | 165     | 351        | 140      |

#### Multiple Events

|           | SimpleIcal | Gocal   | GolangIcal | Emersion |
| --------- | ---------- | ------- | ---------- | -------- |
| sec/op    | 4.405µ     | 14.15µ  | 37.61µ     | 11.19µ   |
| B/op      | 4.706Ki    | 15.48Ki | 24.83Ki    | 17.82Ki  |
| allocs/op | 42         | 272     | 583        | 211      |

### Calendar parse

Full calendar objects (timezones, `RRULE` stored but not expanded, todos, alarms, journals). gocal is omitted.

#### Single Event

|           | SimpleIcal | GolangIcal | Emersion |
| --------- | ---------- | ---------- | -------- |
| sec/op    | 3.692µ     | 29.84µ     | 8.987µ   |
| B/op      | 2.971Ki    | 19.79Ki    | 14.48Ki  |
| allocs/op | 31         | 466        | 180      |

#### Multiple Events

|           | SimpleIcal | GolangIcal | Emersion |
| --------- | ---------- | ---------- | -------- |
| sec/op    | 5.608µ     | 44.95µ     | 13.06µ   |
| B/op      | 5.723Ki    | 28.33Ki    | 20.19Ki  |
| allocs/op | 49         | 708        | 255      |

#### Complex Calendar

|           | SimpleIcal | GolangIcal | Emersion |
| --------- | ---------- | ---------- | -------- |
| sec/op    | 6.830µ     | 60.35µ     | 15.93µ   |
| B/op      | 6.582Ki    | 34.03Ki    | 23.30Ki  |
| allocs/op | 52         | 969        | 338      |
