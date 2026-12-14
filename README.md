# prusa-driver-moonraker

A Prusa Connect driver for Klipper and Kalico printers that run Moonraker. A Voron, Rat Rig or converted Ender appears in Prusa Connect as a printer.

## What it does

- **Connects from the server.** The printer needs no settings file and no extra software.
- **Adapts to each printer.** The driver finds the chamber, fans, light and filament sensor by their usual Klipper names and offers only the commands the printer can run. If it misses one, you can tell it which section to use.
- **Handles files and filament.** You can browse and upload files, get a prompt when the filament runs out, and load filament with the printer's own macros.
- **Uses Spoolman for filament information.** Prusa Connect gets the active spool's material, colour and weights.

## Requirements

- A Klipper or Kalico printer with Moonraker, reachable from the Prusa Connect server.
- A Prusa Connect server built with this driver. Each release provides one as a Docker image and with an install script.

## Installation

### Docker

Download `compose.yaml` and `config.docker.yaml` from the [latest release](https://github.com/mjonuschat/prusa-driver-moonraker/releases/latest) into one folder, and start it:

```sh
docker compose up -d
```

Open http://<server>:8080 and install Moonraker under Settings, Extensions.

Back up before you update the image. This is not an official Prusa release, so Prusa Connect's built-in upgrade and its automatic backups are off. Stop the container and copy its volumes:

```sh
docker compose down
for volume in config storage data files; do
  docker run --rm -v "prusa-connect_prusa_connect_${volume}:/data:ro" -v "$PWD:/backup" alpine \
    tar -czf "/backup/${volume}.tgz" -C /data .
done
```

To restore, create the volume again and extract the archive into it with `tar -xzf`.

### Binary

On a Linux host with systemd, as your normal user, not root:

```sh
curl -fsSL https://github.com/mjonuschat/prusa-driver-moonraker/releases/latest/download/install.sh | sh
```

This installs the server and the Moonraker page into `~/prusa-connect` and runs it as the `prusa-connect` service. Open http://<server>:8080 and enter the setup code that `sudo journalctl -u prusa-connect | grep setup_code` shows.

Run the same command again to upgrade.

Back up before you upgrade. This is not an official Prusa release, so Prusa Connect's built-in upgrade and its automatic backups are off. Copy `~/prusa-connect/config` and `~/prusa-connect/storage`.

### Driver module on a stock server

The driver also ships as a driver module: the driver runs in a process of its own, which an unmodified Prusa Connect server (0.1.0-beta.3 or later, such as the `ghcr.io/prusa3d/prusa-connect` image) launches and talks to. You update the driver by installing a newer module, without rebuilding or replacing the server. Each release attaches it as `moonraker-driver-module_<version>.tar.gz`, and `make module` builds the same archive locally.

Install it with the server's API, which takes effect at once. From 0.1.0-beta.4 the server installs through its API only a release its own catalogue lists, so first add a row for it to `index.json` in the server's modules directory (`core.modules`, `config/config.d/modules` by default). Use the archive's URL and its SHA-256 from the release's `SHA256SUMS`; a local path to the `.tar.gz` works too:

```json
{"modules": [{
  "module": "github.com/agreenbhm/prusa-driver-moonraker",
  "version": "<version>",
  "kind": "driver",
  "source": "https://github.com/agreenbhm/prusa-driver-moonraker/releases/download/<tag>/moonraker-driver-module_<version>.tar.gz",
  "sha256": "<sha256>"
}]}
```

Then install the version the row names. The server takes the address and digest from the row:

```sh
curl -X POST http://<server>:8080/api/v1/modules -H 'Content-Type: application/json' -d '{
  "module": "github.com/agreenbhm/prusa-driver-moonraker",
  "version": "<version>",
  "approve": true
}'
```

On 0.1.0-beta.3 the row is not needed, and the body carries `from` and `sha256` instead.

Add `Authorization` the way your server asks for it. On the server's own host you can install from a file instead, then restart the server:

```sh
prusa-connect module add github.com/agreenbhm/prusa-driver-moonraker@<version> \
  -from moonraker-driver-module_<version>.tar.gz -approve
```

To update, install the newer version the same way, with a new row in `index.json` for the API. From 0.1.0-beta.4 the API refuses an older version than the one installed unless the body sets `"allow_downgrade": true`. The server swaps the driver process once its printers stop printing. The Moonraker page and adding printers work as below.

The module counts its own versions (`0.1.0`, `0.1.1`, …) in `module/driver.yaml`, apart from the driver's `-betaN` tags, because the server refuses a prerelease version from a module's process. Raise it for every module release.

Limits of the module, from the server's side:

- The server lists every command the driver supports for each printer, not only the ones that printer has. The driver still refuses a command the printer cannot run.
- If the driver process stops during a print the server is sending to the printer, that print is lost. A print that is already on the printer carries on.

To move a server built with this driver (the Docker image or install script above) onto the module, install the module, delete the `moonraker:` block under `core.connectors` in its config file, and restart. While that block is there the built-in driver keeps dialling and the module sits idle. Your printers and their endpoints carry over unchanged, because both use the connector name `moonraker`. To go back, run `prusa-connect module remove driver:moonraker`, put the block back, and restart.

### Remove

Docker: `docker compose down -v` also deletes the volumes, so back them up first.

Binary:

```sh
sudo systemctl disable --now prusa-connect
sudo rm /etc/systemd/system/prusa-connect.service
sudo systemctl daemon-reload
rm -r ~/prusa-connect
```

## Adding a printer

In Settings, under Extensions, open Moonraker and press Add printer. Enter the printer's address, a name, and optionally a model. A host name or IP address works, with a port if it is not 7125.

If Moonraker requires authorization, enter one of its API keys under Advanced. It is stored as the endpoint option `api_key` and sent as the `X-Api-Key` header. Without it the connection fails with `moonraker: authorization required`.

## Cameras

When the printer connects, the last step of Add printer adds the webcams Moonraker has configured (in Mainsail or Fluidd, or under `[webcam]` in `moonraker.conf`) as cameras on the printer. A webcam added in Moonraker later shows under Cameras in the printer's hardware view, with a button that adds it. Importing again adds nothing a camera of the printer already shows, and nothing is removed: remove a camera on the printer's Cameras tab. Adding cameras needs permission to configure cameras.

Each webcam becomes a `generic` camera that fetches its snapshot address, and streams its MJPEG address for an `mjpegstreamer`, `mjpegstreamer-adaptive` or `uv4l-mjpeg` webcam, or its RTSP address. A WebRTC, HLS or iframe webcam brings its snapshot only. A disabled webcam is left out, and one whose address has a user name or password is left for you to add by hand, because the driver publishes the list in the printer's state.

A relative address such as `/webcam/?action=stream` is read against the printer's host on port 80, or 443 for an `https://` address, which is where Mainsail and Fluidd serve it. A full address that names a port other than 7125 keeps it. If your web frontend is elsewhere, set the endpoint option `webcam_base_url`, for example `http://voron.local:8080`. An address on `localhost` or `127.0.0.1` is read as the printer's host. Flip and rotation are not carried over.

## Hardware

The pencil on a printer's row opens its hardware. Each field takes a section name from your Klipper configuration, for example `temperature_sensor Chamber_Top`. An empty field lets the driver choose, and its placeholder shows what it found. `none` turns the part off. If a name matches no section in the printer's configuration, the page warns you after you save.

The driver tries these sections, in order:

| Part | Sections |
|---|---|
| Chamber | `heater_generic` named `chamber`, `heater_chamber`, `chamber_heater` or `bed_fans`, then `temperature_sensor Chamber` |
| Bed fans | `fan_generic bed_fans`, or `heater_generic bed_fans` when that is also the chamber heater |
| Part cooling fan | `fan` |
| Heatbreak fan | `heater_fan hotend_fan` |
| Filament sensor | the first `filament_switch_sensor` |
| Chamber light | an `output_pin`, `led`, `neopixel` or `dotstar` named `chamber_light`, `chamber_led`, `chamber_lights`, `caselight` or `case_light` |
| Chamber fan | a `fan_generic` named `chamber_fan`, `chamber_fans`, `enclosure_fan`, `exhaust_fan`, `filter_fan` or `nevermore` |

## Filament loading

Loading and unloading filament require the macros `LOAD_FILAMENT` and `UNLOAD_FILAMENT`, or `M701` and `M702`.

## Known limitations

- Prusa Connect shows only the first toolhead's spool, and it cannot change the active spool.
- The Moonraker page lists printers added under the connector name `moonraker`.

## Development

```
driver/              the driver, built against prusa-connect/sdk only
driver/moonrakersim  a fake Moonraker for the tests
driver/cmd/moonraker-module  the driver as a driver module (module/driver.yaml)
module/              the Moonraker page, a Svelte bundle
prusa-connect/       the Prusa Connect core, a git submodule
```

```sh
make test           # go test -race ./...
make lint           # golangci-lint run ./...
make build          # build bin/server-moonraker
make sim            # run the fake Moonraker on a local port
make module         # build the driver module release under bin/module
make driver-block   # rewrite the driver block of module/driver.yaml
make update-core    # move the submodule to its latest commit
make test-scripts   # tests of the scripts and workflows, and shellcheck
```

```sh
(cd module/ui && pnpm run dev)
```

## License

Built on Prusa Connect by Prusa Research a.s. (https://www.prusa3d.com), licensed under OCL v1.1 + Micro v1 + NoSaaS v1 + SWAtt v1. See `LICENSE`.
