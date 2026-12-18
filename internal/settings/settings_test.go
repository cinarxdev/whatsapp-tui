package settings

import (
	"encoding/json"
	"testing"
)

func TestMotionJSON(t *testing.T) {
	for raw, want := range map[string]MotionLevel{
		"true": MotionMedium, "false": MotionOff,
		`"off"`: MotionOff, `"low"`: MotionLow, `"medium"`: MotionMedium, `"high"`: MotionHigh,
		`"unknown"`: MotionMedium, "null": MotionMedium, "1": MotionMedium,
	} {
		s := Default()
		if err := json.Unmarshal([]byte(`{"motion":`+raw+`,"avatars":false}`), &s); err != nil || s.Motion != want || s.Avatars {
			t.Errorf("motion %s: %v, %v", raw, s, err)
		}
		out, err := json.Marshal(s)
		var saved map[string]json.RawMessage
		if err != nil || json.Unmarshal(out, &saved) != nil || string(saved["motion"]) != `"`+string(want)+`"` {
			t.Errorf("motion %s saved as %s", raw, out)
		}
	}
}
