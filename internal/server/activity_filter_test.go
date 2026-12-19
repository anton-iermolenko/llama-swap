package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mostlygeek/llama-swap/internal/store"
	"github.com/stretchr/testify/require"
)

func TestServer_ActivityHideZeroTokens(t *testing.T) {
	s := newTestServer(newStubRouter(nil, ""), newStubRouter(nil, ""))
	t.Cleanup(func() { s.store.Close() })
	for _, counts := range [][2]int{{0, 0}, {0, 0}, {10, 0}, {0, 10}, {-1, 0}, {0, -1}, {-1, -1}} {
		_, ok := s.metrics.queueMetrics(ActivityLogEntry{
			Model: "ninfer", Task: "token_count",
			Tokens: TokenMetrics{InputTokens: counts[0], OutputTokens: counts[1]},
		})
		require.True(t, ok)
	}
	for _, tc := range []struct {
		query string
		ids   []int
		total int
		pages int
	}{
		{"?hide_zero_tokens=true&limit=2", []int{3, 4}, 5, 3},
		{"?hide_zero_tokens=true&limit=2&page=3", []int{7}, 5, 3},
		{"?hide_zero_tokens=true&min_id=4&model=ninfer&limit=2", []int{4, 5}, 4, 2},
		{"?hide_zero_tokens=false&limit=2", []int{1, 2}, 7, 4},
		{"?limit=2", []int{1, 2}, 7, 4},
	} {
		t.Run(tc.query, func(t *testing.T) {
			w := httptest.NewRecorder()
			s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/metrics/activity"+tc.query+"&sort=id&order=asc", nil))
			require.Equal(t, http.StatusOK, w.Code)
			var page store.ActivityPage
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
			require.Equal(t, tc.total, page.Total)
			require.Equal(t, tc.pages, page.TotalPages)
			ids := make([]int, len(page.Data))
			for i, row := range page.Data {
				ids[i] = row.ID
			}
			require.Equal(t, tc.ids, ids)
		})
	}
	invalid := httptest.NewRecorder()
	s.ServeHTTP(invalid, httptest.NewRequest(http.MethodGet, "/api/metrics/activity?hide_zero_tokens=nope", nil))
	require.Equal(t, http.StatusBadRequest, invalid.Code)
}
