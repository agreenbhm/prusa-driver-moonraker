package moonraker

import (
	"encoding/json"
	"fmt"
)

// ModuleBlock is the driver block of module/driver.yaml: the dialect and the
// baseline, in the JSON shape sdk/connectorapi defines. A driver module's host
// reads both from the install record and never from the running process
// (ADR-20261123-sat rule 3), so the manifest has to say what the code says.
// `go run ./driver/cmd/moonraker-module -driver-block` prints them, and a test
// holds module/driver.yaml to the same bytes.
func ModuleBlock() (dialectJSON, baselineJSON json.RawMessage, err error) {
	dialectJSON, err = json.Marshal(dialect())
	if err != nil {
		return nil, nil, fmt.Errorf("moonraker: encode the dialect: %w", err)
	}

	baselineJSON, err = json.Marshal(NewDriver(0).Baseline())
	if err != nil {
		return nil, nil, fmt.Errorf("moonraker: encode the baseline: %w", err)
	}

	return dialectJSON, baselineJSON, nil
}
