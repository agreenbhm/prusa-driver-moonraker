// Command moonraker-module runs the Moonraker driver as a Prusa Connect driver
// module: a process of its own that the server launches and calls over the
// plugin wire (ADR-20261123-sat). The server needs no rebuild to take a new
// release of the driver, only a new install of the module.
//
// The server starts it with the wire on standard input and output, so this
// program writes nothing else there. Its log goes to standard error, which the
// server keeps.
//
// A release names the binary moonraker_<GOOS>_<GOARCH>, beside module.yaml (module/driver.yaml in this repository) and
// the settings page under ui/. `make module` lays that out.
//
// With -driver-block it prints the driver block module/driver.yaml has to carry and
// exits, without the wire.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	moonraker "github.com/mjonuschat/prusa-driver-moonraker/driver"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/driverwire"
	"github.com/prusa3d/prusa-connect/sdk/extension"
	"github.com/prusa3d/prusa-connect/sdk/wirerpc"
)

// version is the module's release, stamped by the build with
// -ldflags "-X main.version=<version>" from module/driver.yaml. The server
// starts the process only when it answers the version the manifest declares,
// and the wire takes MAJOR.MINOR.PATCH with no prerelease, so an unstamped
// build says 0.0.0.
var version = "0.0.0"

// name is the module's name in module/driver.yaml. The server declares the module's
// instance under it, and an endpoint names that instance as its connector, so
// it is also the connector the settings page lists printers under.
const name = "moonraker"

func main() {
	block := flag.Bool("driver-block", false, "print the driver block of module/driver.yaml and exit")
	flag.Parse()

	if *block {
		if err := printBlock(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		return
	}

	// The server logs each line under its own time, so the child leaves the
	// time out of its lines.
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if len(groups) == 0 && attr.Key == slog.TimeKey {
				return slog.Attr{}
			}

			return attr
		},
	}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err := driverwire.Run(ctx, driverwire.Options{
		Name:    name,
		Version: extension.Version(version),
		Build:   build,
		Logger:  log,
	})
	if err != nil {
		log.Error("the driver module stopped", "err", err)
		os.Exit(1)
	}
}

// build makes the driver from the module's settings, the keys module/driver.yaml
// lists under options. They are the same keys a builtin driver read from its
// connector's config block.
func build(settings json.RawMessage, _ wirerpc.Grants, log *slog.Logger) (connectorapi.Driver, error) {
	driver, err := moonraker.New(connectorapi.Spec{
		Ref:    name,
		Type:   moonraker.Type,
		Config: settings,
		Logger: log,
	})
	if err != nil {
		return nil, fmt.Errorf("moonraker-module: %w", err)
	}

	return driver, nil
}

// printBlock writes the driver block in JSON, which a YAML file reads as it is.
func printBlock() error {
	dialect, baseline, err := moonraker.ModuleBlock()
	if err != nil {
		return err
	}

	fmt.Printf("driver:\n  dialect: %s\n  baseline: %s\n", dialect, baseline)

	return nil
}
