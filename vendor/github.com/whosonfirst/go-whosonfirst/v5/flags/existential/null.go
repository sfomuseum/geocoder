package existential

import (
	"strconv"

	"github.com/whosonfirst/go-whosonfirst/v5/flags"
)

// NullFlag is an ExistentialFlag with an unknown (-1) value that matches everything.
type NullFlag struct {
	// ExistentialFlag is the embedded interface; it is left nil and its methods are implemented by NullFlag.
	flags.ExistentialFlag
}

// NewNullFlag returns a new NullFlag. The error is always nil.
func NewNullFlag() (flags.ExistentialFlag, error) {

	n := NullFlag{}
	return &n, nil
}

// StringFlag returns "-1".
func (f *NullFlag) StringFlag() string {
	return strconv.FormatInt(f.Flag(), 10)
}

// Flag returns -1.
func (f *NullFlag) Flag() int64 {
	return -1
}

// IsTrue always returns false.
func (f *NullFlag) IsTrue() bool {
	return false
}

// IsFalse always returns false.
func (f *NullFlag) IsFalse() bool {
	return false
}

// IsKnown always returns false.
func (f *NullFlag) IsKnown() bool {
	return false
}

// MatchesAny always returns true.
func (f *NullFlag) MatchesAny(others ...flags.ExistentialFlag) bool {
	return true
}

// MatchesAll always returns true.
func (f *NullFlag) MatchesAll(others ...flags.ExistentialFlag) bool {
	return true
}

// String returns "NULL".
func (f *NullFlag) String() string {
	return "NULL"
}
