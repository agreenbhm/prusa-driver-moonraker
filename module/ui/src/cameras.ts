// The webcams Moonraker has configured, as the driver publishes them, and the
// Prusa Connect cameras they become. Nothing here touches the network except
// importCameras, which writes through the client it is handed.
//
// The driver cannot add a camera: a camera is a device the host keeps in its
// database and writes through the camera API (ADR-20261116-g5x), and a
// connector has no handle on it. So the driver publishes the list, with every
// address already absolute, and this page writes each camera as the person
// who is signed in, who needs configure on cameras.

import type { Device } from '@prusa/connect-ui/domain';

/** Where the driver publishes the webcams Moonraker lists. */
export const WEBCAMS_PATH = '/moonraker/webcams';

/** The core camera type a webcam is declared as (ADR-20261106-ypn). */
export const CAMERA_TYPE = 'generic';

/** The config key a camera names its printer under. */
export const PRINTER_KEY = 'printer';

const MAX_NAME = 63;

// endpoint.ts's slug, repeated so the test runner loads this file alone: lower
// case letters and digits, with single dashes between.
const slug = (value: string): string =>
  value
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, MAX_NAME)
    .replace(/-+$/g, '');

/** Why the driver published a webcam with no address the camera can use. */
export type SkipReason = 'credentials' | 'no_usable_url';

/** One webcam, as the driver publishes it. */
export interface Webcam {
  name: string;
  uid?: string | undefined;
  service?: string | undefined;
  snapshot_url?: string | undefined;
  stream_url?: string | undefined;
  skipped?: SkipReason | undefined;
}

/** One camera, as GET /api/v1/camera-settings lists it, as far as this reads it. */
export interface CameraDeclaration {
  name: string;
  type: string;
  version: string;
  config: Record<string, unknown>;
}

/** The body of PUT /api/v1/cameras/{camera} for one webcam. */
export interface CameraWrite {
  name: string;
  webcam: Webcam;
  config: Record<string, string>;
}

export interface CameraPlan {
  /** Webcams with no camera yet, and the camera each becomes. */
  add: CameraWrite[];
  /** Webcams a camera of this printer already shows. */
  present: Webcam[];
  /** Webcams with no address a camera can take. */
  skipped: Webcam[];
}

const text = (value: unknown): string | undefined =>
  typeof value === 'string' && value !== '' ? value : undefined;

/**
 * The webcams a printer published. Undefined is a printer that has published
 * nothing, or whose Moonraker could not list them, which is not the same as a
 * Moonraker with no webcams.
 */
export const webcamsOf = (device: Device | undefined): Webcam[] | undefined => {
  const raw = device?.state[WEBCAMS_PATH];
  if (!Array.isArray(raw)) return undefined;

  return raw.flatMap((entry: unknown): Webcam[] => {
    if (typeof entry !== 'object' || entry === null) return [];
    const record = entry as Record<string, unknown>;
    const name = text(record.name) ?? '';
    const skipped = record.skipped;

    return [
      {
        name,
        uid: text(record.uid),
        service: text(record.service),
        snapshot_url: text(record.snapshot_url),
        stream_url: text(record.stream_url),
        skipped:
          skipped === 'credentials' || skipped === 'no_usable_url'
            ? skipped
            : undefined,
      },
    ];
  });
};

const usable = (webcam: Webcam): boolean =>
  webcam.skipped === undefined &&
  (webcam.snapshot_url !== undefined || webcam.stream_url !== undefined);

/** Whether a camera of this printer already shows the webcam, by address. */
const shows = (
  camera: CameraDeclaration,
  printer: string,
  webcam: Webcam,
): boolean => {
  if (camera.config[PRINTER_KEY] !== printer) return false;
  const snapshot = text(camera.config.snapshot_url);
  const stream = text(camera.config.stream_url);

  return (
    (webcam.snapshot_url !== undefined && snapshot === webcam.snapshot_url) ||
    (webcam.stream_url !== undefined && stream === webcam.stream_url)
  );
};

/**
 * A camera name the API takes, made from the printer and the webcam:
 * printer `voron` and webcam `Nozzle Cam` become `voron-nozzle-cam`. A name
 * already taken gets a number.
 */
export const cameraName = (
  printer: string,
  webcam: string,
  taken: ReadonlySet<string>,
): string => {
  const base =
    slug(`${printer}-${webcam === '' ? 'camera' : webcam}`) || 'camera';
  if (!taken.has(base)) return base;

  for (let n = 2; ; n += 1) {
    const suffix = `-${String(n)}`;
    const candidate =
      base.slice(0, MAX_NAME - suffix.length).replace(/-+$/g, '') + suffix;
    if (!taken.has(candidate)) return candidate;
  }
};

/** The settings of the camera one webcam becomes. */
export const cameraConfig = (
  printer: string,
  webcam: Webcam,
): Record<string, string> => ({
  [PRINTER_KEY]: printer,
  ...(webcam.snapshot_url === undefined
    ? {}
    : { snapshot_url: webcam.snapshot_url }),
  ...(webcam.stream_url === undefined ? {} : { stream_url: webcam.stream_url }),
});

/**
 * What importing would do. A webcam a camera of this printer already shows is
 * left alone, so importing twice adds nothing, and a camera a person removed
 * comes back only when they import again.
 */
export const planCameras = (
  webcams: readonly Webcam[],
  cameras: readonly CameraDeclaration[],
  printer: string,
  machine: string,
): CameraPlan => {
  const taken = new Set(cameras.map((camera) => camera.name));
  const plan: CameraPlan = { add: [], present: [], skipped: [] };

  for (const webcam of webcams) {
    if (!usable(webcam)) {
      plan.skipped.push(webcam);
      continue;
    }
    if (cameras.some((camera) => shows(camera, printer, webcam))) {
      plan.present.push(webcam);
      continue;
    }
    // Two webcams with one address are one camera.
    if (
      plan.add.some(
        (held) =>
          (webcam.snapshot_url !== undefined &&
            held.webcam.snapshot_url === webcam.snapshot_url) ||
          (webcam.stream_url !== undefined &&
            held.webcam.stream_url === webcam.stream_url),
      )
    ) {
      plan.present.push(webcam);
      continue;
    }
    const name = cameraName(machine, webcam.name, taken);
    taken.add(name);
    plan.add.push({ name, webcam, config: cameraConfig(printer, webcam) });
  }

  return plan;
};

/** The request that adds one camera, refused if the name was taken since. */
export const cameraWrite = (write: CameraWrite) => ({
  path: { camera: write.name },
  header: { 'If-None-Match': '*' },
  body: { type: CAMERA_TYPE, config: { ...write.config } },
});

export interface ImportResult {
  added: CameraWrite[];
  failed: { write: CameraWrite; error: Error }[];
}

/** What importCameras needs of the client, and no more. */
export interface CameraClient {
  putCamera(
    request: ReturnType<typeof cameraWrite>,
    signal?: AbortSignal,
  ): Promise<unknown>;
}

/** Adds each planned camera. One refused write does not stop the others. */
export const importCameras = async (
  client: CameraClient,
  plan: CameraPlan,
  signal?: AbortSignal,
): Promise<ImportResult> => {
  const result: ImportResult = { added: [], failed: [] };

  for (const write of plan.add) {
    try {
      await client.putCamera(cameraWrite(write), signal);
      result.added.push(write);
    } catch (error) {
      result.failed.push({
        write,
        error: error instanceof Error ? error : new Error(String(error)),
      });
    }
  }

  return result;
};
