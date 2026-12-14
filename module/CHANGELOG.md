# Changelog

What an operator sees change when they upgrade this module, newest release
first. `version:` in `module.yaml` is the newest heading below.

Write the entry in the same change as the code. One bullet per behaviour a
person outside this repository can observe: a route, a setting, a screen, a
refusal. Name the route and the setting key, never a function or a file.

## 0.1.0-beta12 - unreleased

### Added

- A driver module, `moonraker-driver-module_<version>.tar.gz` on each release: the driver in a process of its own with the Moonraker page, which a stock Prusa Connect 0.1.0-beta.3 or later installs through `POST /api/v1/modules` or `prusa-connect module add`, and updates by installing a newer one, with no rebuild of the server. It is declared as `driver:moonraker`, so printers keep the connector name `moonraker`. It counts its own versions, starting at 0.1.0, because the server refuses a prerelease version from a module's process. The server lists every command the driver supports for each of its printers, and a print the server is still sending is lost if the driver process stops.

## 0.1.0-beta11 - 2026-12-14

### Changed

- Moonraker: built and tested against Prusa Connect v0.1.0-beta.4, up from v0.1.0-beta.3, and with Go 1.27.5, the toolchain beta.4 requires. The image follows beta.4's own server image.

## 0.1.0-beta10 - 2026-12-13

### Fixed

- Moonraker: a Creality printer (one whose `virtual_sdcard` reports fields stock Klipper's does not, such as `cur_print_data`) shows the same progress as its own screen: `virtual_sdcard.progress`, in percent or as a fraction. A K2 Plus read 4% in Connect (`display_status.progress`, the slicer's M73) where its screen showed 8%. Its remaining time is the slicer's estimate less `print_stats.print_duration`, as beta9 did for printers reporting `time_remaining`. Other printers are unchanged.

## 0.1.0-beta9 - 2026-12-12

### Fixed

- Moonraker: a Creality printer (one whose `virtual_sdcard` reports `time_remaining`) shows the same remaining time as its own screen and Creality's app: the slicer's estimate less `print_stats.print_duration`. beta7 and beta8 showed `virtual_sdcard.time_remaining`, which is the estimate scaled by progress, and read 1h 2m on a SPARKX i8 where the printer showed 45m. Without a slicer estimate, `time_remaining` is still used. Other printers are unchanged.

## 0.1.0-beta8 - 2026-12-12

### Fixed

- Moonraker: progress and remaining time keep updating on a printer whose subscription stops reporting `display_status` after the first reading (the SPARKX i8 on beta7 held 70% until the server restarted). While a print runs, the module asks for `print_stats`, `display_status` and `virtual_sdcard` every 5 seconds, on every printer.
- Moonraker: a printer that switches which of `display_status.progress` and `virtual_sdcard.progress` it reports in percent partway through a print (the SPARKX i8 did) keeps showing the right progress. The unit of each figure is read from the figure on every reading instead of being learned once per connection.

### Added

- Moonraker: the log shows the raw `display_status.progress`, `virtual_sdcard.progress`, `virtual_sdcard.time_remaining` and `print_stats.print_duration` the first time the module asks a printer during each print, and on every ask at debug level.

## 0.1.0-beta7 - 2026-12-12

### Fixed

- Moonraker: a printer whose `virtual_sdcard` progress never arrives through Moonraker's subscription after the first reading (a SPARKX i8 did) no longer holds its progress and remaining time at the values read when the server connected. While such a printer prints, the module asks for `virtual_sdcard` again every 5 seconds.
- Moonraker: a printer whose `virtual_sdcard` reports its own `time_remaining` (Creality machines) shows that remaining time, the figure on the printer's own screen, instead of one worked out from the slicer's estimate. Printers without that field are unchanged.

## 0.1.0-beta6 - 2026-12-12

### Fixed

