package ical

import (
	"fmt"
	"maps"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// appendExtensionProperty appends an unrecognized property to XProp or IANAProp.
// Names starting with "X-" go to XProp; all others go to IANAProp.
// Property names are uppercased before this is called.
// Params are cloned because the caller reuses the parameter map across lines.
func appendExtensionProperty(xProp, ianaProp *[]model.ExtensionProperty, name, value string, params map[string]string) {
	prop := model.ExtensionProperty{
		Name:  name,
		Value: value,
	}
	if len(params) > 0 {
		prop.Params = maps.Clone(params)
	}
	if strings.HasPrefix(name, "X-") {
		*xProp = append(*xProp, prop)
		return
	}
	*ianaProp = append(*ianaProp, prop)
}

// parseExtensionProperty handles the fallback after a component has handled
// its own properties. A misplaced standard property cannot be an extension.
func parseExtensionProperty(xProp, ianaProp *[]model.ExtensionProperty, name, value string, params map[string]string) error {
	if isRFCDefinedProperty(name) {
		return fmt.Errorf("%w: %s", icalerr.ErrPropertyNotAllowed, name)
	}
	appendExtensionProperty(xProp, ianaProp, name, value, params)
	return nil
}

// isRFCDefinedProperty reports whether RFC 5545 defines name.
func isRFCDefinedProperty(name string) bool {
	switch name {
	case model.PropAction,
		model.PropAttach,
		model.PropAttendee,
		model.PropCategories,
		model.PropClass,
		model.PropComment,
		model.PropCompleted,
		model.PropContact,
		model.PropCreated,
		model.PropDescription,
		model.PropDTEnd,
		model.PropDTStamp,
		model.PropDTStart,
		model.PropDue,
		model.PropDuration,
		model.PropExDate,
		model.PropFreeBusy,
		model.PropGeo,
		model.PropLastModified,
		model.PropLocation,
		model.PropOrganizer,
		model.PropPercentComplete,
		model.PropPriority,
		model.PropRDate,
		model.PropRecurrenceID,
		model.PropRelatedTo,
		model.PropRepeat,
		model.PropRequestStatus,
		model.PropResources,
		model.PropRRule,
		model.PropSequence,
		model.PropStatus,
		model.PropSummary,
		model.PropTransp,
		model.PropTrigger,
		model.PropTZID,
		model.PropTZName,
		model.PropTZOffsetFrom,
		model.PropTZOffsetTo,
		model.PropTZURL,
		model.PropUID,
		model.PropURL,
		model.PropCalscale,
		model.PropMethod,
		model.PropProdID,
		model.PropVersion:
		return true
	default:
		return false
	}
}
