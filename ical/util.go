package ical

import (
	"bytes"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

const (
	// paramLinearThreshold is the parameter count above which duplicate checks
	// switch from linear scan to a map so adversarial lines stay O(n).
	paramLinearThreshold = 16
	// maxReusableParams caps how large a parameter slice or map is retained
	// across lines so a single huge line does not pin memory.
	maxReusableParams = 16

	valueTypeDate     = "DATE"
	valueTypeDateTime = "DATE-TIME"
	valueTypePeriod   = "PERIOD"
	valueTypeDuration = "DURATION"
	mailtoScheme      = "mailto"
)

// paramKV is one parsed property parameter with an uppercased key and unquoted value.
// List parameters (MEMBER, DELEGATED-TO, DELEGATED-FROM) keep their quotes.
type paramKV struct {
	key string
	val string
}

// paramList holds parameters for a single content line in a flat slice instead of
// allocating a map per parse.
type paramList []paramKV

// get returns the value for key and whether key was present.
func (ps paramList) get(key string) (string, bool) {
	for i := range ps {
		if ps[i].key == key {
			return ps[i].val, true
		}
	}
	return "", false
}

// value returns the value for key, or "" if absent.
func (ps paramList) value(key string) string {
	for i := range ps {
		if ps[i].key == key {
			return ps[i].val
		}
	}
	return ""
}

// toMap materializes a fresh map for extension properties that must preserve params.
func (ps paramList) toMap() map[string]string {
	if len(ps) == 0 {
		return nil
	}
	m := make(map[string]string, len(ps))
	for i := range ps {
		m[ps[i].key] = ps[i].val
	}
	return m
}

// upperASCII uppercases an ASCII lowercase letter.
func upperASCII(c byte) byte {
	if c >= 'a' && c <= 'z' {
		return c - ('a' - 'A')
	}
	return c
}

// upperASCIIBytes copies b into dst with ASCII lowercase bytes uppercased and
// returns dst[:len(b)]. Caller must ensure len(b) <= len(dst).
func upperASCIIBytes(dst, b []byte) []byte {
	for i := range b {
		dst[i] = upperASCII(b[i])
	}
	return dst[:len(b)]
}

// upperASCIIString allocates an uppercased copy of an ASCII byte slice.
func upperASCIIString(b []byte) string {
	var stack [64]byte
	if len(b) <= len(stack) {
		return string(upperASCIIBytes(stack[:], b))
	}
	out := make([]byte, len(b))
	return string(upperASCIIBytes(out, b))
}

// trimRightSpaceTabBytes strips trailing ASCII spaces and tabs without
// constructing a strings.asciiSet.
func trimRightSpaceTabBytes(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '\t') {
		b = b[:len(b)-1]
	}
	return b
}

