package moonrakersim

import (
	"maps"
	"slices"
)

const (
	methodWebcamsList    = "server.webcams.list"
	notifyWebcamsChanged = "notify_webcams_changed"
)

func cloneWebcams(webcams []map[string]any) []map[string]any {
	if webcams == nil {
		return nil
	}

	out := make([]map[string]any, 0, len(webcams))
	for _, cam := range webcams {
		out = append(out, maps.Clone(cam))
	}

	return out
}

// answerWebcams answers server.webcams.list. The second result is false for a
// machine without the webcam API.
func (h *Host) answerWebcams(id uint64) (map[string]any, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.webcams == nil {
		return nil, false
	}

	return resultFrame(id, map[string]any{"webcams": cloneWebcams(h.webcams)}), true
}

// SetWebcams replaces the webcam list and sends notify_webcams_changed, with the
// whole new list, to every open connection, as Moonraker does after a webcam
// is added, changed or removed.
func (h *Host) SetWebcams(webcams []map[string]any) {
	h.mu.Lock()
	h.webcams = cloneWebcams(webcams)
	if h.webcams == nil {
		h.webcams = []map[string]any{}
	}

	listed := cloneWebcams(h.webcams)
	open := slices.Clone(h.conns)
	h.mu.Unlock()

	frame := map[string]any{
		"jsonrpc": jsonrpcVersion,
		"method":  notifyWebcamsChanged,
		"params":  []any{map[string]any{"webcams": listed}},
	}

	for _, held := range open {
		_ = held.write(frame)
	}
}
