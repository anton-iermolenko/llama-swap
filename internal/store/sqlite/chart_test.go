package sqlite

import (
	"context"
	"github.com/mostlygeek/llama-swap/internal/store"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestActivity_ChartWindowKeepsRecentSuccessfulChats(t *testing.T) {
	st, err := New("", "")
	require.NoError(t, err)
	defer st.Close()
	ctx := context.Background()
	for i := 0; i < store.ActivityChartWindow+3; i++ {
		_, err := st.Activity().Insert(ctx, store.ActivityLogEntry{Timestamp: time.Unix(int64(i), 0), Model: "ninfer", Task: "chat", RespStatusCode: 200,
			Tokens: store.TokenMetrics{PromptPerSecond: 2400, TokensPerSecond: 109.2, DraftTokens: 120, DraftAccTokens: 117}})
		require.NoError(t, err)
	}
	for _, entry := range []store.ActivityLogEntry{
		{Model: "count-only", Task: "token_count", RespStatusCode: 200},
		{Model: "failed", Task: "chat", RespStatusCode: 500},
		{Model: "qengine", Task: "chat", RespStatusCode: 200, Tokens: store.TokenMetrics{PromptPerSecond: -1, TokensPerSecond: -1, DraftTokens: 100, DraftAccTokens: 0}},
	} {
		_, err := st.Activity().Insert(ctx, entry)
		require.NoError(t, err)
	}
	stats, err := st.Activity().Stats(ctx, store.ActivityStatsQuery{Recent: true})
	require.NoError(t, err)
	require.Len(t, stats.Recent, 5000)
	require.Equal(t, 5000, stats.ChartWindow)
	require.Equal(t, "qengine", stats.Recent[0].Model)
	require.Equal(t, 0.0, stats.Recent[0].Acceptance)
	require.Equal(t, 97.5, stats.Recent[1].Acceptance)
	require.Equal(t, 2400.0, stats.Recent[1].Prefill)
	require.Equal(t, 109.2, stats.Recent[1].Decode)
	require.Equal(t, 5, stats.Recent[4999].ID)
	require.Nil(t, stats.PromptHistogram, "recent mode does not scan the entire history for histograms")
	filtered, err := st.Activity().Stats(ctx, store.ActivityStatsQuery{Recent: true, Model: "qengine"})
	require.NoError(t, err)
	require.Len(t, filtered.Recent, 1)
	require.Equal(t, "qengine", filtered.Recent[0].Model)
	empty, err := st.Activity().Stats(ctx, store.ActivityStatsQuery{Recent: true, Model: "absent"})
	require.NoError(t, err)
	require.Empty(t, empty.Recent)
}
