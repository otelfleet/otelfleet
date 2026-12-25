package otelconfig

import (
	"fmt"
	"regexp"
	"strings"
)

// These rules mirror go.opentelemetry.io/collector/component/identifiable.go.
var (
	typeRegexp = regexp.MustCompile(`^[a-zA-Z][0-9a-zA-Z_]{0,62}$`)
	nameRegexp = regexp.MustCompile(`^[^\pZ\pC\pS]+$`)
)

// ID is a parsed component identifier of the form "type" or "type/name".
type ID struct {
	Type string
	Name string
}

func (id ID) String() string {
	if id.Name == "" {
		return id.Type
	}
	return id.Type + "/" + id.Name
}

// ParseID parses and validates a component ID, following the same rules as
// component.ID.UnmarshalText in the collector.
func ParseID(s string) (ID, error) {
	typeStr, nameStr, hasName := strings.Cut(s, "/")
	typeStr = strings.TrimSpace(typeStr)

	if typeStr == "" {
		if hasName {
			return ID{}, fmt.Errorf("in %q id: the part before / should not be empty", s)
		}
		return ID{}, fmt.Errorf("id must not be empty")
	}

	if hasName {
		nameStr = strings.TrimSpace(nameStr)
		if nameStr == "" {
			return ID{}, fmt.Errorf("in %q id: the part after / should not be empty", s)
		}
		if err := validateName(nameStr); err != nil {
			return ID{}, fmt.Errorf("in %q id: %w", s, err)
		}
	}

	if !typeRegexp.MatchString(typeStr) {
		return ID{}, fmt.Errorf("in %q id: invalid character(s) in type %q", s, typeStr)
	}
	return ID{Type: typeStr, Name: nameStr}, nil
}

func validateName(nameStr string) error {
	if len(nameStr) > 1024 {
		return fmt.Errorf("name %q is longer than 1024 characters (%d characters)", nameStr, len(nameStr))
	}
	if !nameRegexp.MatchString(nameStr) {
		return fmt.Errorf("invalid character(s) in name %q", nameStr)
	}
	return nil
}
