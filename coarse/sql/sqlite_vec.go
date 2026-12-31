package sql

// Move this in to sfomuseum/go-database/sql

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
)

// SQLiteMatroyshkaDimensions is the sliced vector dimension count used for Matryoshka compression.
const SQLiteMatroyshkaDimensions int = 512

// SQLiteVecDefaultCompression stores full-precision float32 vectors.
const SQLiteVecDefaultCompression string = "none"

// SQLiteVecQuantizeCompression stores binary-quantized vectors.
const SQLiteVecQuantizeCompression string = "quantize"

// SQLiteVecMatroyshkaCompression stores normalized Matryoshka-sliced vectors.
const SQLiteVecMatroyshkaCompression string = "matroyshka"

// SQLiteVecCompressions lists all supported sqlite-vec compression mode names.
var SQLiteVecCompressions = []string{
	SQLiteVecDefaultCompression,
	SQLiteVecQuantizeCompression,
	SQLiteVecMatroyshkaCompression,
}

// IsValidSQLiteCompression reports whether c is a supported sqlite-vec compression mode.
func IsValidSQLiteCompression(c string) bool {
	return slices.Contains(SQLiteVecCompressions, c)
}

// Copied from (because not exported in modernc/sqlite/vec):
// https://github.com/asg017/sqlite-vec-go-bindings/blob/main/cgo/lib.go#L33

// Serializes a float32 list into a vector BLOB that sqlite-vec accepts.
func SerializeFloat32(vector []float32) ([]byte, error) {

	buf := new(bytes.Buffer)

	err := binary.Write(buf, binary.LittleEndian, vector)

	if err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// Compliment method to SerializeFloat32
// https://github.com/asg017/sqlite-vec-go-bindings/blob/main/cgo/lib.go#L33

// DeserializeFloat32 decodes a little-endian float32 vector BLOB returned by sqlite-vec.
func DeserializeFloat32(b []byte) ([]float32, error) {

	if len(b)%4 != 0 {
		return nil, fmt.Errorf("byte slice length %d is not a multiple of 4", len(b))
	}

	n := len(b) / 4           // number of float32 values
	vec := make([]float32, n) // allocate destination slice

	buf := bytes.NewReader(b)

	// binary.Read will read n float32 values into vec
	if err := binary.Read(buf, binary.LittleEndian, vec); err != nil {
		return nil, err
	}
	return vec, nil
}

// DeserializeQuantizedBinary unpacks a binary-quantized vector BLOB into -1.0 / 1.0 float32 values.
func DeserializeQuantizedBinary(data []byte) []float32 {

	// https://alexgarcia.xyz/sqlite-vec/guides/binary-quant.html

	dims := len(data) * 8
	unpacked := make([]float32, dims)

	for i, b := range data {
		for j := range 8 {
			if (b & (1 << (7 - j))) != 0 {
				unpacked[i*8+j] = 1.0
			} else {
				unpacked[i*8+j] = -1.0
			}
		}
	}

	return unpacked
}
