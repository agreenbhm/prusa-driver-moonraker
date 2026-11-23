package moonraker_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mjonuschat/prusa-driver-moonraker/driver"
	"github.com/mjonuschat/prusa-driver-moonraker/driver/moonrakersim"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
)

// awaitClosed waits for the state channel to close, which is how a session
// tells the host to redial.
func awaitClosed(t *testing.T, session connectorapi.Session) {
	t.Helper()

	timer := time.NewTimer(settle)
	defer timer.Stop()

	for {
		select {
		case _, open := <-session.State():
			if !open {
				return
			}
		case <-timer.C:
			t.Fatal("the session stayed open after Klippy disconnected")
		}
	}
}

// Moonraker answers a restart and keeps the websocket open, but it drops the
// client's subscriptions when Klippy disconnects. A session that stayed open
// would report nothing more, so it ends and the host redials.
func TestAKlipperRestartEndsTheSessionSoTheHostRedials(t *testing.T) {
	t.Parallel()

	machine := startMachine(t, moonrakersim.Options{})
	session := connect(t, machine)
	collect(t, session, map[string]string{"/state": `"IDLE"`})

	result, err := session.Do(t.Context(), connectorapi.Command{Verb: moonraker.VerbResetPrinter})
	require.NoError(t, err)
	require.True(t, result.OK)

	awaitClosed(t, session)

	machine.Push(map[string]map[string]any{"gcode_move": {"speed_factor": 0.95}})
	collect(t, connect(t, machine), map[string]string{"/speed": `95`})
}

// A restart that Mainsail or the console starts reaches the driver only as the
// notification.
func TestAKlippyDisconnectNotificationEndsTheSession(t *testing.T) {
	t.Parallel()

	machine := startMachine(t, moonrakersim.Options{})
	session := connect(t, machine)
	collect(t, session, map[string]string{"/state": `"IDLE"`})

	machine.NotifyRaw(`{"jsonrpc": "2.0", "method": "notify_klippy_disconnected"}`)

	awaitClosed(t, session)
}
