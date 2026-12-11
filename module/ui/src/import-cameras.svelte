<!--
  The webcams Moonraker has configured for one printer, and the Prusa Connect
  cameras they become.

  With `auto`, the webcams are imported as soon as the printer has published
  them, once: that is the last step of adding a printer. Without it, a button
  imports what is new: that is the printer's hardware view, for a webcam added
  in Moonraker after the printer was.

  A webcam a camera of this printer already shows, by its address, is left
  alone, so importing twice adds nothing. Nothing is removed: a camera of a
  webcam that is gone from Moonraker stays until a person removes it on the
  printer's Cameras tab.
-->
<script lang="ts">
  import type { Device } from '@prusa/connect-ui/domain';
  import { describeFault } from '@prusa/connect-ui/i18n';
  import {
    Alert,
    AlertDescription,
    AlertTitle,
    Button,
    FaultAlert,
  } from '@prusa/connect-ui/primitives';
  import { untrack } from 'svelte';

  import {
    importCameras,
    planCameras,
    webcamsOf,
    type CameraDeclaration,
    type CameraPlan,
    type ImportResult,
  } from './cameras';
  import { heldHost } from './host';

  interface Props {
    /** The endpoint's name, which each camera's name starts with. */
    machine: string;
    /** The printer the endpoint produced, once it has connected. */
    device: Device | undefined;
    /** Import without a click, once, when the webcams arrive. */
    auto?: boolean;
  }

  const { machine, device, auto = false }: Props = $props();

  const host = heldHost();
  const t = host.t;

  const webcams = $derived(webcamsOf(device));

  let allowed = $state<boolean | undefined>();
  let cameras = $state<readonly CameraDeclaration[] | undefined>();
  let busy = $state(false);
  let failure = $state<Error | undefined>();
  let result = $state<ImportResult | undefined>();
  let started = false;

  const plan = $derived<CameraPlan | undefined>(
    webcams === undefined || cameras === undefined || device === undefined
      ? undefined
      : planCameras(webcams, cameras, device.id, machine),
  );

  const readCameras = async (): Promise<void> => {
    const page = await host.client.listCameraSettings({}, host.signal);
    cameras = page.items ?? [];
  };

  const prepare = async (): Promise<void> => {
    try {
      const decision = await host.client.checkAccess(
        {
          body: {
            action: 'configure_resource',
            object_type: 'resource_kind',
            object_id: 'camera',
          },
        },
        host.signal,
      );
      allowed = decision.allowed;
      if (allowed) await readCameras();
    } catch (error) {
      failure = error instanceof Error ? error : new Error(String(error));
    }
  };

  const run = async (): Promise<void> => {
    if (busy || plan === undefined) return;
    busy = true;
    failure = undefined;
    try {
      result = await importCameras(host.client, plan, host.signal);
      await readCameras();
    } catch (error) {
      failure = error instanceof Error ? error : new Error(String(error));
    } finally {
      busy = false;
    }
  };

  // Permission and the camera list are read once the printer has published
  // its webcams, so a printer with none costs no request.
  $effect(() => {
    if (webcams === undefined || webcams.length === 0) return;
    untrack(() => {
      if (allowed === undefined && failure === undefined) void prepare();
    });
  });

  $effect(() => {
    if (!auto || plan === undefined || plan.add.length === 0) return;
    untrack(() => {
      if (started) return;
      started = true;
      void run();
    });
  });

  const fault = $derived(
    failure === undefined ? undefined : describeFault(failure),
  );
  const skipReason = (reason: string | undefined): string =>
    reason === 'credentials'
      ? t('machines.cameras.skipped.credentials')
      : t('machines.cameras.skipped.unusable');
</script>

{#if webcams !== undefined && webcams.length > 0}
  <section class="flex flex-col gap-3" data-part="cameras">
    <h3 class="text-sm font-medium">{t('machines.cameras.title')}</h3>

    {#if fault !== undefined}
      <FaultAlert {fault} />
    {:else if allowed === false}
      <p class="text-sm text-muted-foreground">
        {t('machines.cameras.notAllowed', { count: webcams.length })}
      </p>
    {:else if plan !== undefined}
      {#if result !== undefined && result.added.length > 0}
        <Alert data-part="cameras-added">
          <AlertTitle>
            {t('machines.cameras.added', { count: result.added.length })}
          </AlertTitle>
          <AlertDescription>
            {result.added.map((write) => write.name).join(', ')}
          </AlertDescription>
        </Alert>
      {/if}
      {#if result !== undefined && result.failed.length > 0}
        <Alert variant="warning" data-part="cameras-failed">
          <AlertTitle>
            {t('machines.cameras.failed', { count: result.failed.length })}
          </AlertTitle>
          <AlertDescription>
            {result.failed
              .map(
                (miss) =>
                  `${miss.write.name}: ${describeFault(miss.error).title}`,
              )
              .join('; ')}
          </AlertDescription>
        </Alert>
      {/if}

      <ul class="flex flex-col gap-1 text-sm">
        {#each plan.add as write (write.name)}
          <li>
            {t('machines.cameras.new', { name: write.webcam.name })}
          </li>
        {/each}
        {#each plan.present as webcam, index (`present-${String(index)}`)}
          <li class="text-muted-foreground">
            {t('machines.cameras.present', { name: webcam.name })}
          </li>
        {/each}
        {#each plan.skipped as webcam, index (`skipped-${String(index)}`)}
          <li class="text-muted-foreground">
            {t('machines.cameras.skipped', {
              name: webcam.name,
              reason: skipReason(webcam.skipped),
            })}
          </li>
        {/each}
      </ul>

      {#if plan.add.length > 0 && !(auto && busy)}
        <div>
          <Button
            variant="secondary"
            onclick={() => void run()}
            disabled={busy}
            aria-busy={busy}
          >
            {t('machines.cameras.import', { count: plan.add.length })}
          </Button>
        </div>
      {/if}
    {/if}
  </section>
{/if}
