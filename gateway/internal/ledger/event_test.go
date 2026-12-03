package ledger

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMarshalOmitsUnsetTimestamps(t *testing.T) {
	data, err := json.Marshal(Event{Type: "request", RequestID: "req-1"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "0001-01-01") {
		t.Fatalf("zero timestamp serialized: %s", data)
	}
}
