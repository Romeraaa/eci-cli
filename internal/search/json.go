package search

import (
	"encoding/json"
	"io"
)

func encodeJSONLine(w io.Writer, v any) error {
	return json.NewEncoder(w).Encode(v)
}
