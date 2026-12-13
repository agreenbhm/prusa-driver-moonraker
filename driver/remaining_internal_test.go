package moonraker

import (
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/mjonuschat/prusa-driver-moonraker/driver/moonrakersim"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOlderMetadataReplyDoesNotReplaceCurrentEstimate(t *testing.T) {
	host, err := moonrakersim.Start(t.Context(), moonrakersim.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = host.Close() })

	conn, _, err := websocket.DefaultDialer.Dial("ws://"+host.Address()+"/websocket", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	s := newSession(conn, time.Second, liveness{}.orShipping(), slog.New(slog.DiscardHandler))
	t.Cleanup(s.stopSpool)

	s.reader.prints.id, s.reader.prints.file = "a", "a.gcode"
	s.askEstimate()
	first := s.nextID.Load()
	s.reader.prints.id, s.reader.prints.file = "b", "b.gcode"
	s.askEstimate()
	second := s.nextID.Load()

	require.True(t, s.answerRequest(second, rpcFrame{Result: json.RawMessage(`{"estimated_time":200}`)}))
	require.True(t, s.answerRequest(first, rpcFrame{Result: json.RawMessage(`{"estimated_time":100}`)}))
	require.Equal(t, "b.gcode", s.reader.prints.estimateFile)
	require.Equal(t, 200.0, s.reader.prints.estimate)
}

// remainingIn is the /job/time_remaining value among the patches, or "" for none.
func remainingIn(patches []connectorapi.StatePatch) string {
	var value string
	for _, patch := range patches {
		if patch.Path == jobTimeRemainingPath {
			value = string(patch.Value)
		}
	}

	return value
}

func printingFrame(extra string) string {
	return `{"print_stats": {"state": "printing", "filename": "bracket.gcode", "print_duration": 400}` + extra + `}`
}

// readerWithEstimate is a reader that has been told how long bracket.gcode takes.
func readerWithEstimate(seconds float64) *reader {
	held := &reader{}
	held.prints.estimate = seconds
	held.prints.estimateFile = "bracket.gcode"

	return held
}

func TestTimeRemainingIsTheEstimateScaledByProgress(t *testing.T) {
	t.Parallel()

	held := readerWithEstimate(28064)
	patches := held.patchesFrom(reading(
		printingFrame(`, "display_status": {"progress": 0.01165}`), t), 0, time.Unix(0, 0))

	assert.Equal(t, "27737", remainingIn(patches))
}

func TestTimeRemainingFallsBackToTheEstimateLessThePrintDuration(t *testing.T) {
	t.Parallel()

	held := readerWithEstimate(1000)
	patches := held.patchesFrom(reading(printingFrame(""), t), 0, time.Unix(0, 0))

	assert.Equal(t, "600", remainingIn(patches))
}

func TestTimeRemainingNeedsAnEstimateForThisFile(t *testing.T) {
	t.Parallel()

	none := &reader{}
	assert.Empty(t, remainingIn(none.patchesFrom(reading(printingFrame(""), t), 0, time.Unix(0, 0))))

	other := readerWithEstimate(1000)
	other.prints.estimateFile = "another.gcode"
	assert.Empty(t, remainingIn(other.patchesFrom(reading(printingFrame(""), t), 0, time.Unix(0, 0))))
}

func TestTimeRemainingNeverGoesBelowZero(t *testing.T) {
	t.Parallel()

	done := readerWithEstimate(1000)
	assert.Equal(t, "0", remainingIn(done.patchesFrom(reading(
		printingFrame(`, "display_status": {"progress": 1.0}`), t), 0, time.Unix(0, 0))))

	over := readerWithEstimate(300)
	assert.Equal(t, "0", remainingIn(over.patchesFrom(reading(printingFrame(""), t), 0, time.Unix(0, 0))))
}

func TestTimeRemainingIsWrittenOnlyWhenItChanges(t *testing.T) {
	t.Parallel()

	held := readerWithEstimate(1000)
	frame := printingFrame(`, "display_status": {"progress": 0.5}`)

	assert.Equal(t, "500", remainingIn(held.patchesFrom(reading(frame, t), 0, time.Unix(0, 0))))
	assert.Empty(t, remainingIn(held.patchesFrom(reading(frame, t), 0, time.Unix(0, 0))))
	assert.Equal(t, "250", remainingIn(held.patchesFrom(reading(
		`{"display_status": {"progress": 0.75}}`, t), 0, time.Unix(0, 0))), "a frame without print_stats still counts")
}

