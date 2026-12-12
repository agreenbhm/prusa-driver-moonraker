package moonraker_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/mjonuschat/prusa-driver-moonraker/driver/moonrakersim"
)

// progressRun replays a print as Moonraker's subscription delivers it, one
// changed field at a time, and reads every /job/progress the driver writes
// until the last one wanted arrives.
func progressRun(t *testing.T, machine *moonrakersim.Host, frames []map[string]map[string]any, want string) []float64 {
	t.Helper()

	session := connect(t, machine)
	patches := session.State()

	for _, frame := range frames {
		machine.Push(frame)
	}

	var seen []float64

	deadline := time.NewTimer(settle)
	defer deadline.Stop()

	for {
		select {
		case patch := <-patches:
			if patch.Path != "/job/progress" || string(patch.Value) == "null" {
				continue
			}

			value, err := strconv.ParseFloat(string(patch.Value), 64)
			if err != nil {
				t.Fatalf("/job/progress is not a number: %s", patch.Value)
			}

			seen = append(seen, value)
			if string(patch.Value) == want {
				return seen
			}
		case <-deadline.C:
			t.Fatalf("/job/progress went %v, and %s was wanted", seen, want)
		}
	}
}

func requireWholePercent(t *testing.T, seen []float64) {
	t.Helper()

	for _, value := range seen {
		if value < 0 || value > 100 {
			t.Fatalf("/job/progress went %v, outside 0 to 100", seen)
		}
	}
}

// A machine whose display_status reports a percent, as the SparkX i8 did at
// 34.83 with the print about 40% done, is read as that percent and not
// scaled again.
func TestADisplayStatusPercentFromLiveUpdatesStaysAPercent(t *testing.T) {
	t.Parallel()

	machine := startMachine(t, moonrakersim.Options{EstimatedTime: 1000})
	seen := progressRun(t, machine, []map[string]map[string]any{
		{"print_stats": {"state": "printing", "filename": "models/part.gcode", "print_duration": 1.0}},
		{"display_status": {"progress": 0.2}},
		{"display_status": {"progress": 34.83}},
		{"print_stats": {"print_duration": 2.0}},
	}, "34.83")
	requireWholePercent(t, seen)
}

// A Creality machine whose driver connected while it was idle learns it is
// one from the update that starts the print, and reads virtual_sdcard's
// percent from the updates after it that carry only the progress.
func TestACrealityPrintFromLiveUpdatesReportsItsOwnPercent(t *testing.T) {
	t.Parallel()

	status := moonrakersim.DefaultStatus()
	status["virtual_sdcard"] = map[string]any{"progress": 0.0, "is_active": false, "file_position": 0}
	machine := startMachine(t, moonrakersim.Options{Status: status, EstimatedTime: 1000})
	seen := progressRun(t, machine, []map[string]map[string]any{
		{
			"print_stats":    {"state": "printing", "filename": "models/part.gcode", "print_duration": 1.0},
			"virtual_sdcard": {"is_active": true, "work_phase": "dispatch", "progress": 0.5},
		},
		{"display_status": {"progress": 0.01}},
		{"virtual_sdcard": {"progress": 34.83, "file_position": 1000}},
		{"display_status": {"progress": 0.02}},
		{"virtual_sdcard": {"progress": 40.5}},
	}, "40.5")
	requireWholePercent(t, seen)
}

// Neither object can take the figure past the whole print or below nothing.
func TestProgressFromLiveUpdatesStaysWithinTheWholePrint(t *testing.T) {
	t.Parallel()

	machine := startMachine(t, moonrakersim.Options{EstimatedTime: 1000})
	seen := progressRun(t, machine, []map[string]map[string]any{
		{"print_stats": {"state": "printing", "filename": "models/part.gcode", "print_duration": 1.0}},
		{"display_status": {"progress": -0.5}},
		{"display_status": {"progress": 3483.0}},
	}, "100")
	requireWholePercent(t, seen)
}

// A Creality machine whose readings carry none of Creality's own
// virtual_sdcard fields is still known by its virtual_sdcard percent. Its
// display_status falls back to that percent while the slicer's M73 is stale,
// which is how the SparkX i8 reported 34.83 and the driver wrote 3483; once
// the percent is heard, display_status is no longer read.
func TestAVirtualSDCardPercentMarksACrealityMachine(t *testing.T) {
	t.Parallel()

	status := moonrakersim.DefaultStatus()
	status["print_stats"] = map[string]any{
		"state": "printing", "filename": "models/part.gcode", "print_duration": 1.0,
	}
	status["display_status"] = map[string]any{"progress": 34.8306, "message": nil}
	status["virtual_sdcard"] = map[string]any{"progress": 34.8306, "is_active": true}
	machine := startMachine(t, moonrakersim.Options{Status: status, EstimatedTime: 1000})
	seen := progressRun(t, machine, []map[string]map[string]any{
		{"display_status": {"progress": 0.24}},
		{"virtual_sdcard": {"progress": 44.2}},
		{"display_status": {"progress": 0.25}},
	}, "44.2")
	requireWholePercent(t, seen)

	for _, value := range seen {
		if value == 24 {
			t.Fatalf("/job/progress went %v: display_status was read on a Creality machine", seen)
		}
	}
}
