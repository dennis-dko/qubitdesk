package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/common"
	"github.com/dennis-dko/timepulse/internal/domain/model"
	appconfig "github.com/dennis-dko/timepulse/internal/infrastructure/config"
)

// TelemetryResponse carries the administered metrics and tracing settings
// together with what this process is actually doing.
//
// Both, because they disagree until the next restart, and a screen that showed
// only the stored values would report tracing as configured while no span had
// been exported since it was saved.
type TelemetryResponse struct {
	// Configured holds only what has been administered; an absent field follows
	// the configuration file.
	Configured model.Telemetry `json:"configured"`

	// Active is what this process is serving and exporting right now.
	Active ActiveTelemetry `json:"active"`

	// File is what the configuration file says, which is what every setting
	// nobody stored follows - shown as the value of such a field rather than as
	// an empty one, so an installation configured through its file does not look
	// unconfigured.
	File ActiveTelemetry `json:"file"`

	// RestartRequired is whether a restart would change anything, answered by
	// the same rule as the restart card. GoFr binds the metrics port and builds
	// the trace exporter at start-up, so nothing but the log level can take
	// effect sooner.
	RestartRequired bool `json:"restartRequired"`

	// Version is what the card sends back with a save; see SettingsHandler.saving.
	Version string `json:"version"`
}

// ActiveTelemetry is the telemetry in force in this process, on the wire.
type ActiveTelemetry struct {
	LogLevel string `json:"logLevel"`

	MetricsServed bool   `json:"metricsServed"`
	MetricsPort   int    `json:"metricsPort"`
	MetricsPath   string `json:"metricsPath"`

	// TraceExporter is empty when spans go nowhere, which is the default.
	TraceExporter string  `json:"traceExporter"`
	TracerURL     string  `json:"tracerUrl"`
	TracerRatio   float64 `json:"tracerRatio"`
}

func newActiveTelemetry(t appconfig.Telemetry) ActiveTelemetry {
	return ActiveTelemetry{
		LogLevel:      t.LogLevel,
		MetricsServed: t.MetricsServed(),
		MetricsPort:   t.MetricsPort,
		MetricsPath:   appconfig.MetricsPath,
		TraceExporter: t.TraceExporter,
		TracerURL:     t.TracerURL,
		TracerRatio:   t.TracerRatio,
	}
}

// Telemetry handles GET /api/v1/settings/telemetry.
func (h *SettingsHandler) Telemetry(c *gofr.Context) (any, error) {
	if err := h.requireAdmin(c); err != nil {
		return nil, err
	}

	configured, err := h.settings.Telemetry(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return TelemetryResponse{
		Configured: configured,
		Version:    common.Version(configured),
		Active:     h.active(),
		File:       newActiveTelemetry(h.fileTelemetry),
	}, nil
}

// SaveTelemetry handles PUT /api/v1/settings/telemetry.
//
// The settings are written to the database and read back out of it before
// gofr.New() on the next start; they are deliberately not applied to the running
// process. Switching the metrics listener or replacing the trace provider under
// live requests would mean reimplementing what GoFr does at start-up and mutating
// a global while it is in use, for a convenience nobody asked for.
func (h *SettingsHandler) SaveTelemetry(c *gofr.Context) (any, error) {
	if err := h.requireAdmin(c); err != nil {
		return nil, err
	}

	var req struct {
		model.Telemetry

		Version string `json:"version"`
	}

	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	h.saving.Lock()
	defer h.saving.Unlock()

	current, err := h.settings.Telemetry(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := common.RequireUnchanged(req.Version, common.Version(current)); err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.settings.SaveTelemetry(c, req.Telemetry); err != nil {
		return nil, toHTTPError(err)
	}

	// Read back rather than echo: the collector address is trimmed on the way in,
	// and an exporter of "off" clears it, so echoing the request would show a
	// setting the next start is not going to use.
	stored, err := h.settings.Telemetry(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	// In force from the next line written, rather than from the next start. An
	// empty value means "follow the configuration file", which is a value only
	// main knows - so it is passed through as the empty string and resolved
	// there.
	if h.logLevel != nil {
		level := ""
		if stored.LogLevel != nil {
			level = *stored.LogLevel
		}

		h.logLevel(level)
	}

	return TelemetryResponse{
		Configured: stored,
		Version:    common.Version(stored),
		Active:     h.active(),
		File:       newActiveTelemetry(h.fileTelemetry),

		// The log level is exempt now, so a save that changed only that needs
		// nothing further. Everything else here is still built inside gofr.New().
		RestartRequired: h.aSaveNeedsARestart(stored),
	}, nil
}

// aSaveNeedsARestart reports whether the settings just stored need a restart to
// take effect.
//
// By the restart card's own rule rather than a comparison of its own. This had
// one, and it had both mistakes the card was once corrected for: it compared the
// metrics only in the direction of switching them off, and it read a setting
// cleared back to the configuration file as no change.
func (h *SettingsHandler) aSaveNeedsARestart(stored model.Telemetry) bool {
	return len(telemetryPending(stored, h.fileTelemetry, h.activeTelemetry, h.logLevel != nil)) > 0
}

// active is what this process is doing now, with the log level read live where
// it can be: that one is no longer whatever the process started with.
func (h *SettingsHandler) active() ActiveTelemetry {
	out := newActiveTelemetry(h.activeTelemetry)

	if h.runningLevel != nil {
		if level := h.runningLevel(); level != "" {
			out.LogLevel = level
		}
	}

	return out
}
