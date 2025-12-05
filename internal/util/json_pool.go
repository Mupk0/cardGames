// Package util provides optimized JSON serialization utilities.
package util

import (
	"bytes"
	"encoding/json"
	"sync"
)

var (
	// bufferPool provides a pool of buffers for JSON encoding
	bufferPool = sync.Pool{
		New: func() interface{} {
			return new(bytes.Buffer)
		},
	}
)

// MarshalJSON efficiently marshals data to JSON using pooled buffers and encoders.
// This is more efficient than json.Marshal for high-frequency operations.
func MarshalJSON(v interface{}) ([]byte, error) {
	// Get a buffer from the pool
	buf := bufferPool.Get().(*bytes.Buffer)
	defer func() {
		buf.Reset()
		bufferPool.Put(buf)
	}()

	// Create encoder with buffer (encoder is tied to buffer, so we create new one)
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false) // Disable HTML escaping for better performance

	// Encode to buffer
	if err := enc.Encode(v); err != nil {
		return nil, err
	}

	// Copy buffer contents (encoder adds newline, so we trim it)
	result := buf.Bytes()
	if len(result) > 0 && result[len(result)-1] == '\n' {
		result = result[:len(result)-1]
	}

	// Make a copy since the buffer will be reused
	output := make([]byte, len(result))
	copy(output, result)
	return output, nil
}

// MarshalJSONFast marshals data to JSON with minimal allocations.
// For simple types, this can be faster than MarshalJSON.
func MarshalJSONFast(v interface{}) ([]byte, error) {
	// For simple cases, use standard json.Marshal
	// For complex cases with high frequency, use MarshalJSON
	return json.Marshal(v)
}