// parseContentLine parses one unfolded content line in a single byte-oriented pass.
// Property and parameter names are validated as iana-tokens and matched against
// canonical constants without allocating strings for standard names.
func (p *parser) parseContentLine(line []byte) (id propID, name string, params paramList, value []byte, err error) {
	n := len(line)
	i := 0
	hasLower := false
	for i < n {
		c := line[i]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' {
			i++
			continue
		}
		if c >= 'a' && c <= 'z' {
			hasLower = true
			i++
			continue
		}
		break
	}

	if i == 0 || i >= n || (line[i] != ':' && line[i] != ';') {
		if findUnquotedColonIndexBytes(line) < 0 {
			return 0, "", nil, nil, fmt.Errorf("%w: %s", icalerr.ErrInvalidPropertyLine, string(line))
		}
		return 0, "", nil, nil, fmt.Errorf("%w: invalid property name: %s", icalerr.ErrInvalidPropertyLine, string(line))
	}

	rawName := line[:i]
	id, name = classifyPropName(rawName, hasLower)

	// Fast path: no parameters (the common case for most content lines).
	if line[i] == ':' {
		return id, name, nil, line[i+1:], nil
	}

	// Parameter path: scan ";key=val" pairs until the unquoted ':'.
	p.resetParams()
	i++ // skip ';'
	for {
		keyStart := i
		keyLower := false
		for i < n {
			c := line[i]
			if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' {
				i++
				continue
			}
			if c >= 'a' && c <= 'z' {
				keyLower = true
				i++
				continue
			}
			break
		}
		if i == keyStart || i >= n || line[i] != '=' {
			if findUnquotedColonIndexBytes(line) < 0 {
				return 0, "", nil, nil, fmt.Errorf("%w: %s", icalerr.ErrInvalidPropertyLine, string(line))
			}
			end := scanParamErrorEnd(line, keyStart)
			return 0, "", nil, nil, fmt.Errorf("%w: invalid parameter %q", icalerr.ErrInvalidPropertyLine, string(line[keyStart:end]))
		}

		key := resolveParamName(line[keyStart:i], keyLower)
		if p.hasParamKey(key) {
			return 0, "", nil, nil, fmt.Errorf("%w: %s", icalerr.ErrDuplicateParameter, key)
		}

		i++ // skip '='
		valStart := i
		inQuotes := false
		hasUnquotedComma := false
		for i < n {
			c := line[i]
			if c == '"' {
				inQuotes = !inQuotes
			} else if !inQuotes {
				if c == ';' || c == ':' {
					break
				}
				if c == ',' {
					hasUnquotedComma = true
				}
			}
			i++
		}
		if i >= n {
			return 0, "", nil, nil, fmt.Errorf("%w: %s", icalerr.ErrInvalidPropertyLine, string(line))
		}

		rawVal := line[valStart:i]
		if !isCalAddressListParam(key) && !hasUnquotedComma && len(rawVal) >= 2 && rawVal[0] == '"' && rawVal[len(rawVal)-1] == '"' {
			rawVal = rawVal[1 : len(rawVal)-1]
		}
		val := p.internParamValue(key, rawVal)
		p.addParam(key, val)

		if line[i] == ':' {
			return id, name, p.params, line[i+1:], nil
		}
		i++ // skip ';'
	}
}

// scanParamErrorEnd finds the end of a malformed parameter for error reporting.
func scanParamErrorEnd(line []byte, start int) int {
	inQuotes := false
	for i := start; i < len(line); i++ {
		c := line[i]
		if c == '"' {
			inQuotes = !inQuotes
		} else if !inQuotes && (c == ';' || c == ':') {
			return i
		}
	}
	return len(line)
}

// classifyPropName maps a validated iana-token byte slice to its propID and
// canonical uppercase name, allocating only for unknown extension properties.
func classifyPropName(raw []byte, hasLower bool) (propID, string) {
	if !hasLower {
		id := lookupPropIDBytes(raw)
		if id < propXExtension {
			return id, propNames[id]
		}
		return id, string(raw)
	}
	var stack [32]byte
	if len(raw) <= len(stack) {
		upper := upperASCIIBytes(stack[:], raw)
		id := lookupPropIDBytes(upper)
		if id < propXExtension {
			return id, propNames[id]
		}
		return id, string(upper)
	}
	name := upperASCIIString(raw)
	if len(name) >= 2 && name[0] == 'X' && name[1] == '-' {
		return propXExtension, name
	}
	return propIANAExtension, name
}

// resolveParamName maps a validated iana-token parameter name to its canonical
// uppercase constant when known, avoiding string allocations for RFC parameters.
func resolveParamName(raw []byte, hasLower bool) string {
	var stack [32]byte
	key := raw
	if hasLower {
		if len(raw) > len(stack) {
			return upperASCIIString(raw)
		}
		key = upperASCIIBytes(stack[:], raw)
	}
	switch string(key) {
	case model.ParamTZID:
		return model.ParamTZID
	case model.ParamValue:
		return model.ParamValue
	case model.ParamCN:
		return model.ParamCN
	case model.ParamLanguage:
		return model.ParamLanguage
	case model.ParamAltrep:
		return model.ParamAltrep
	case model.ParamFmtType:
		return model.ParamFmtType
	case model.ParamEncoding:
		return model.ParamEncoding
	case model.ParamRole:
		return model.ParamRole
	case model.ParamPartStat:
		return model.ParamPartStat
	case model.ParamRSVP:
		return model.ParamRSVP
	case model.ParamCUType:
		return model.ParamCUType
	case model.ParamDir:
		return model.ParamDir
	case model.ParamSentBy:
		return model.ParamSentBy
	case model.ParamMember:
		return model.ParamMember
	case model.ParamDelegatedTo:
		return model.ParamDelegatedTo
	case model.ParamDelegatedFrom:
		return model.ParamDelegatedFrom
	case model.ParamRange:
		return model.ParamRange
	case model.ParamRelated:
		return model.ParamRelated
	case model.ParamRelType:
		return model.ParamRelType
	case model.ParamFBType:
		return model.ParamFBType
	default:
		return string(key)
	}
}

