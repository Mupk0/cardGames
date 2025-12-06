// Package util provides optimized JSON serialization utilities.
package util

import (
	"bytes"
	"encoding/json"
	"fmt"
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
		return nil, fmt.Errorf("marshal JSON: encode: %w", err)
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