func TestTimeRemainingStopsWhenThePrintEnds(t *testing.T) {
	t.Parallel()

	held := readerWithEstimate(1000)
	held.patchesFrom(reading(printingFrame(""), t), 0, time.Unix(0, 0))

	ended := held.patchesFrom(reading(
		`{"print_stats": {"state": "complete", "filename": "bracket.gcode", "print_duration": 900}}`, t),
		0, time.Unix(0, 0))
	assert.Empty(t, remainingIn(ended))
}

func TestANewPrintForgetsTheLastProgress(t *testing.T) {
	t.Parallel()

	held := readerWithEstimate(1000)
	held.patchesFrom(reading(printingFrame(`, "display_status": {"progress": 0.9}`), t), 0, time.Unix(0, 0))
	held.patchesFrom(reading(`{"print_stats": {"state": "complete", "filename": "bracket.gcode"}}`, t), 0, time.Unix(0, 0))
	held.patchesFrom(reading(`{"print_stats": {"state": "standby", "filename": ""}}`, t), 0, time.Unix(0, 0))

	again := held.patchesFrom(reading(
		`{"print_stats": {"state": "printing", "filename": "bracket.gcode", "print_duration": 10}}`, t),
		600, time.Unix(0, 0))
	assert.Equal(t, "990", remainingIn(again), "the old 90 percent must not shorten the new print")
}

func TestNewPrintDoesNotUsePreviousDuration(t *testing.T) {
	held := readerWithEstimate(1000)
	held.patchesFrom(reading(printingFrame(""), t), 0, time.Unix(0, 0))
	held.patchesFrom(reading(`{"print_stats":{"state":"complete"}}`, t), 0, time.Unix(0, 0))
	opening := held.patchesFrom(reading(`{"print_stats":{"state":"printing"}}`, t), 100, time.Unix(0, 0))
	require.Equal(t, "null", remainingIn(opening), "the new print has no duration yet")
	updated := held.patchesFrom(reading(`{"print_stats":{"print_duration":10}}`, t), 101, time.Unix(0, 0))
	require.Equal(t, "990", remainingIn(updated))
}

func TestNewFileClearsPreviousRemainingTimeUntilItsEstimateIsKnown(t *testing.T) {
	held := readerWithEstimate(1000)
	held.patchesFrom(reading(printingFrame(`, "display_status": {"progress": 0.5}`), t), 0, time.Unix(0, 0))

	patches := held.patchesFrom(reading(
		`{"print_stats": {"state": "printing", "filename": "other.gcode", "print_duration": 1}}`, t),
		100, time.Unix(0, 0))
	require.Equal(t, "null", remainingIn(patches))
}

func TestTheEstimateIsAskedForOncePerFile(t *testing.T) {
	t.Parallel()

	held := &reader{}

	_, wanted := held.prints.wantEstimate()
	assert.False(t, wanted, "nothing is printing")

	held.patchesFrom(reading(printingFrame(""), t), 0, time.Unix(0, 0))

	file, wanted := held.prints.wantEstimate()
	require.True(t, wanted)
	assert.Equal(t, "bracket.gcode", file)

	_, wanted = held.prints.wantEstimate()
	assert.False(t, wanted, "it is not asked for again")
}

// progressIn is the /job/progress value among the patches, or "" for none.
func progressIn(patches []connectorapi.StatePatch) string {
	var value string
	for _, patch := range patches {
		if patch.Path == jobProgressPath {
			value = string(patch.Value)
		}
	}

	return value
}

func TestProgressFallsBackToVirtualSDCardWithoutDisplayStatus(t *testing.T) {
	t.Parallel()

	held := &reader{}
	patches := held.patchesFrom(reading(
		printingFrame(`, "virtual_sdcard": {"progress": 0.25, "is_active": true}`), t), 0, time.Unix(0, 0))
	assert.Equal(t, "25", progressIn(patches))

	patches = held.patchesFrom(reading(`{"virtual_sdcard": {"progress": 0.5}}`, t), 0, time.Unix(0, 0))
	assert.Equal(t, "50", progressIn(patches), "a frame without print_stats still counts")
}

