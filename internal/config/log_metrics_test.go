package config

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestConfig_LogMetrics(t *testing.T) {
	for _, value := range []string{`{patterns: ['p=(?P<input_tokens>\d+) o=(?P<output_tokens>\d+)']}`, `{patterns: ['p=(?P<input_tokens>\d+) o=(?P<output_tokens>\d+) reason=(?P<reasoning_tokens>\d+)']}`, `{patterns: ['p=(?P<input_tokens>\d+) o=(?P<output_tokens>\d+) speed=(?P<tokens_per_second>[\d.]+)', 'accepted=(?P<draft_acc_tokens>\d+) drafted=(?P<draft_tokens>\d+)']}`} {
		cfg, err := LoadConfigFromReader(strings.NewReader("models:\n  m:\n    cmd: echo test\n    proxy: http://localhost:8080\n    logMetrics: " + value + "\n"))
		require.NoError(t, err)
		require.NotNil(t, cfg.Models["m"].LogMetrics)
	}
	for _, value := range []string{`{}`, `{patterns: []}`, `{patterns: ['[']}`} {
		_, err := LoadConfigFromReader(strings.NewReader("models:\n  m:\n    cmd: echo test\n    logMetrics: " + value + "\n"))
		require.Error(t, err)
	}
}

func TestConfig_LogMetricsExamples(t *testing.T) {
	data, err := os.ReadFile("../../docs/log-metrics.example.yaml")
	require.NoError(t, err)
	cfg, err := LoadConfigFromReader(strings.NewReader(string(data)))
	require.NoError(t, err)
	require.Len(t, cfg.Models["ninfer"].LogMetrics.Patterns, 1)
	require.Len(t, cfg.Models["qengine"].LogMetrics.Patterns, 2)
}
