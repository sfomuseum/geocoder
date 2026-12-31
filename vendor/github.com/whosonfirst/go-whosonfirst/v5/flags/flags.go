package flags

// ExistentialFlag represents a Who's On First existential flag: 1 means true,
// 0 means false, and -1 means unknown or to be determined.
type ExistentialFlag interface {
	// StringFlag returns the flag value (-1, 0 or 1) as a string.
	StringFlag() string
	// Flag returns the flag value: 1 (true), 0 (false) or -1 (unknown).
	Flag() int64
	// IsTrue returns a boolean value indicating whether the flag is true.
	IsTrue() bool
	// IsFalse returns a boolean value indicating whether the flag is false. Implementations differ on unknown
	// values: KnownUnknownFlag reports them as false, NullFlag does not.
	IsFalse() bool
	// IsKnown returns a boolean value indicating whether the flag is true or false (not -1).
	IsKnown() bool
	// MatchesAny returns a boolean value indicating whether the flag matches any record in a set of ExistentialFlag instances.
	MatchesAny(...ExistentialFlag) bool
	// MatchesAll returns a boolean value indicating whether the flag matches all records in a set of ExistentialFlag instances.
	MatchesAll(...ExistentialFlag) bool
	// String returns a human-readable representation of the flag.
	String() string
}

// AlternateGeometryFlag identifies whether to match alternate geometries and which sources to allow.
type AlternateGeometryFlag interface {
	// MatchesAny returns a boolean value indicating whether the flag matches any record in a set of AlternateGeometryFlag instances.
	MatchesAny(...AlternateGeometryFlag) bool
	// MatchesAll returns a boolean value indicating whether the flag matches all records in a set of AlternateGeometryFlag instances.
	MatchesAll(...AlternateGeometryFlag) bool
	// IsAlternateGeometry returns a boolean value indicating whether the flag refers to an alternate geometry.
	IsAlternateGeometry() bool
	// Label returns the alternate geometry label (source) the flag is for.
	Label() string
	// String returns a string representation of the flag.
	String() string
}

// DateFlag provides a common interface for querying Who's On First records using date ranges.
type DateFlag interface {
	// MatchesAll returns a boolean value indicating whether the flag matches all records in a set of DateFlag instances.
	MatchesAll(...DateFlag) bool
	// MatchesAny returns a boolean value indicating whether the flag matches any record in a set of DateFlag instances.
	MatchesAny(...DateFlag) bool
	// InnerRange returns the min, max numeric values representing the inner range of allowable dates for a DateFlag instance.
	InnerRange() (*int64, *int64)
	// OuterRange returns the min, max numeric values representing the outer range of allowable dates for a DateFlag instance.
	OuterRange() (*int64, *int64)
	// String returns a string representation of the flag.
	String() string
}

// PlacetypeFlag provides a common interface for querying Who's On First records using well-defined placetypes.
type PlacetypeFlag interface {
	// MatchesAny returns a boolean value indicating whether the flag matches any record in a set of PlacetypeFlag instances.
	MatchesAny(...PlacetypeFlag) bool
	// MatchesAll returns a boolean value indicating whether the flag matches all records in a set of PlacetypeFlag instances.
	MatchesAll(...PlacetypeFlag) bool
	// Placetype returns the placetype name the flag is for.
	Placetype() string
	// String returns a string representation of the flag.
	String() string
}

// CustomFlag provides a common interface for querying Who's On First records with non-standard (custom) flag types.
type CustomFlag interface {
	// MatchesAny returns a boolean value indicating whether the flag matches any record in a set of CustomFlag instances.
	MatchesAny(...CustomFlag) bool
	// MatchesAll returns a boolean value indicating whether the flag matches all records in a set of CustomFlag instances.
	MatchesAll(...CustomFlag) bool
	// String returns the flag's value as a string.
	String() string
}
