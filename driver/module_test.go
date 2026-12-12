package moonraker_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v3"

	moonraker "github.com/mjonuschat/prusa-driver-moonraker/driver"
	"github.com/mjonuschat/prusa-driver-moonraker/driver/moonrakersim"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi/connectorapitest"
	"github.com/prusa3d/prusa-connect/sdk/driverwire"
	"github.com/prusa3d/prusa-connect/sdk/extension"
	"github.com/prusa3d/prusa-connect/sdk/manifest"
	"github.com/prusa3d/prusa-connect/sdk/wirerpc"
)

// module/driver.yaml is a driver module the core accepts, and its driver block says
// what the code says. The host reads the block at install and never asks the
// process, so a block that drifted would hold printers to an old baseline.
// `make driver-block` rewrites it.
func TestTheModuleManifestCarriesTheDriverBlock(t *testing.T) {
	t.Parallel()

	held := readManifest(t, "driver.yaml")

	if held.Kind != manifest.KindDriver || held.Driver == nil {
		t.Fatalf("driver.yaml is kind %q with driver block %v, not a driver module", held.Kind, held.Driver)
	}

	// The server starts the process only when it reports the manifest's version
	// over the wire, and the wire refuses a prerelease.
	if _, _, _, err := extension.Version(held.Version).Parse(); err != nil {
		t.Errorf("driver.yaml declares version %q, which the module's process cannot report: %v", held.Version, err)
	}

	if held.Name != moonraker.Type.String() {
		t.Errorf("driver.yaml names the instance %q; the settings page lists printers under %q",
			held.Name, moonraker.Type)
	}

	// The release carries the page built from module.yaml's bundle, so both
	// manifests declare the same browser half.
	if page := readManifest(t, "module.yaml"); !reflect.DeepEqual(page.UI, held.UI) {
		t.Errorf("driver.yaml's ui block differs from module.yaml's:\n%+v\n%+v", held.UI, page.UI)
	}

	dialect, baseline, err := moonraker.ModuleBlock()
	if err != nil {
		t.Fatal(err)
	}

	for half, pair := range map[string][2]json.RawMessage{
		"dialect":  {held.Driver.Dialect, dialect},
		"baseline": {held.Driver.Baseline, baseline},
	} {
		if !sameJSON(t, pair[0], pair[1]) {
			t.Errorf("the driver block's %s is not what the code declares; run make driver-block", half)
		}
	}
}

// The driver keeps the connector contract when the host reaches it through
// the plugin wire, as a server reaches a driver module.
func TestContractThroughTheWire(t *testing.T) {
	t.Parallel()

	connectorapitest.RunDriverContract(t, func(t *testing.T) connectorapitest.Subject {
		return connectorapitest.Subject{
			Driver:      overTheWire(t, moonraker.NewDriver(0)),
			Endpoint:    connectorapi.Endpoint{Address: startMachine(t, moonrakersim.Options{}).Address()},
			Connectable: true,
			SafeVerb:    moonraker.VerbSendStateInfo,
		}
	})
}

// A command and its state cross the wire: the printer answers, and the opening
// snapshot reaches the host.
func TestACommandCrossesTheWire(t *testing.T) {
	t.Parallel()

	host := startMachine(t, moonrakersim.Options{})
	driver := overTheWire(t, moonraker.NewDriver(0))

	session, err := driver.(connectorapi.Outbound).Connect(t.Context(),
		connectorapi.Endpoint{Address: host.Address()}, nil)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = session.Close() })

	if session.Identity().Model == "" {
		t.Errorf("the identity crossed empty: %+v", session.Identity())
	}

	if _, err = session.Do(t.Context(), connectorapi.Command{Verb: moonraker.VerbSendStateInfo}); err != nil {
		t.Fatalf("%s through the wire: %v", moonraker.VerbSendStateInfo, err)
	}

	if _, open := <-session.State(); !open {
		t.Fatal("the state channel closed before the first patch")
	}
}

func readManifest(t *testing.T, name string) manifest.Manifest {
	t.Helper()

	document, err := os.ReadFile(filepath.Join("..", "module", name))
	if err != nil {
		t.Fatal(err)
	}

	held, err := manifest.Parse(name, document, yaml.Unmarshal)
	if err != nil {
		t.Fatal(err)
	}

	return held
}

func sameJSON(t *testing.T, left, right json.RawMessage) bool {
	t.Helper()

	var a, b any
	if err := json.Unmarshal(left, &a); err != nil {
		t.Fatal(err)
	}

	if err := json.Unmarshal(right, &b); err != nil {
		t.Fatal(err)
	}

	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)

	return bytes.Equal(x, y)
}

// overTheWire runs driver in a module at one end of a pipe and returns the
// host's view of it, as sdk/driverwire's own tests do.
func overTheWire(t *testing.T, driver connectorapi.Driver) connectorapi.Driver {
	t.Helper()

	hostEnd, childEnd := duplex(t)
	hostMethods, childMethods := wirerpc.Methods{}, wirerpc.Methods{}

	host, err := wirerpc.NewConn(hostEnd, wirerpc.Options{Role: wirerpc.RoleHost, Methods: hostMethods})
	if err != nil {
		t.Fatal(err)
	}

	child, err := wirerpc.NewConn(childEnd, wirerpc.Options{Role: wirerpc.RoleChild, Methods: childMethods})
	if err != nil {
		t.Fatal(err)
	}

	client := driverwire.NewClient()
	module := driverwire.NewModule(child, nil)

	if err = module.Use(driver); err != nil {
		t.Fatal(err)
	}

	maps.Copy(hostMethods, client.Handlers())
	maps.Copy(childMethods, module.Handlers())

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		module.Close()
		cancel()
	})

	go func() { _ = host.Serve(ctx) }()
	go func() { _ = child.Serve(ctx) }()

	return &remote{baseline: driver.Baseline(), client: client, peer: host, gone: host.Done()}
}

// remote is a driver as the host sees one in a module: the baseline from the
// manifest, and every session through the wire.
type remote struct {
	baseline connectorapi.Set
	client   *driverwire.Client
	peer     driverwire.Peer
	gone     <-chan struct{}
}

func (r *remote) Baseline() connectorapi.Set { return r.baseline.Clone() }

func (r *remote) Connect(
	ctx context.Context, endpoint connectorapi.Endpoint, profile connectorapi.Set,
) (connectorapi.Session, error) {
	return r.client.Connect(ctx, r.peer, r.gone, endpoint, profile) //nolint:wrapcheck // the test's own seam
}

func duplex(t *testing.T) (host, child duplexPipe) {
	t.Helper()

	hostReads, childWrites, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	childReads, hostWrites, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	return duplexPipe{hostReads, hostWrites}, duplexPipe{childReads, childWrites}
}

type duplexPipe struct{ r, w *os.File }

func (d duplexPipe) Read(p []byte) (int, error)  { return d.r.Read(p) }  //nolint:wrapcheck // the pipe's own
func (d duplexPipe) Write(p []byte) (int, error) { return d.w.Write(p) } //nolint:wrapcheck // the pipe's own
func (d duplexPipe) Close() error                { return errors.Join(d.r.Close(), d.w.Close()) }
