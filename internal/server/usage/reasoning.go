package usage

import (
	"math"

	"github.com/tidwall/gjson"
)

// Local Messages servers may extend usage with thinking_tokens. Prefer the
// standard reasoning count when both spellings are present; zero is reported.
func readReasoningUsage(block gjson.Result, dst *int) {
	for _, path := range []string{
		"completion_tokens_details.reasoning_tokens",
		"output_tokens_details.reasoning_tokens",
		"output_tokens_details.thinking_tokens",
	} {
		v := block.Get(path)
		if v.Type != gjson.Number || v.Float() < 0 || v.Float() >= float64(math.MaxInt) || v.Float() != float64(v.Int()) {
			continue
		}
		*dst = int(v.Int())
		return
	}
}
