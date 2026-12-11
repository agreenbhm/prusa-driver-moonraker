package moonraker

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestARelativeWebcamAddressIsReadAgainstTheWebServerNotMoonrakersPort(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ address, base, override, want string }{
		{"voron.local", "http://voron.local:7125", "", "http://voron.local/"},
		{"voron.local:7125", "http://voron.local:7125", "", "http://voron.local/"},
		{"voron.local:7126", "http://voron.local:7126", "", "http://voron.local/"},
		{"https://voron.example/", "https://voron.example", "", "https://voron.example/"},
		{"http://voron.local:8080/", "http://voron.local:8080", "", "http://voron.local:8080/"},
		{"http://voron.local:7125/", "http://voron.local:7125", "", "http://voron.local/"},
		{"[fd00::5]:7125", "http://[fd00::5]:7125", "", "http://[fd00::5]/"},
		{"voron.local", "http://voron.local:7125", "https://cams.example:8443/x", "https://cams.example:8443/"},
		{"voron.local", "http://voron.local:7125", "ftp://nope", "http://voron.local/"},
	} {
		got := webcamBase(tc.address, tc.base, tc.override)
		require.NotNil(t, got, tc.address)
		require.Equal(t, tc.want, got.String(), tc.address)
	}
}

func TestWebcamsArePublishedWithAddressesTheGenericCameraTakes(t *testing.T) {
	t.Parallel()

	base := webcamBase("voron.local", "http://voron.local:7125", "")
	off := false
	on := true

	got := webcamsOf([]webcamEntry{
		{
			Name: "Default", UID: "a", Service: "mjpegstreamer", Enabled: &on,
			StreamURL: "/webcam/?action=stream", SnapshotURL: "/webcam/?action=snapshot",
		},
		{Name: "Off", Service: "mjpegstreamer", Enabled: &off, StreamURL: "/webcam2/?action=stream"},
		{
			Name: "WebRTC", Service: "webrtc-camerastreamer",
			StreamURL: "/webcam/webrtc", SnapshotURL: "/webcam/snapshot",
		},
		{Name: "Loop", Service: "mjpegstreamer-adaptive", SnapshotURL: "http://127.0.0.1:8081/?action=snapshot"},
		{Name: "Rtsp", Service: "ipstream", StreamURL: "rtsp://10.0.0.9/live"},
		{Name: "Secret", Service: "mjpegstreamer", StreamURL: "http://admin:pw@10.0.0.9/stream"},
		{Name: "Iframe", Service: "iframe", StreamURL: "https://example.com/cam"},
	}, base)

	require.Equal(t, []webcam{
		{
			Name: "Default", UID: "a", Service: "mjpegstreamer",
			SnapshotURL: "http://voron.local/webcam/?action=snapshot",
			StreamURL:   "http://voron.local/webcam/?action=stream",
		},
		{Name: "WebRTC", Service: "webrtc-camerastreamer", SnapshotURL: "http://voron.local/webcam/snapshot"},
		{Name: "Loop", Service: "mjpegstreamer-adaptive", SnapshotURL: "http://voron.local:8081/?action=snapshot"},
		{Name: "Rtsp", Service: "ipstream", StreamURL: "rtsp://10.0.0.9/live"},
		{Name: "Secret", Service: "mjpegstreamer", Skipped: skipCredentials},
		{Name: "Iframe", Service: "iframe", Skipped: skipNoAddress},
	}, got)
}

func TestAnUnreadListPublishesNullAndAnEmptyOneAnEmptyList(t *testing.T) {
	t.Parallel()

	require.JSONEq(t, "null", string(webcamsPatch(nil)))
	require.JSONEq(t, "[]", string(webcamsPatch([]webcam{})))
}
