package store

import (
	"encoding/json"
	"testing"
)

// INV-30: what run --ok called an answer before 0.6.0 is one for ever.
func TestAnOldRunWithItsOwnExitCodes(t *testing.T) {
	for record, failed := range map[string]bool{`{"exit":1,"ok":[0,1]}`: false, `{"exit":2,"ok":[0,1]}`: true, `{"exit":1}`: true, `{"exit":0}`: false} {
		var r Run
		if err := json.Unmarshal([]byte(record), &r); err != nil || r.Failed() != failed {
			t.Error(record, err, r.Failed())
		}
	}
}
