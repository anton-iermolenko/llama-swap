package capcompat

import (
	"context"
	"testing"

	"github.com/mostlygeek/llama-swap/internal/hint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCapcompat_DetectQEngine(t *testing.T) {
	// Source-derived response shapes, not live captures: QEngine server/app.py
	// at fb7e324f81cf05516e7ebcd82aced3af8eb2c94b, models() and props().
	for _, tc := range []struct {
		name, listing, props   string
		wantImage              bool
		wantContext, propsHits int
	}{
		{"vision", `{"max_model_len":65536,"input_modalities":["text","image"]}`, "", true, 65536, 0},
		{"text", `{"max_model_len":32768,"input_modalities":["text"]}`, `{"modalities":{"vision":true}}`, false, 32768, 0},
		{"older vision", `{"max_model_len":65536}`, `{"modalities":{"vision":true}}`, true, 65536, 1},
		{"older text", `{}`, `{"modalities":{"vision":false},"default_generation_settings":{"n_ctx":8192}}`, false, 8192, 1},
		{"props unavailable", `{"max_model_len":4096}`, "", false, 4096, 1},
		{"unknown modality", `{"input_modalities":["text","unknown"]}`, "", false, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := tc.listing[:len(tc.listing)-1]
			if len(entry) > 1 {
				entry += ","
			}
			entry += `"id":"served-model","owned_by":"QEngine"}`
			routes := map[string][]byte{"/v1/models": []byte(`{"object":"list","data":[` + entry + `]}`)}
			if tc.props != "" {
				routes["/props"] = []byte(tc.props)
			}
			up := newUpstream(t, routes)
			info, err := Detect(context.Background(), up.client(t), "configured-alias")
			require.NoError(t, err)
			assert.Equal(t, hint.QEngine, info.Upstream)
			wantIn := []string{"text"}
			if tc.wantImage {
				wantIn = append(wantIn, "image")
			}
			assert.Equal(t, wantIn, info.Capabilities.In)
			assert.Equal(t, []string{"text"}, info.Capabilities.Out)
			assert.Equal(t, tc.wantContext, info.Capabilities.Context)
			assert.False(t, info.Capabilities.Tools, "tools are not advertised by these endpoints")
			assert.Equal(t, tc.propsHits, up.hits["/props"])
		})
	}
}

func TestCapcompat_QEngineSelectsModel(t *testing.T) {
	up := newUpstream(t, map[string][]byte{
		"/v1/models": []byte(`{"data":[{"id":"text","owned_by":"qengine","input_modalities":["text"],"max_model_len":4096},{"id":"vision","owned_by":"qengine","input_modalities":["text","image"],"max_model_len":8192}]}`),
	})
	info, err := Detect(context.Background(), up.client(t), "vision")
	require.NoError(t, err)
	assert.Equal(t, []string{"text", "image"}, info.Capabilities.In)
	assert.Equal(t, 8192, info.Capabilities.Context)
}
