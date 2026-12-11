package moonraker

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"strings"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
)

// webcamsPath is where the driver publishes the webcams Moonraker has
// configured, so the settings page can turn them into Prusa Connect cameras.
// The driver cannot add a camera itself: a camera is a device the host keeps
// in its database and writes through the camera API (ADR-20261116-g5x), which
// a connector has no handle on. The page writes it as the signed-in person.
const webcamsPath = "/moonraker/webcams"

const (
	methodWebcamsList    = "server.webcams.list"
	notifyWebcamsChanged = "notify_webcams_changed"

	// optionWebcamBase is the origin a relative webcam address is read
	// against, for a machine whose web frontend is not on port 80 of the
	// Moonraker host.
	optionWebcamBase = "webcam_base_url"
)

// Why a webcam is published without an address the camera API can use.
const (
	skipCredentials = "credentials"
	skipNoAddress   = "no_usable_url"
)

// webcamEntry is one webcam as server.webcams.list answers it, as far as this
// driver reads it.
type webcamEntry struct {
	Name        string `json:"name"`
	UID         string `json:"uid"`
	Service     string `json:"service"`
	Enabled     *bool  `json:"enabled"`
	StreamURL   string `json:"stream_url"`
	SnapshotURL string `json:"snapshot_url"`
}

type webcamList struct {
	Webcams []webcamEntry `json:"webcams"`
}

// webcam is one webcam as the driver publishes it: absolute addresses the core
// generic camera accepts, or empty where Moonraker names none it can use.
type webcam struct {
	Name        string `json:"name"`
	UID         string `json:"uid,omitempty"`
	Service     string `json:"service,omitempty"`
	SnapshotURL string `json:"snapshot_url,omitempty"`
	StreamURL   string `json:"stream_url,omitempty"`
	// Skipped says why neither address is usable. Empty for an importable one.
	Skipped string `json:"skipped,omitempty"`
}

// mjpegServices are the services whose stream_url is an MJPEG stream over
// HTTP, which the generic camera relays. A WebRTC, HLS or iframe stream is not
// one, and only its snapshot is taken.
//
//nolint:gochecknoglobals // a closed table read, never written.
var mjpegServices = map[string]bool{
	"mjpegstreamer":          true,
	"mjpegstreamer-adaptive": true,
	"uv4l-mjpeg":             true,
}

// webcamBase is the origin a relative webcam address resolves against. Mainsail
// and Fluidd read one against the page's own origin, which is the web server
// on the Moonraker host and not Moonraker's port, and Moonraker's own
// server.webcams.test does the same. So Moonraker's default port is dropped,
// and a port is kept only where the operator wrote a full URL naming another,
// which is a frontend that proxies Moonraker. The option wins over both.
func webcamBase(address, httpBase, override string) *url.URL {
	if override = strings.TrimSpace(override); override != "" {
		if parsed, err := url.Parse(override); err == nil && parsed.Host != "" &&
			(parsed.Scheme == "http" || parsed.Scheme == "https") {
			return &url.URL{Scheme: parsed.Scheme, Host: parsed.Host, Path: "/"}
		}
	}

	parsed, err := url.Parse(httpBase)
	if err != nil || parsed.Host == "" {
		return nil
	}

	host := parsed.Hostname()
	port := parsed.Port()

	if port == defaultPort || !strings.Contains(strings.TrimSpace(address), "://") {
		port = ""
	}

	out := &url.URL{Scheme: parsed.Scheme, Host: host, Path: "/"}
	if strings.Contains(host, ":") {
		out.Host = "[" + host + "]"
	}

	if port != "" {
		out.Host = net.JoinHostPort(host, port)
	}

	return out
}

// resolveWebcamURL makes one webcam address absolute. A loopback host names the
// machine itself, which from this server is the Moonraker host. The second
// result is false for an address the generic camera cannot take.
func resolveWebcamURL(base *url.URL, raw string, schemes ...string) (string, bool, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || base == nil {
		return "", false, false
	}

	ref, err := url.Parse(raw)
	if err != nil {
		return "", false, false
	}

	resolved := base.ResolveReference(ref)

	if ref.IsAbs() && isLoopback(resolved.Hostname()) {
		host := base.Hostname()
		if port := resolved.Port(); port != "" {
			resolved.Host = net.JoinHostPort(host, port)
		} else if strings.Contains(host, ":") {
			resolved.Host = "[" + host + "]"
		} else {
			resolved.Host = host
		}
	}

	if resolved.User != nil {
		return "", true, false
	}

	for _, scheme := range schemes {
		if resolved.Scheme == scheme && resolved.Host != "" {
			return resolved.String(), false, true
		}
	}

	return "", false, false
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}

	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}

// webcamsOf turns Moonraker's list into what the driver publishes. A disabled
// webcam is left out. An address with a user name or password is never
// published, because every observer of the printer reads this tree.
func webcamsOf(entries []webcamEntry, base *url.URL) []webcam {
	out := make([]webcam, 0, len(entries))

	for _, entry := range entries {
		if entry.Enabled != nil && !*entry.Enabled {
			continue
		}

		cam := webcam{Name: entry.Name, UID: entry.UID, Service: entry.Service}

		snapshot, snapCreds, snapOK := resolveWebcamURL(base, entry.SnapshotURL, "http", "https")
		if snapOK {
			cam.SnapshotURL = snapshot
		}

		streamSchemes := []string{"rtsp", "rtsps"}
		if mjpegServices[strings.ToLower(entry.Service)] {
			streamSchemes = append(streamSchemes, "http", "https")
		}

		stream, streamCreds, streamOK := resolveWebcamURL(base, entry.StreamURL, streamSchemes...)
		if streamOK {
			cam.StreamURL = stream
		}

		if cam.SnapshotURL == "" && cam.StreamURL == "" {
			cam.Skipped = skipNoAddress
			if snapCreds || streamCreds {
				cam.Skipped = skipCredentials
			}
		}

		out = append(out, cam)
	}

	return out
}

// webcamsPatch publishes the webcams, or null for a machine whose list could
// not be read, which a reader tells apart from one with no webcams.
func webcamsPatch(cams []webcam) json.RawMessage {
	if cams == nil {
		return json.RawMessage("null")
	}

	encoded, err := json.Marshal(cams)
	if err != nil {
		return json.RawMessage("null")
	}

	return encoded
}

// readWebcams asks Moonraker for its webcams during the handshake. A Moonraker
// without the webcam API, or one that refuses the call, publishes null and the
// session goes on: cameras are an extra, not a reason to refuse a machine.
func (s *Session) readWebcams(ctx context.Context) ([]webcam, error) {
	var reply webcamList
	if err := s.callSync(ctx, methodWebcamsList, nil, &reply); err != nil {
		if errors.Is(err, ErrRefused) {
			s.log.Debug("the machine lists no webcams", "error", err.Error())

			return nil, nil
		}

		return nil, err
	}

	return webcamsOf(reply.Webcams, s.webcamBase), nil
}

// webcamsChanged republishes the webcams from a notify_webcams_changed, whose
// first param carries the whole new list.
func (s *Session) webcamsChanged(params json.RawMessage) {
	var carried []webcamList
	if json.Unmarshal(params, &carried) != nil || len(carried) == 0 {
		s.refused.Add(1)

		return
	}

	s.report(s.webcamsStatePatch(webcamsOf(carried[0].Webcams, s.webcamBase)))
}

func (s *Session) webcamsStatePatch(cams []webcam) connectorapi.StatePatch {
	return connectorapi.StatePatch{Path: webcamsPath, Value: webcamsPatch(cams)}
}
