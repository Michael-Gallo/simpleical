package ical

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// parseAttendeeBytes parses a calendar line starting with ATTENDEE into a value
// struct, avoiding a throwaway 192-byte heap allocation per attendee.
func parseAttendeeBytes(value []byte, params paramList) (model.Attendee, error) {
	var attendee model.Attendee
	for i := range params {
		propName, propValue := params[i].key, params[i].val
		switch propName {
		case model.ParamCN:
			attendee.CommonName = propValue
		case model.ParamDir:
			parsedURI, err := parseCalAddress(propValue)
			if err != nil {
				return model.Attendee{}, err
			}
			attendee.Directory = parsedURI
		case model.ParamLanguage:
			attendee.Language = propValue
		case model.ParamSentBy:
			parsedURI, err := parseCalAddress(propValue)
			if err != nil {
				return model.Attendee{}, err
			}
			attendee.SentBy = parsedURI
		case model.ParamCUType:
			attendee.CUType = propValue
		case model.ParamRole:
			attendee.Role = propValue
		case model.ParamPartStat:
			attendee.PartStat = propValue
		case model.ParamRSVP:
			if propValue == model.ParamTrue || strings.EqualFold(propValue, model.ParamTrue) {
				attendee.RSVP = true
			} else if propValue == model.ParamFalse || strings.EqualFold(propValue, model.ParamFalse) {
				attendee.RSVP = false
			} else {
				return model.Attendee{}, fmt.Errorf("%w: invalid RSVP value %q", icalerr.ErrInvalidAttendee, propValue)
			}
		case model.ParamMember:
			addresses, err := parseCalAddressList(propValue)
			if err != nil {
				return model.Attendee{}, err
			}
			attendee.Member = addresses
		case model.ParamDelegatedTo:
			addresses, err := parseCalAddressList(propValue)
			if err != nil {
				return model.Attendee{}, err
			}
			attendee.DelegatedTo = addresses
		case model.ParamDelegatedFrom:
			addresses, err := parseCalAddressList(propValue)
			if err != nil {
				return model.Attendee{}, err
			}
			attendee.DelegatedFrom = addresses
		default:
			if attendee.OtherParams == nil {
				attendee.OtherParams = make(map[string]string)
			}
			attendee.OtherParams[propName] = propValue
		}
	}

	parsedURI, err := parseCalAddressBytes(value)
	if err != nil {
		return model.Attendee{}, err
	}
	attendee.CalAddress = parsedURI

	return attendee, nil
}

// parseCalAddress parses a calendar user address (typically a mailto URI).
func parseCalAddress(value string) (*url.URL, error) {
	parsedURI, err := parseURIString(value)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", icalerr.ErrInvalidAttendee, err)
	}
	return parsedURI, nil
}

// parseCalAddressBytes parses a calendar user address directly from bytes.
func parseCalAddressBytes(value []byte) (*url.URL, error) {
	parsedURI, err := parseURIBytes(value)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", icalerr.ErrInvalidAttendee, err)
	}
	return parsedURI, nil
}

// parseCalAddressList parses the value of MEMBER, DELEGATED-TO or DELEGATED-FROM.
// RFC 5545 (3.2.11, 3.2.5, 3.2.4) allows only DQUOTE-quoted addresses separated by
// commas, so the value must still have its quotes; parseContentLine keeps them.
func parseCalAddressList(propValue string) ([]*url.URL, error) {
	// An address takes at least its two quotes, so a malformed list of commas cannot reserve more.
	addresses := make([]*url.URL, 0, min(strings.Count(propValue, ",")+1, (len(propValue)+1)/3))
	rest := propValue
	for {
		part, after, more := cutUnquotedComma(rest)
		if len(part) < 2 || part[0] != '"' || part[len(part)-1] != '"' || strings.Contains(part[1:len(part)-1], `"`) {
			return nil, fmt.Errorf("%w: address in a list parameter must be quoted: %q", icalerr.ErrInvalidAttendee, part)
		}
		parsedURI, err := parseCalAddress(part[1 : len(part)-1])
		if err != nil {
			return nil, err
		}
		addresses = append(addresses, parsedURI)
		if !more {
			return addresses, nil
		}
		rest = after
	}
}
