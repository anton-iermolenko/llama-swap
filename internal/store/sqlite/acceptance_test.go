package sqlite

import (
	"context"
	"database/sql"
	"github.com/mostlygeek/llama-swap/internal/store"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestActivity_AcceptanceHistogramAndSort(t *testing.T) {
	st, err := New("", "")
	require.NoError(t, err)
	defer st.Close()
	ctx := context.Background()
	for _, pair := range [][2]int{{100, 50}, {200, 0}, {10, -1}, {0, 0}, {10, 11}, {-1, -1}} {
		_, err := st.Activity().Insert(ctx, store.ActivityLogEntry{Model: "m", Tokens: store.TokenMetrics{DraftTokens: pair[0], DraftAccTokens: pair[1]}})
		require.NoError(t, err)
	}
	stats, err := st.Activity().Stats(ctx, store.ActivityStatsQuery{Model: "m"})
	require.NoError(t, err)
	require.NotNil(t, stats.AcceptanceHistogram)
	require.Equal(t, 0.0, stats.AcceptanceHistogram.Min)
	require.Equal(t, 50.0, stats.AcceptanceHistogram.Max)
	require.Equal(t, 25.0, stats.AcceptanceHistogram.P50)
	page, err := st.Activity().List(ctx, store.ActivityQuery{Sort: "acceptance_rate", Order: "desc"})
	require.NoError(t, err)
	require.Equal(t, 50, page.Data[0].Tokens.DraftAccTokens)
	require.Equal(t, 0, page.Data[1].Tokens.DraftAccTokens)
	stats, err = st.Activity().Stats(ctx, store.ActivityStatsQuery{Model: "other"})
	require.NoError(t, err)
	require.Nil(t, stats.AcceptanceHistogram)
}

func TestActivity_DelayedMetricsKeepIdentityAndDoNotRecreatePrunedRows(t *testing.T) {
	st, err := New("", "")
	require.NoError(t, err)
	defer st.Close()
	ctx := context.Background()
	entry, err := st.Activity().Insert(ctx, store.ActivityLogEntry{
		Model: "m", CaptureID: "capture-original", Metadata: map[string]string{"caller": "test"},
		Tokens: store.TokenMetrics{InputTokens: 7226, OutputTokens: 316, CachedTokens: 7111, ReasoningTokens: -1, DraftRounds: -1, PromptPerSecond: -1, TokensPerSecond: -1, DraftTokens: -1, DraftAccTokens: -1, PromptMs: 290, DecodeMs: 3670, QueueMs: 12, CacheRestoreMs: 30},
	})
	require.NoError(t, err)
	tokens := entry.Tokens
	tokens.PromptPerSecond, tokens.TokensPerSecond = 396.9, 86.1
	tokens.DraftTokens, tokens.DraftAccTokens = 267, 180
	tokens.ReasoningTokens = 73
	updated, err := st.Activity().EnrichMetrics(ctx, entry.ID, tokens)
	require.NoError(t, err)
	require.Equal(t, entry.ID, updated.ID)
	require.Equal(t, entry.CaptureID, updated.CaptureID)
	require.Equal(t, entry.Tokens.InputTokens, updated.Tokens.InputTokens)
	require.Equal(t, entry.Tokens.CachedTokens, updated.Tokens.CachedTokens)
	require.Equal(t, "test", updated.Metadata["caller"])
	require.Equal(t, "logs", updated.Metadata["metrics_fallback"])
	require.Equal(t, tokens, updated.Tokens)
	// A later log summary cannot replace an already reported reasoning count.
	tokens.ReasoningTokens = 100
	updated, err = st.Activity().EnrichMetrics(ctx, entry.ID, tokens)
	require.NoError(t, err)
	require.Equal(t, 73, updated.Tokens.ReasoningTokens)
	stats, err := st.Activity().Stats(ctx, store.ActivityStatsQuery{})
	require.NoError(t, err)
	require.Equal(t, 1, stats.TotalRequests)
	require.InDelta(t, 100.0*180/267, stats.AcceptanceHistogram.P50, 1e-9)
	_, err = st.Activity().Insert(ctx, store.ActivityLogEntry{Model: "m"})
	require.NoError(t, err)
	require.NoError(t, st.Activity().Prune(ctx, 1))
	_, err = st.Activity().EnrichMetrics(ctx, entry.ID, tokens)
	require.ErrorIs(t, err, sql.ErrNoRows)
	page, err := st.Activity().List(ctx, store.ActivityQuery{})
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
}

func TestActivity_ReasoningEnrichmentPreservesReportedZeroAndBounds(t *testing.T) {
	st, err := New("", "")
	require.NoError(t, err)
	defer st.Close()
	ctx := context.Background()
	for _, tc := range []struct{ reported, logged, want int }{
		{-1, 0, 0}, {-1, 73, 73}, {-1, 81, -1}, {-1, -1, -1}, {0, 73, 0}, {17, 73, 17},
	} {
		entry, err := st.Activity().Insert(ctx, store.ActivityLogEntry{
			Model: "m", Tokens: store.TokenMetrics{OutputTokens: 80, ReasoningTokens: tc.reported},
		})
		require.NoError(t, err)
		tokens := entry.Tokens
		tokens.ReasoningTokens = tc.logged
		updated, err := st.Activity().EnrichMetrics(ctx, entry.ID, tokens)
		require.NoError(t, err)
		require.Equal(t, tc.want, updated.Tokens.ReasoningTokens)
	}
}
