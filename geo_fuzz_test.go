package geocoder

import (
	"testing"
)

// FuzzStringBoundsToOrbBounds verifies that StringBoundsToOrbBounds safely
// parses arbitrary client-supplied bounding box strings without panicking.
//
// For every fuzzed input, if parsing succeeds without an error, the returned
// bounding box must be non-nil and non-empty.
//
// Run directly with:
//
//	go test -fuzz=FuzzStringBoundsToOrbBounds -fuzztime=10s .
func FuzzStringBoundsToOrbBounds(f *testing.F) {

	seeds := []string{
		"",
		"-122.5,37.7,-122.3,37.85",
		" -180 , -90 , 180 , 90 ",
		"1,2,3",
		"1,2,3,4,5",
		"NaN,0,1,1",
		"-Inf,0,Inf,1",
		"not,a,bounding,box",
	}

	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {

		bounds, err := StringBoundsToOrbBounds(input)

		if err != nil {
			return
		}

		if bounds == nil {
			t.Fatalf("StringBoundsToOrbBounds(%q) returned nil bounds with nil error", input)
		}

		if bounds.IsEmpty() {
			t.Fatalf("StringBoundsToOrbBounds(%q) returned empty bounds with nil error", input)
		}
	})
}