- Moonraker: a printer that reports `display_status.progress` in percent (a SPARKX i8 did) no longer shows progress 100 times too high, such as 3,483%, or a remaining time of 0. Progress above 1 from either `display_status` or `virtual_sdcard` is read as a percent, and progress always stays between 0% and 100%.
- Moonraker: a printer whose `virtual_sdcard.progress` is a percent (newer Creality machines such as the SPARKX i8) is recognised from the figure itself, set against how much of the file has been read, and its progress follows that percent. Creality's extra `virtual_sdcard` fields no longer decide it, so Creality machines that report Klipper's fraction (such as a K1) read `display_status.progress` as stock Klipper does.

### Added

- Moonraker: the log says which figure a printer's progress follows (`display_status.progress` or `virtual_sdcard.progress`), with the two values that decided it, whenever that changes.

## 0.1.0-beta5 - 2026-12-12

### Fixed

- Moonraker: a Creality printer (such as a SPARKX i8) reports its progress. Creality's Klipper leaves `display_status.progress` where it is for most of a print, so progress read 0; the module now reads Creality's `virtual_sdcard.progress`, the figure the printer's own screen shows, and the remaining time follows it.
- Moonraker: a printer without a `[display_status]` section reports progress, read from `virtual_sdcard`.
- Moonraker: a print whose file carries no slicer estimate reports a remaining time, worked out from the time printed and the progress once the print is 1% done.
- Moonraker: a new print no longer shows the last print's progress and outcome (such as cancelled) until the machine reports its own.

## 0.1.0-beta4 - 2026-12-11

### Added

- Moonraker: the webcams Moonraker lists (`server.webcams.list`) are added as Prusa Connect cameras of type `generic` on the printer's last Add printer step, and from a Cameras section of the printer's hardware view for a webcam added later. A relative address is read against the Moonraker host on its default web port; the endpoint option `webcam_base_url` names another origin. A disabled webcam is left out, an MJPEG stream is kept only for an `mjpegstreamer`, `mjpegstreamer-adaptive` or `uv4l-mjpeg` webcam, an RTSP stream for any, and a webcam whose address carries a user name or password is listed but not added. The driver publishes the list at `/moonraker/webcams` in the printer's state and follows `notify_webcams_changed`.

## 0.1.0-beta3 - 2026-12-10

### Fixed

- Moonraker: the module now installs from Settings, Extensions. 0.1.0-beta.3.b1 was refused because the server's installer could not read its version.

### Security

- Moonraker: built with Go 1.26.12 and golang.org/x/net 0.64.0, which fix GO-2026-7037, GO-2026-7039, GO-2026-7049, GO-2026-7051 and GO-2026-7052 in net/http and mime/multipart.

## 0.1.0-beta.3.b1 - 2026-12-10

### Changed

- Moonraker: built and tested against Prusa Connect v0.1.0-beta.3, up from a commit before beta.2. The settings page now uses the same Svelte version as the server's component library.

## 0.1.1 - 2026-11-29

### Added

- Moonraker: the endpoint option `api_key`, also under Advanced when adding a printer, for a Moonraker that requires authorization. The key is sent as the `X-Api-Key` header on the websocket and on thumbnail and upload requests. A refused connection now says whether to set `api_key` or that Moonraker refused the one set.

### Changed

- Moonraker: Add printer refuses an address that has a user name or password, such as `http://user:password@host`, and says so. Such an address never connected, and the server logged and returned it as written.

### Fixed

- Moonraker: after `RESTART` or `FIRMWARE_RESTART` (including Reset printer and Restart printer on the printer's page), the printer reads Busy while Klipper starts, then goes back to its print state and keeps reporting temperatures and progress. If Klipper comes back with a different set of objects, the module reconnects to pick them up.

## 0.1.0 - 2026-11-20

### Added

- Moonraker: `core.command.set_idle` ("Exit idle" on the printer's page). After a print has finished or been stopped, it clears the result and the machine reads as idle again. It is refused while a print is running or paused, and it needs the machine's `virtual_sdcard` section.

## 0.1.0-rc.1 - 2026-11-20

### Added

- Moonraker: a tab on the module's page under Settings, Extensions.
