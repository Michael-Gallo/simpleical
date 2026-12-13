package ical

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// parseIcalLineWithReusableMap parses a single property line using a reusable parameter map.
// This avoids allocating a new map for every property with parameters.
func parseIcalLineWithReusableMap(line string, reusableParams map[string]string) (propertyName string, params map[string]string, value string, err error) {
	colonIndex := findUnquotedColonIndex(line)
	if colonIndex == -1 {
		err = fmt.Errorf("%w: %s", icalerr.ErrInvalidPropertyLine, line)
		return "", nil, "", err
	}

	beforeColon := line[:colonIndex]
	propertyName = beforeColon
	if before, after, ok := strings.Cut(beforeColon, ";"); ok {
		propertyName = before
		params = reusableParams
		if err := splitParametersWithReusableMap(after, params); err != nil {
			return "", nil, "", err
		}
	}
	// x-name is a subset of iana-token, so this covers both.
	if !isIANAToken(propertyName) {
		return "", nil, "", fmt.Errorf("%w: invalid property name: %s", icalerr.ErrInvalidPropertyLine, line)
	}

	return propertyName, params, line[colonIndex+1:], nil
}

// splitParametersWithReusableMap splits parameters using a reusable map.
// Parameter names are uppercased (RFC 5545 case-insensitive). Duplicate names error.
func splitParametersWithReusableMap(paramString string, params map[string]string) error {
	keyStart := 0
	valStart := -1
	inQuotes := false

	// store records the parameter that ends at end.
	store := func(end int) error {
		if valStart < 0 || !isIANAToken(paramString[keyStart:valStart-1]) {
			return fmt.Errorf("%w: invalid parameter %q", icalerr.ErrInvalidPropertyLine, paramString[keyStart:end])
		}
		key := strings.ToUpper(paramString[keyStart : valStart-1])
		if _, exists := params[key]; exists {
			return fmt.Errorf("%w: %s", icalerr.ErrDuplicateParameter, key)
		}
		rawVal := paramString[valStart:end]
		if isCalAddressListParam(key) {
			params[key] = rawVal
		} else {
			params[key] = unquoteParam(rawVal)
		}
		return nil
	}

	for i := 0; i < len(paramString); i++ {
		c := paramString[i]
		switch c {
		case '"':
			inQuotes = !inQuotes
		case '=':
			if inQuotes || valStart >= 0 {
				continue
			}
			valStart = i + 1
		case ';':
			if inQuotes {
				continue
			}
			if err := store(i); err != nil {
				return err
			}
			keyStart = i + 1
			valStart = -1
		}
	}
	return store(len(paramString))
}

// unquoteParam strips surrounding DQUOTE if present (RFC 5545 paramtext / quoted-string).
// A list keeps its quotes, which tell its separators apart from commas inside a member.
func unquoteParam(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if _, _, isList := cutUnquotedComma(s); !isList {
			return s[1 : len(s)-1]
		}
	}
	return s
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

// parseGeo parses a GEO property value "lat;lng" into two floats with range checks.
func parseGeo(value string) ([2]float64, error) {
	latitudeString, longitudeString, found := strings.Cut(value, ";")
	if !found {
		return [2]float64{}, icalerr.ErrInvalidGeoProperty
	}
	latitude, err := parseFloat(latitudeString)
	if err != nil {
		return [2]float64{}, icalerr.ErrInvalidGeoPropertyLatitude
	}
	longitude, err := parseFloat(longitudeString)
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

// findUnquotedColonIndex finds the first colon that is not encapsulated in quotations.
func findUnquotedColonIndex(line string) int {
	inQuotes := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '"' {
			inQuotes = !inQuotes
		} else if c == ':' && !inQuotes {
			return i
		}
	}
	return -1
}

// parseFloat parses an RFC 5545 FLOAT (section 3.3.7). strconv.ParseFloat alone
// also accepts NaN, Inf, hex, exponents, and underscores.
func parseFloat(s string) (float64, error) {
	digits := strings.TrimLeft(s, "+-")
	if len(s)-len(digits) > 1 {
		return 0, strconv.ErrSyntax
	}
	whole, fraction, hasFraction := strings.Cut(digits, ".")
	if !isDigits(whole) || (hasFraction && !isDigits(fraction)) {
		return 0, strconv.ErrSyntax
	}
	return strconv.ParseFloat(s, 64)
}

// isDigits reports whether s is one or more ASCII digits.
func isDigits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}