func TestDisplayStatusProgressWinsOverVirtualSDCard(t *testing.T) {
	t.Parallel()

	held := &reader{}
	// The opening reading of an idle machine says it has display_status.
	held.patchesFrom(reading(
		`{"print_stats": {"state": "standby", "filename": ""}, "display_status": {"progress": 0},`+
			` "virtual_sdcard": {"progress": 0}}`, t), 0, time.Unix(0, 0))

	patches := held.patchesFrom(reading(
		printingFrame(`, "display_status": {"progress": 0.4}, "virtual_sdcard": {"progress": 0.3}`), t),
		0, time.Unix(0, 0))
	assert.Equal(t, "40", progressIn(patches))

	// M73 holds display_status still while the file position moves on.
	patches = held.patchesFrom(reading(`{"virtual_sdcard": {"progress": 0.35}}`, t), 0, time.Unix(0, 0))
	assert.Empty(t, progressIn(patches))
}

func TestTimeRemainingIsExtrapolatedWithoutASlicerEstimate(t *testing.T) {
	t.Parallel()

	// The machine answered the metadata call and the file carries no estimate.
	held := readerWithEstimate(0)
	patches := held.patchesFrom(reading(
		printingFrame(`, "virtual_sdcard": {"progress": 0.25}`), t), 0, time.Unix(0, 0))

	// 400 s for a quarter is 1600 s in all, so 1200 s left.
	assert.Equal(t, "1200", remainingIn(patches))
}

func TestTimeRemainingIsNotExtrapolatedFromTooLittle(t *testing.T) {
	t.Parallel()

	early := readerWithEstimate(0)
	assert.Empty(t, remainingIn(early.patchesFrom(reading(
		printingFrame(`, "display_status": {"progress": 0.001}`), t), 0, time.Unix(0, 0))))

	unasked := &reader{}
	assert.Empty(t, remainingIn(unasked.patchesFrom(reading(
		printingFrame(`, "display_status": {"progress": 0.25}`), t), 0, time.Unix(0, 0))),
		"nothing is guessed before the metadata has answered")

	noProgress := readerWithEstimate(0)
	assert.Empty(t, remainingIn(noProgress.patchesFrom(reading(printingFrame(""), t), 0, time.Unix(0, 0))))
}

func TestAVirtualSDCardPercentIsReadAsAPercent(t *testing.T) {
	t.Parallel()

	held := &reader{}
	patches := held.patchesFrom(reading(
		printingFrame(`, "virtual_sdcard": {"progress": 34.39840505794002}`), t), 0, time.Unix(0, 0))
	assert.Equal(t, "34.4", progressIn(patches))
}

// crealityOpening is the opening reading of a Creality machine mid-print, as a
// SparkX i8 reported it: display_status lags far behind, and virtual_sdcard
// carries Creality's own fields and a percent.
const crealityOpening = `{"print_stats": {"state": "printing", "filename": "bracket.gcode",` +
	` "print_duration": 7695.92371517, "total_duration": 7760.063385284},` +
	` "display_status": {"progress": 0.17, "message": null},` +
	` "virtual_sdcard": {"progress": 34.39840505794002, "is_active": true, "file_position": 3089809,` +
	` "file_size": 12103463, "first_layer_stop": false, "work_phase": "dispatch",` +
	` "cur_print_data": {"status": "in_progress"}}}`

// The SparkX i8 at 81%, as Drew's server logged it, with the 5h30m11s file's
// estimate: the printer's app showed 45m, the estimate less the time printed,
// where virtual_sdcard.time_remaining read 3767.
func TestACrealityMachineCountsDownTheEstimate(t *testing.T) {
	t.Parallel()

	held := readerWithEstimate(19811)
	patches := held.patchesFrom(reading(printingFrame(`, "display_status": {"progress": 0.49},`+
		` "virtual_sdcard": {"progress": 80.9828267730049, "time_remaining": 3767.492188}`), t),
		0, time.Unix(0, 0))
	// printingFrame prints 400 s.
	assert.Equal(t, "19411", remainingIn(patches))

	patches = held.patchesFrom(reading(`{"print_stats": {"print_duration": 17064.543313429003}}`, t),
		0, time.Unix(0, 0))
	assert.Equal(t, "2746", remainingIn(patches))
}

