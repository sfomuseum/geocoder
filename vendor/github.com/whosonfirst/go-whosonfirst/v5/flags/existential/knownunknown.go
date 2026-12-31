package existential

import (
	"fmt"
	"strconv"

	"github.com/whosonfirst/go-whosonfirst/v5/flags"
)

// KnownUnknownFlag is an ExistentialFlag with a value of 1 (true), 0 (false) or -1 (unknown).
type KnownUnknownFlag struct {
	// ExistentialFlag is the embedded interface; it is left nil and its methods are implemented by KnownUnknownFlag.
	flags.ExistentialFlag
	// flag is the flag value: 1, 0 or -1.
	// See https://github.com/whosonfirst/go-whosonfirst-flags/issues/2
	flag int64
	// status is true only if the flag value is 1.
	status bool
	// confidence is true if the flag value is 0 or 1.
	confidence bool
}

// NewKnownUnknownFlagsArray returns a flag for each of 'values' (see NewKnownUnknownFlag), or the first error encountered.
func NewKnownUnknownFlagsArray(values ...int64) ([]flags.ExistentialFlag, error) {

	existential_flags := make([]flags.ExistentialFlag, 0)

	for _, v := range values {

		fl, err := NewKnownUnknownFlag(v)

		if err != nil {
			return nil, err
		}

		existential_flags = append(existential_flags, fl)
	}

	return existential_flags, nil
}

// NewKnownUnknownFlag returns a flag for 'i'. Values of 0 and 1 are known false and true; any other value becomes -1 (unknown).
// The error is always nil.
func NewKnownUnknownFlag(i int64) (flags.ExistentialFlag, error) {

	var status bool
	var confidence bool

	switch i {
	case 0:
		status = false
		confidence = true
	case 1:
		status = true
		confidence = true
	default:
		i = -1 // just in case someone passes us garbage
		status = false
		confidence = false
	}

	f := KnownUnknownFlag{
		flag:       i,
		status:     status,
		confidence: confidence,
	}

	return &f, nil
}

// StringFlag returns the flag value as a string.
func (f *KnownUnknownFlag) StringFlag() string {
	return strconv.FormatInt(f.Flag(), 10)
}

// Flag returns the flag value: 1, 0 or -1.
func (f *KnownUnknownFlag) Flag() int64 {
	return f.flag
}

// IsTrue returns true only if the flag value is 1.
func (f *KnownUnknownFlag) IsTrue() bool {
	return f.status == true
}

// IsFalse returns true if the flag value is 0 or -1 (that is, whenever IsTrue is false).
func (f *KnownUnknownFlag) IsFalse() bool {
	return f.status == false
}

// IsKnown returns true if the flag value is 0 or 1.
func (f *KnownUnknownFlag) IsKnown() bool {
	return f.confidence
}

// MatchesAny returns true if any of 'others' has the same flag value.
func (f *KnownUnknownFlag) MatchesAny(others ...flags.ExistentialFlag) bool {

	for _, o := range others {
		if f.Flag() == o.Flag() {
			return true
		}
	}

	return false
}

// MatchesAll returns true if all of 'others' have the same flag value (or there are none).
func (f *KnownUnknownFlag) MatchesAll(others ...flags.ExistentialFlag) bool {

	matches := 0

	for _, o := range others {
		if f.Flag() == o.Flag() {
			matches += 1
		}
	}

	if matches == len(others) {
		return true
	}

	return false
}

// String returns a debugging string describing the flag value and its IsTrue, IsFalse and IsKnown states.
func (f *KnownUnknownFlag) String() string {
	return fmt.Sprintf("FLAG %d IS TRUE %t IS FALSE %t IS  KNOWN %t", f.flag, f.IsTrue(), f.IsFalse(), f.IsKnown())
}
