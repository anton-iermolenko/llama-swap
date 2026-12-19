// Package logmetrics extracts optional request metrics from managed server logs.
package logmetrics

import (
	"fmt"
	"regexp"
)

// Config defines named-capture expressions supplied by the model configuration.
type Config struct {
	Patterns []string `yaml:"patterns" json:"patterns,omitempty"`
}

var fields = map[string]bool{
	"request_id": true, "input_tokens": true, "output_tokens": true, "cache_tokens": true,
	"prompt_per_second": true, "tokens_per_second": true, "draft_tokens": true,
	"draft_acc_tokens": true,
	"reasoning_tokens": true,
}

func (c Config) compile() ([]*regexp.Regexp, error) {
	if len(c.Patterns) == 0 || len(c.Patterns) > 16 {
		return nil, fmt.Errorf("logMetrics needs 1 to 16 patterns")
	}
	var result []*regexp.Regexp
	hasSummary := false
	for _, pattern := range c.Patterns {
		if len(pattern) > 4096 {
			return nil, fmt.Errorf("logMetrics pattern exceeds 4096 bytes")
		}
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("logMetrics pattern: %w", err)
		}
		seen := map[string]bool{}
		for _, name := range re.SubexpNames() {
			if name == "" {
				continue
			}
			if !fields[name] || seen[name] {
				return nil, fmt.Errorf("invalid or duplicate logMetrics capture %q", name)
			}
			seen[name] = true
		}
		if len(seen) == 0 || (len(seen) == 1 && seen["request_id"]) {
			return nil, fmt.Errorf("logMetrics pattern needs a metric capture")
		}
		summary := seen["input_tokens"] && seen["output_tokens"]
		if !summary {
			if !seen["draft_tokens"] || !seen["draft_acc_tokens"] {
				return nil, fmt.Errorf("logMetrics pattern must capture whole input/output counts or both draft counters")
			}
			for name := range seen {
				if name != "request_id" && name != "draft_tokens" && name != "draft_acc_tokens" {
					return nil, fmt.Errorf("logMetrics acceptance-only pattern cannot capture %q", name)
				}
			}
		}
		hasSummary = hasSummary || summary
		result = append(result, re)
	}
	if !hasSummary {
		return nil, fmt.Errorf("logMetrics needs a summary pattern capturing input_tokens and output_tokens together")
	}
	return result, nil
}

func (c Config) Validate() error { _, err := c.compile(); return err }
