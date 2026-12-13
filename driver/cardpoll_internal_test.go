package moonraker

import (
	"testing"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/stretchr/testify/require"

	"github.com/mjonuschat/prusa-driver-moonraker/driver/moonrakersim"
)

// fastCardPoll asks virtual_sdcard again quickly enough for a case to watch.
const fastCardPoll = 20 * time.Millisecond

// crealityPrinting is a SparkX i8 part-way through a print, as its opening
// reading reports it: display_status stays near the start while
// virtual_sdcard reports its own percent and time left.
func crealityPrinting() map[string]map[string]any {
	status := moonrakersim.DefaultStatus()
	status["print_stats"] = map[string]any{
		"state": "printing", "filename": "models/part.gcode", "print_duration": 8762.0,
	}
	status["display_status"] = map[string]any{"progress": 0.24, "message": nil}
	status["virtual_sdcard"] = map[string]any{
		"progress": 44.2277, "is_active": true, "file_position": 3_000_000, "file_size": 9_000_000,
		"time_remaining": 11049.0, "time_elapsed": 8762.0, "work_phase": "printing",
	}

	return status
}

// connectPolling dials the fake machine with a fast virtual_sdcard poll.
func connectPolling(t *testing.T, host *moonrakersim.Host) connectorapi.Session {
	t.Helper()

	driver := newDriver(5*time.Second, liveness{cardPoll: fastCardPoll})

	session, err := driver.Connect(t.Context(), connectorapi.Endpoint{Address: host.Address()}, driver.Baseline())
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	return session
}

// awaitPaths reads patches until every path holds the value wanted, and fails
// with the last value of each when one never arrives.
func awaitPaths(t *testing.T, session connectorapi.Session, wanted map[string]string) {
	t.Helper()

	seen := map[string]string{}
	deadline := time.NewTimer(5 * time.Second)

	defer deadline.Stop()

	for {
		matched := true

		for path, value := range wanted {
			if seen[path] != value {
				matched = false
			}
		}

		if matched {
			return
		}

		select {
		case patch := <-session.State():
			seen[patch.Path] = string(patch.Value)
		case <-deadline.C:
			got := map[string]string{}
			for path := range wanted {
				got[path] = seen[path]
			}

			t.Fatalf("wanted %v, and the last values were %v", wanted, got)
		}
	}
}

// The SparkX i8's subscription reports virtual_sdcard once, in the opening
// reading, and never again, though the printer's own figures move on. The
// driver asks for them again, so progress and time left follow the print
// rather than holding until it reconnects.
func TestACrealityCardThatNeverReportsIsAskedAgain(t *testing.T) {
	t.Parallel()

	host, err := moonrakersim.Start(t.Context(), moonrakersim.Options{
		Status: crealityPrinting(), EstimatedTime: 20000,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = host.Close() })

	session := connectPolling(t, host)
	// The estimate less the time printed, as the printer's own app shows it.
	awaitPaths(t, session, map[string]string{jobProgressPath: "44.23", jobTimeRemainingPath: "11238"})

	host.Set(map[string]map[string]any{
		"print_stats":    {"print_duration": 12000.0},
		"virtual_sdcard": {"progress": 60.5, "time_remaining": 6960.4, "file_position": 4_500_000},
	})
	awaitPaths(t, session, map[string]string{jobProgressPath: "60.5", jobTimeRemainingPath: "8000"})
}

// A machine whose display_status and virtual_sdcard are Klipper's own is
// asked again too, and its figures read as they always have: progress from
// display_status, time left from the slicer's estimate scaled by it, since
// Klipper's virtual_sdcard has no time left of its own.
func TestAStockMachineReadsAsBeforeWhenAskedAgain(t *testing.T) {
	t.Parallel()

	status := moonrakersim.DefaultStatus()
	status["print_stats"] = map[string]any{
		"state": "printing", "filename": "models/part.gcode", "print_duration": 100.0,
	}
	status["display_status"] = map[string]any{"progress": 0.25, "message": nil}
	status["virtual_sdcard"] = map[string]any{
		"progress": 0.2, "is_active": true, "file_position": 200, "file_size": 1000,
	}

	host, err := moonrakersim.Start(t.Context(), moonrakersim.Options{Status: status, EstimatedTime: 1000})
	require.NoError(t, err)
	t.Cleanup(func() { _ = host.Close() })

	session := connectPolling(t, host)
	awaitPaths(t, session, map[string]string{jobProgressPath: "25", jobTimeRemainingPath: "750"})

	host.Set(map[string]map[string]any{"display_status": {"progress": 0.5}})
	awaitPaths(t, session, map[string]string{jobProgressPath: "50", jobTimeRemainingPath: "500"})
}

// A machine whose display_status never reports after the opening reading
// either, the other way the SparkX i8 could hold its figures, has its
// progress asked for again.
func TestADisplayStatusThatNeverReportsIsAskedAgain(t *testing.T) {
	t.Parallel()

	status := moonrakersim.DefaultStatus()
	status["print_stats"] = map[string]any{
		"state": "printing", "filename": "models/part.gcode", "print_duration": 100.0,
	}
	status["display_status"] = map[string]any{"progress": 0.25, "message": nil}

	host, err := moonrakersim.Start(t.Context(), moonrakersim.Options{
		Status: status, EstimatedTime: 1000,
		Objects: []string{
			"configfile", "display_status", "extruder", "gcode", "gcode_move",
			"heater_bed", "heaters", "pause_resume", "print_stats", "toolhead", "webhooks",
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = host.Close() })

	session := connectPolling(t, host)
	awaitPaths(t, session, map[string]string{jobProgressPath: "25"})

	host.Set(map[string]map[string]any{"display_status": {"progress": 0.7}})
	awaitPaths(t, session, map[string]string{jobProgressPath: "70", jobTimeRemainingPath: "300"})
}

// A print that has ended is not asked about.
func TestAnIdleMachineIsNotAskedForItsProgress(t *testing.T) {
	t.Parallel()

	host, err := moonrakersim.Start(t.Context(), moonrakersim.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = host.Close() })

	connectPolling(t, host)
	asked := len(host.Requests("printer.objects.query"))

	time.Sleep(10 * fastCardPoll)
	require.Len(t, host.Requests("printer.objects.query"), asked, "an idle machine is not asked again")
}

// A Creality machine that reports Klipper's fraction, as a K2 Plus does, takes
// its progress from virtual_sdcard, as its screen does, and its time left is
// the estimate less the time printed.
func TestAFractionCrealityCountsDownTheEstimate(t *testing.T) {
	t.Parallel()

	status := moonrakersim.DefaultStatus()
	status["print_stats"] = map[string]any{
		"state": "printing", "filename": "models/part.gcode", "print_duration": 600.0,
	}
	status["display_status"] = map[string]any{"progress": 0.3, "message": nil}
	status["virtual_sdcard"] = map[string]any{
		"progress": 0.31, "is_active": true, "file_position": 310, "file_size": 1000,
		"time_remaining": 1500.0,
	}

	host, err := moonrakersim.Start(t.Context(), moonrakersim.Options{Status: status, EstimatedTime: 1000})
	require.NoError(t, err)
	t.Cleanup(func() { _ = host.Close() })

	session := connectPolling(t, host)
	awaitPaths(t, session, map[string]string{jobProgressPath: "31", jobTimeRemainingPath: "400"})

	host.Set(map[string]map[string]any{"print_stats": {"print_duration": 700.0}})
	awaitPaths(t, session, map[string]string{jobTimeRemainingPath: "300"})
}
