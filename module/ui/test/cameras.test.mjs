import assert from 'node:assert/strict';
import test from 'node:test';

import {
  cameraName,
  cameraWrite,
  importCameras,
  planCameras,
  webcamsOf,
} from '../src/cameras.ts';

const PRINTER = '9f2a4c18-6d3b-4e07-b5a1-8c0f2d7e4b93';

const nozzle = {
  name: 'Nozzle Cam',
  snapshot_url: 'http://voron.local/webcam/?action=snapshot',
  stream_url: 'http://voron.local/webcam/?action=stream',
};
const bed = {
  name: 'Bed',
  snapshot_url: 'http://voron.local/webcam2/?action=snapshot',
};
/** @type {import('../src/cameras.ts').Webcam} */
const secret = { name: 'Secret', skipped: 'credentials' };

/**
 * A printer as far as webcamsOf reads it.
 *
 * @param {Record<string, unknown>} state
 * @returns {import('@prusa/connect-ui/domain').Device}
 */
const printerWith = (state) =>
  /** @type {import('@prusa/connect-ui/domain').Device} */ (
    /** @type {unknown} */ ({ state })
  );

await test('a printer that published nothing, or null, reads as unknown', () => {
  assert.equal(webcamsOf(undefined), undefined);
  assert.equal(webcamsOf(printerWith({})), undefined);
  assert.equal(
    webcamsOf(printerWith({ '/moonraker/webcams': null })),
    undefined,
  );
  assert.deepEqual(webcamsOf(printerWith({ '/moonraker/webcams': [] })), []);
});

await test('each usable webcam becomes a generic camera on the printer', () => {
  const plan = planCameras([nozzle, bed, secret], [], PRINTER, 'voron');

  assert.deepEqual(
    plan.add.map((write) => [write.name, write.config]),
    [
      [
        'voron-nozzle-cam',
        {
          printer: PRINTER,
          snapshot_url: nozzle.snapshot_url,
          stream_url: nozzle.stream_url,
        },
      ],
      ['voron-bed', { printer: PRINTER, snapshot_url: bed.snapshot_url }],
    ],
  );
  assert.deepEqual(plan.skipped, [secret]);
  const [first] = plan.add;
  assert.ok(first);
  assert.deepEqual(cameraWrite(first), {
    path: { camera: 'voron-nozzle-cam' },
    header: { 'If-None-Match': '*' },
    body: { type: 'generic', config: first.config },
  });
});

await test('importing again adds nothing a camera of the printer already shows', () => {
  const cameras = [
    {
      name: 'my-own-name',
      type: 'generic',
      version: '1',
      config: { printer: PRINTER, stream_url: nozzle.stream_url },
    },
    {
      name: 'voron-bed',
      type: 'generic',
      version: '1',
      config: { printer: 'another-printer', snapshot_url: bed.snapshot_url },
    },
  ];
  const plan = planCameras([nozzle, bed], cameras, PRINTER, 'voron');

  assert.deepEqual(plan.present, [nozzle]);
  assert.deepEqual(
    plan.add.map((write) => write.name),
    ['voron-bed-2'],
  );
});

await test('a long name is cut to 63 characters with its number kept', () => {
  const long = 'x'.repeat(70);
  const first = cameraName('voron', long, new Set());
  assert.equal(first.length, 63);
  const second = cameraName('voron', long, new Set([first]));
  assert.equal(second.length, 63);
  assert.ok(second.endsWith('-2'));
  assert.equal(cameraName('voron', '', new Set()), 'voron-camera');
});

await test('one refused write does not stop the others', async () => {
  /** @type {string[]} */
  const sent = [];
  const client = {
    /** @param {{ path: { camera: string } }} request */
    putCamera: (request) => {
      sent.push(request.path.camera);
      return request.path.camera === 'voron-nozzle-cam'
        ? Promise.reject(new Error('taken'))
        : Promise.resolve({});
    },
  };
  const result = await importCameras(
    client,
    planCameras([nozzle, bed], [], PRINTER, 'voron'),
  );

  assert.deepEqual(sent, ['voron-nozzle-cam', 'voron-bed']);
  assert.deepEqual(
    result.added.map((write) => write.name),
    ['voron-bed'],
  );
  assert.equal(result.failed[0]?.write.name, 'voron-nozzle-cam');
});