// Without the file's estimate, Creality's own time_remaining stands in.
func TestACrealityMachineWithoutAnEstimateTakesItsTimeRemaining(t *testing.T) {
	t.Parallel()

	held := readerWithEstimate(0)
	patches := held.patchesFrom(reading(printingFrame(
		`, "virtual_sdcard": {"progress": 80.98, "time_remaining": 3767.49}`), t), 0, time.Unix(0, 0))
	assert.Equal(t, "3767", remainingIn(patches))
}

func TestACrealityMachineReportsItsOwnProgress(t *testing.T) {
	t.Parallel()

	held := readerWithEstimate(20107)
	patches := held.patchesFrom(reading(crealityOpening, t), 11620.17, time.Unix(0, 0))
	assert.Equal(t, "34.4", progressIn(patches))
	// The estimate less the 7695.9 s printed, as Creality's app counts down.
	assert.Equal(t, "12411", remainingIn(patches))

	patches = held.patchesFrom(reading(`{"virtual_sdcard": {"progress": 35.0}}`, t), 11630, time.Unix(0, 0))
	assert.Equal(t, "35", progressIn(patches), "a later frame carries only the changed field")

	patches = held.patchesFrom(reading(`{"display_status": {"progress": 0.18}}`, t), 11640, time.Unix(0, 0))
	assert.Empty(t, progressIn(patches), "display_status is not read on a Creality machine")
}

func TestANewPrintClearsTheLastOutcomeAndProgress(t *testing.T) {
	t.Parallel()

	held := &reader{}
	held.patchesFrom(reading(printingFrame(`, "display_status": {"progress": 0.4}`), t), 600, time.Unix(0, 0))
	held.patchesFrom(reading(`{"print_stats": {"state": "cancelled"}}`, t), 700, time.Unix(0, 0))
	held.patchesFrom(reading(`{"print_stats": {"state": "standby", "filename": ""}}`, t), 710, time.Unix(0, 0))

	patches := held.patchesFrom(reading(
		`{"print_stats": {"state": "printing", "filename": "bracket.gcode", "total_duration": 1}}`, t),
		800, time.Unix(0, 0))

	cleared := map[string]bool{}
	sawID := false

	for _, patch := range patches {
		switch patch.Path {
		case jobIDPath:
			sawID = true
		case jobOutcomePath, jobProgressPath:
			assert.True(t, sawID, "%s is cleared after the new id, so the ended print keeps it", patch.Path)
			assert.JSONEq(t, "null", string(patch.Value))
			cleared[patch.Path] = true
		}
	}

	assert.True(t, cleared[jobOutcomePath])
	assert.True(t, cleared[jobProgressPath])
}

// A K2 Plus reports virtual_sdcard.progress as Klipper's fraction, the share
// of the file read, beside Creality's own fields, and shows that figure on its
// screen: 8% where display_status read 0.04, as Drew's machine answered
// mid-print. Its progress follows virtual_sdcard, not display_status.
func TestAK2PlusFollowsItsVirtualSDCardFraction(t *testing.T) {
	t.Parallel()

	held := &reader{}
	patches := held.patchesFrom(reading(printingFrame(`, "display_status": {"progress": 0.04},`+
		` "virtual_sdcard": {"progress": 0.08827407729381903, "file_position": 1363513,`+
		` "file_size": 15446358, "is_active": true, "first_layer_stop": false, "layer": 12,`+
		` "layer_count": 300, "cur_print_data": {}}`), t), 0, time.Unix(0, 0))
	assert.Equal(t, "8.83", progressIn(patches))

	patches = held.patchesFrom(reading(`{"display_status": {"progress": 0.05}}`, t), 0, time.Unix(0, 0))
	assert.Empty(t, progressIn(patches), "display_status is not read on a Creality machine")

	patches = held.patchesFrom(reading(`{"virtual_sdcard": {"progress": 0.1, "file_position": 1544636}}`, t),
		0, time.Unix(0, 0))
	assert.Equal(t, "10", progressIn(patches))
}

