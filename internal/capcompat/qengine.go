package capcompat

import (
	"context"
	"slices"
	"strings"

	"github.com/mostlygeek/llama-swap/internal/config"
	"github.com/mostlygeek/llama-swap/internal/hint"
)

// qEngineProber reads enabled image input from the selected model's listing.
// Older builds omit input_modalities; their /props modalities.vision reports
// the same runtime flag. Neither endpoint reports tool support.
type qEngineProber struct{}

var _ Prober = qEngineProber{}

func (qEngineProber) Name() string                          { return "qengine" }
func (qEngineProber) Upstream(ModelsResponse) hint.Upstream { return hint.QEngine }
func (qEngineProber) Matches(models ModelsResponse) bool {
	return strings.EqualFold(models.OwnedBy(), "qengine")
}

func (qEngineProber) Probe(ctx context.Context, c *Client, models ModelsResponse, modelName string) (config.ModelCapConfig, error) {
	caps := listingOnlyCaps(models, modelName)
	entry, _ := models.Find(modelName)
	if entry.InputModalities != nil {
		if slices.Contains(entry.InputModalities, "image") {
			caps.In = append(caps.In, "image")
		}
		return caps, nil
	}

	var props struct {
		Modalities struct {
			Vision bool `json:"vision"`
		} `json:"modalities"`
		Settings struct {
			Context int `json:"n_ctx"`
		} `json:"default_generation_settings"`
	}
	if err := c.GetJSON(ctx, "/props", &props); err != nil {
		// Keep identification and listing context even when this optional
		// endpoint is unavailable. Explicit capability settings still win.
		c.Warnf("capcompat: QEngine /props unavailable: %v", err)
		return caps, nil
	}
	if props.Modalities.Vision {
		caps.In = append(caps.In, "image")
	}
	if caps.Context == 0 && props.Settings.Context > 0 {
		caps.Context = props.Settings.Context
	}
	return caps, nil
}