// internParamValue returns a static constant for exact uppercase matches of
// common parameter values, or reuses p.lastTZID for repeated TZIDs.
func (p *parser) internParamValue(key string, raw []byte) string {
	switch key {
	case model.ParamTZID:
		if len(raw) == len(p.lastTZID) && string(raw) == p.lastTZID {
			return p.lastTZID
		}
		v := string(raw)
		p.lastTZID = v
		return v
	case model.ParamValue:
		switch string(raw) {
		case valueTypeDate:
			return valueTypeDate
		case valueTypeDateTime:
			return valueTypeDateTime
		case valueTypePeriod:
			return valueTypePeriod
		case valueTypeDuration:
			return valueTypeDuration
		case string(model.AttachValueURI):
			return string(model.AttachValueURI)
		case string(model.AttachValueBinary):
			return string(model.AttachValueBinary)
		}
	case model.ParamEncoding:
		if string(raw) == model.EncodingBase64 {
			return model.EncodingBase64
		}
	case model.ParamRelated:
		switch string(raw) {
		case string(model.TriggerRelatedStart):
			return string(model.TriggerRelatedStart)
		case string(model.TriggerRelatedEnd):
			return string(model.TriggerRelatedEnd)
		}
	case model.ParamRange:
		if string(raw) == recurrenceIDRangeThisAndFuture {
			return recurrenceIDRangeThisAndFuture
		}
	case model.ParamRSVP:
		switch string(raw) {
		case model.ParamTrue:
			return model.ParamTrue
		case model.ParamFalse:
			return model.ParamFalse
		}
	case model.ParamFBType:
		switch string(raw) {
		case string(model.FreeBusyStatusFree):
			return string(model.FreeBusyStatusFree)
		case string(model.FreeBusyStatusBusy):
			return string(model.FreeBusyStatusBusy)
		case string(model.FreeBusyStatusBusyTentative):
			return string(model.FreeBusyStatusBusyTentative)
		case string(model.FreeBusyStatusBusyUnavailable):
			return string(model.FreeBusyStatusBusyUnavailable)
		}
	}
	return string(raw)
}

// hasParamKey reports whether key already exists in p.params.
func (p *parser) hasParamKey(key string) bool {
	if p.paramSeen != nil {
		_, exists := p.paramSeen[key]
		return exists
	}
	for i := range p.params {
		if p.params[i].key == key {
			return true
		}
	}
	return false
}

// addParam appends key=val to p.params, switching duplicate checks to a map
// once a line exceeds paramLinearThreshold parameters.
func (p *parser) addParam(key, val string) {
	if p.paramSeen != nil {
		p.paramSeen[key] = struct{}{}
	} else if len(p.params) == paramLinearThreshold {
		m := make(map[string]struct{}, paramLinearThreshold*2)
		for i := range p.params {
			m[p.params[i].key] = struct{}{}
		}
		m[key] = struct{}{}
		p.paramSeen = m
	}
	p.params = append(p.params, paramKV{key: key, val: val})
}

// isCalAddressListParam reports whether key names a parameter whose value is a list of
// quoted addresses. Those keep their quotes so parseCalAddressList can require them.
func isCalAddressListParam(key string) bool {
	switch key {
	case model.ParamMember, model.ParamDelegatedTo, model.ParamDelegatedFrom:
		return true
	}
	return false
}

