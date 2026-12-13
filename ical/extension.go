package ical

import (
	"fmt"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// appendExtensionProperty appends an unrecognized property to XProp or IANAProp.
// Names starting with "X-" (propXExtension) go to XProp; all others go to IANAProp.
// Property names are uppercased before this is called.
// Params are materialized into a fresh map because the caller reuses paramList across lines.
func appendExtensionProperty(xProp, ianaProp *[]model.ExtensionProperty, id propID, name string, value []byte, params paramList) {
	prop := model.ExtensionProperty{
		Name:   name,
		Value:  string(value),
		Params: params.toMap(),
	}
	if id == propXExtension || (len(name) >= 2 && name[0] == 'X' && name[1] == '-') {
		*xProp = append(*xProp, prop)
		return
	}
	*ianaProp = append(*ianaProp, prop)
}

// parseExtensionProperty handles the fallback after a component has handled
// its own properties. A misplaced standard property cannot be an extension.
func parseExtensionProperty(xProp, ianaProp *[]model.ExtensionProperty, id propID, name string, value []byte, params paramList) error {
	// No RFC-5545 property starts with "X-", so propXExtension bypasses isRFCDefined.
	if id != propXExtension && isRFCDefined(id) {
		return fmt.Errorf("%w: %s", icalerr.ErrPropertyNotAllowed, name)
	}
	appendExtensionProperty(xProp, ianaProp, id, name, value, params)
	return nil
}
