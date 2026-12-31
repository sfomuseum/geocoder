package properties

import (
	_ "errors"
	"fmt"
)

// MissingPropertyError is the error returned when a required property is missing.
type MissingPropertyError struct {
	// property is the name of the missing property.
	property string
}

// Error returns the error message, naming the missing property.
func (e *MissingPropertyError) Error() string {
	return fmt.Sprintf("Missing '%s' property", e.property)
}

// String returns the same value as Error.
func (e *MissingPropertyError) String() string {
	return e.Error()
}

// MissingProperty returns a new *MissingPropertyError for the property 'prop'.
func MissingProperty(prop string) error {
	return &MissingPropertyError{property: prop}
}