// cutUnquotedComma slices s around its first comma outside a quoted-string.
func cutUnquotedComma(s string) (before, after string, found bool) {
	inQuotes := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' {
			inQuotes = !inQuotes
		} else if c == ',' && !inQuotes {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// parseGeoBytes parses a GEO property value "lat;lng" into two floats with range checks.
func parseGeoBytes(value []byte) ([2]float64, error) {
	latBytes, lngBytes, found := bytes.Cut(value, []byte{';'})
	if !found {
		return [2]float64{}, icalerr.ErrInvalidGeoProperty
	}
	latitude, err := parseFloatBytes(latBytes)
	if err != nil {
		return [2]float64{}, icalerr.ErrInvalidGeoPropertyLatitude
	}
	longitude, err := parseFloatBytes(lngBytes)
	if err != nil {
		return [2]float64{}, icalerr.ErrInvalidGeoPropertyLongitude
	}
	if latitude < -90 || latitude > 90 {
		return [2]float64{}, icalerr.ErrGeoLatitudeOutOfRange
	}
	if longitude < -180 || longitude > 180 {
		return [2]float64{}, icalerr.ErrGeoLongitudeOutOfRange
	}
	return [2]float64{latitude, longitude}, nil
}

// findUnquotedColonIndexBytes finds the first colon not inside double quotes.
func findUnquotedColonIndexBytes(line []byte) int {
	inQuotes := false
	for i, c := range line {
		if c == '"' {
			inQuotes = !inQuotes
		} else if c == ':' && !inQuotes {
			return i
		}
	}
	return -1
}

// parseFloatBytes parses an RFC 5545 FLOAT (section 3.3.7) from bytes.
// strconv.ParseFloat alone also accepts NaN, Inf, hex, exponents, and underscores.
func parseFloatBytes(b []byte) (float64, error) {
	digits := b
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		digits = digits[1:]
	}
	whole, fraction, hasFraction := bytes.Cut(digits, []byte{'.'})
	if !isDigitsBytes(whole) || (hasFraction && !isDigitsBytes(fraction)) {
		return 0, strconv.ErrSyntax
	}
	return strconv.ParseFloat(string(b), 64)
}

// parseFloat parses an RFC 5545 FLOAT (section 3.3.7) from a string.
func parseFloat(s string) (float64, error) {
	digits := s
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		digits = digits[1:]
	}
	whole, fraction, hasFraction := strings.Cut(digits, ".")
	if !isDigits(whole) || (hasFraction && !isDigits(fraction)) {
		return 0, strconv.ErrSyntax
	}
	return strconv.ParseFloat(s, 64)
}

// isDigitsBytes reports whether b is one or more ASCII digits.
func isDigitsBytes(b []byte) bool {
	for _, c := range b {
		if c-'0' > 9 {
			return false
		}
	}
	return len(b) > 0
}

// isDigits reports whether s is one or more ASCII digits.
func isDigits(s string) bool {
	for i := range len(s) {
		if s[i]-'0' > 9 {
			return false
		}
	}
	return s != ""
}

// parseFastMailto handles the common "mailto:user@host" (case-insensitive scheme)
// without running net/url.Parse or allocating a lowercased scheme string.
// Returns nil if value needs full url.Parse handling (e.g., query, fragment, escapes,
// authority slashes, or control characters).
func parseFastMailto[S ~string | ~[]byte](value S) *url.URL {
	if len(value) <= 7 || value[6] != ':' {
		return nil
	}
	if upperASCII(value[0]) != 'M' ||
		upperASCII(value[1]) != 'A' ||
		upperASCII(value[2]) != 'I' ||
		upperASCII(value[3]) != 'L' ||
		upperASCII(value[4]) != 'T' ||
		upperASCII(value[5]) != 'O' {
		return nil
	}
	rest := value[7:]
	if rest[0] == '/' {
		return nil
	}
	for i := range len(rest) {
		c := rest[i]
		if c < 0x20 || c == 0x7f || c == '?' || c == '#' || c == '%' {
			return nil
		}
	}
	return &url.URL{
		Scheme: mailtoScheme,
		Opaque: string(rest),
	}
}

// parseURIBytes parses a URI from bytes, using the fast mailto path when applicable.
func parseURIBytes(value []byte) (*url.URL, error) {
	if u := parseFastMailto(value); u != nil {
		return u, nil
	}
	return url.Parse(string(value))
}

// parseURIString parses a URI from a string, using the fast mailto path when applicable.
func parseURIString(value string) (*url.URL, error) {
	if u := parseFastMailto(value); u != nil {
		return u, nil
	}
	return url.Parse(value)
}
