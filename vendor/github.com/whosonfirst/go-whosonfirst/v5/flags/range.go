package flags

// RangeFlag defines a numeric range that can be compared against other ranges.
type RangeFlag interface {
	// MatchesAny returns a boolean value indicating whether the flag matches any of the other ranges.
	MatchesAny(...RangeFlag) bool
	// MatchesAll returns a boolean value indicating whether the flag matches all of the other ranges.
	MatchesAll(...RangeFlag) bool
	// Above(...RangeFlag) bool
	// Below(...RangeFlag) bool
	// Between(...RangeFlag) bool

	// Min returns the lower bound of the range.
	Min() float64
	// Max returns the upper bound of the range.
	Max() float64
}

// Float64RangeFlag is a RangeFlag defined by float64 minimum and maximum values.
type Float64RangeFlag struct {
	// RangeFlag is the embedded interface; it is left nil and its methods are implemented by Float64RangeFlag.
	RangeFlag
	// min is the lower bound of the range.
	min float64
	// max is the upper bound of the range.
	max float64
}

// NewFloat64RangeFlag returns a new RangeFlag for the range 'min' to 'max'.
func NewFloat64RangeFlag(min float64, max float64) RangeFlag {

	fl := &Float64RangeFlag{
		min: min,
		max: max,
	}

	return fl
}

// Min returns the lower bound of the range.
func (fl *Float64RangeFlag) Min() float64 {
	return fl.min
}

// Max returns the upper bound of the range.
func (fl *Float64RangeFlag) Max() float64 {
	return fl.max
}

// MatchesAny returns true if any of 'others' overlaps this range (bounds are inclusive).
func (fl *Float64RangeFlag) MatchesAny(others ...RangeFlag) bool {

	matches := false

	for _, o := range others {

		if o.Max() >= fl.Min() && o.Min() <= fl.Max() {
			matches = true
			break
		}
	}

	return matches
}

// MatchesAll returns true only if every one of 'others' overlaps this range (bounds are inclusive).
func (fl *Float64RangeFlag) MatchesAll(others ...RangeFlag) bool {

	matches := 0

	for _, o := range others {

		if o.Max() < fl.Min() || o.Min() > fl.Max() {
			break
		} else {
			matches += 1
		}
	}

	if matches != len(others) {
		return false
	}

	return true
}
