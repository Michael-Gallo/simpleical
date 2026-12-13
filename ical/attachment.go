// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package ical

import (
	"fmt"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// isBase64DataByte reports whether c is in the standard RFC 4648 base64 data alphabet.
func isBase64DataByte(c byte) bool {
	return (c >= 'A' && c <= 'Z') ||
		(c >= 'a' && c <= 'z') ||
		(c >= '0' && c <= '9') ||
		c == '+' || c == '/'
}

// isValidBase64Bytes validates standard base64 (with optional missing trailing '='
// padding) in a single zero-allocation pass, matching base64.StdEncoding.DecodeString
// after right-padding to a multiple of 4.
func isValidBase64Bytes(b []byte) bool {
	dataLen := 0
	for dataLen < len(b) && isBase64DataByte(b[dataLen]) {
		dataLen++
	}
	padLen := len(b) - dataLen
	for i := dataLen; i < len(b); i++ {
		if b[i] != '=' {
			return false
		}
	}
	switch dataLen % 4 {
	case 0:
		return padLen == 0
	case 2:
		return padLen <= 2
	case 3:
		return padLen <= 1
	default:
		return false
	}
}

// parseAttachmentBytes parses an ATTACH property value and parameters into a value
// struct, avoiding a throwaway heap allocation before appending into a component slice.
// https://datatracker.ietf.org/doc/html/rfc5545#section-3.8.1.1.
func parseAttachmentBytes(value []byte, params paramList) (model.Attachment, error) {
	attachment := model.Attachment{
		Value: model.AttachValueURI,
	}

	for i := range params {
		paramName, paramValue := params[i].key, params[i].val
		switch paramName {
		case model.ParamValue:
			if strings.EqualFold(paramValue, string(model.AttachValueURI)) {
				attachment.Value = model.AttachValueURI
			} else if strings.EqualFold(paramValue, string(model.AttachValueBinary)) {
				attachment.Value = model.AttachValueBinary
			} else {
				return model.Attachment{}, fmt.Errorf("%w: invalid VALUE parameter %q for ATTACH", icalerr.ErrParseErrorInComponent, paramValue)
			}
		case model.ParamEncoding:
			if strings.EqualFold(paramValue, model.EncodingBase64) {
				attachment.Encoding = model.EncodingBase64
			} else {
				attachment.Encoding = strings.ToUpper(paramValue)
			}
		case model.ParamFmtType:
			attachment.FormatType = paramValue
		default:
			if attachment.OtherParams == nil {
				attachment.OtherParams = make(map[string]string, 1)
			}
			attachment.OtherParams[paramName] = paramValue
		}
	}

	if attachment.Value == model.AttachValueBinary {
		if attachment.Encoding != model.EncodingBase64 {
			return model.Attachment{}, fmt.Errorf("%w: ATTACH property with VALUE=BINARY must have ENCODING=BASE64", icalerr.ErrParseErrorInComponent)
		}
		if !isValidBase64Bytes(value) {
			return model.Attachment{}, fmt.Errorf("%w: invalid base64 encoded data", icalerr.ErrParseErrorInComponent)
		}
		attachment.Binary = string(value)
		return attachment, nil
	}

	parsedURI, err := parseURIBytes(value)
	if err != nil {
		return model.Attachment{}, fmt.Errorf("%w: ATTACH property URI", icalerr.ErrParseErrorInComponent)
	}
	attachment.URI = parsedURI
	return attachment, nil
}
