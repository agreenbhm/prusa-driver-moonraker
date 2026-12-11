package moonraker_test

import (
	"testing"

	"github.com/mjonuschat/prusa-driver-moonraker/driver/moonrakersim"
)

const webcamsPath = "/moonraker/webcams"

func TestTheWebcamsMoonrakerListsArePublishedAndFollowed(t *testing.T) {
	t.Parallel()

	machine := startMachine(t, moonrakersim.Options{Webcams: []map[string]any{{
		"name": "Default", "uid": "u1", "service": "mjpegstreamer", "enabled": true,
		"stream_url": "/webcam/?action=stream", "snapshot_url": "/webcam/?action=snapshot",
	}}})
	session := connect(t, machine)

	collect(t, session, map[string]string{
		webcamsPath: `[{"name":"Default","uid":"u1","service":"mjpegstreamer",` +
			`"snapshot_url":"http://127.0.0.1/webcam/?action=snapshot",` +
			`"stream_url":"http://127.0.0.1/webcam/?action=stream"}]`,
	})

	machine.SetWebcams([]map[string]any{})

	collect(t, session, map[string]string{webcamsPath: `[]`})
}

func TestAMoonrakerWithoutTheWebcamAPIStillConnects(t *testing.T) {
	t.Parallel()

	session := connect(t, startMachine(t, moonrakersim.Options{}))

	collect(t, session, map[string]string{webcamsPath: `null`})
}