// A K2 Plus connected while idle is known as a Creality machine from its
// opening reading, and stays one through the print that starts later, whose
// updates carry only what changed.
func TestAK2PlusIsKnownFromItsIdleOpeningReading(t *testing.T) {
	t.Parallel()

	held := &reader{}
	held.patchesFrom(reading(`{"print_stats": {"state": "standby", "filename": ""},`+
		` "display_status": {"progress": 0}, "virtual_sdcard": {"progress": 0.0025, "file_position": 0,`+
		` "file_size": 0, "is_active": false, "run_dis": 0, "klipper_capture": false}}`, t), 0, time.Unix(0, 0))

	held.patchesFrom(reading(printingFrame(""), t), 0, time.Unix(0, 0))

	patches := held.patchesFrom(reading(`{"display_status": {"progress": 0.04},`+
		` "virtual_sdcard": {"progress": 0.088, "file_position": 1359000, "file_size": 15446358}}`, t),
		0, time.Unix(0, 0))
	assert.Equal(t, "8.8", progressIn(patches))
}

// Stock Klipper's virtual_sdcard carries no field beyond its own, and its
// progress keeps display_status first.
func TestAStockMachineWithAFractionCardKeepsDisplayStatus(t *testing.T) {
	t.Parallel()

	held := &reader{}
	patches := held.patchesFrom(reading(printingFrame(`, "display_status": {"progress": 0.3},`+
		` "virtual_sdcard": {"progress": 0.31, "file_position": 3100, "file_size": 10000,`+
		` "file_path": "/gcodes/part.gcode", "is_active": true}`), t), 0, time.Unix(0, 0))
	assert.Equal(t, "30", progressIn(patches))

	patches = held.patchesFrom(reading(`{"virtual_sdcard": {"progress": 0.32, "file_position": 3200}}`, t),
		0, time.Unix(0, 0))
	assert.Empty(t, progressIn(patches), "virtual_sdcard does not stand in for display_status")
}

// A percent card is known before its progress passes 1: half a percent of the
// estimate is far more than the share of the file a fraction would be.
func TestAPercentCardIsKnownInTheFirstPercent(t *testing.T) {
	t.Parallel()

	held := &reader{}
	patches := held.patchesFrom(reading(printingFrame(`, "display_status": {"progress": 0.5},`+
		` "virtual_sdcard": {"progress": 0.5, "file_position": 40000, "file_size": 10000000}`), t),
		0, time.Unix(0, 0))
	assert.Equal(t, "0.5", progressIn(patches))
}

// Later in a print the SparkX i8 reported display_status as a percent and
// virtual_sdcard as Klipper's fraction, the other way round from earlier in
// the same print. Each figure's unit is read from the figure, so both read
// as the same 70.3%, and a machine whose virtual_sdcard was a percent earlier
// is not read as 0.7% once it is a fraction.
func TestTheSparkXSwappingUnitsMidPrintStaysRight(t *testing.T) {
	t.Parallel()

	held := &reader{}
	patches := held.patchesFrom(reading(printingFrame(`, "display_status": {"progress": 0.24},`+
		` "virtual_sdcard": {"progress": 44.2277, "file_position": 3000000, "file_size": 9000000,`+
		` "time_remaining": 11049}`), t), 0, time.Unix(0, 0))
	assert.Equal(t, "44.23", progressIn(patches))

	patches = held.patchesFrom(reading(`{"display_status": {"progress": 70.318198379688056},`+
		` "virtual_sdcard": {"progress": 0.70318198379688057, "file_position": 6300000}}`, t),
		0, time.Unix(0, 0))
	assert.Equal(t, "70.32", progressIn(patches))
}

// At the very start of a print nothing tells the two apart, and the machine is
// read as stock Klipper until something does.
func TestACardAtTheStartOfAPrintIsNotYetAPercent(t *testing.T) {
	t.Parallel()

	held := &reader{}
	patches := held.patchesFrom(reading(printingFrame(`, "display_status": {"progress": 0},`+
		` "virtual_sdcard": {"progress": 0, "file_position": 0, "file_size": 10000000}`), t),
		0, time.Unix(0, 0))
	assert.Equal(t, "0", progressIn(patches))
	assert.False(t, held.prints.cardIsPercent())
}
