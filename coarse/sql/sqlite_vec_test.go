package sql

import (
	"testing"
)

func TestSerializeDeserializeFloat32(t *testing.T) {

	input := []float32{0.0, 1.0, -0.5, 3.25}
	encoded, err := SerializeFloat32(input)

	if err != nil {
		t.Fatalf("SerializeFloat32 failed, %v", err)
	}

	if len(encoded) != len(input)*4 {
		t.Fatalf("Expected %d bytes, got %d", len(input)*4, len(encoded))
	}

	decoded, err := DeserializeFloat32(encoded)

	if err != nil {
		t.Fatalf("DeserializeFloat32 failed, %v", err)
	}

	if len(decoded) != len(input) {
		t.Fatalf("Expected %d floats, got %d", len(input), len(decoded))
	}

	for i, want := range input {
		if decoded[i] != want {
			t.Fatalf("At index %d, expected %v, got %v", i, want, decoded[i])
		}
	}

	_, err = DeserializeFloat32([]byte{1, 2, 3})

	if err == nil {
		t.Fatalf("Expected error for byte slice length not divisible by 4")
	}
}
