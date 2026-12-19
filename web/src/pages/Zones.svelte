<script lang="ts">
  import { onMount } from 'svelte'
  import { api, cache, loadZones, live, type Zone, type RunView, type Settings } from '../lib/api.svelte'
  import { displayRuns, remainingSeconds } from '../lib/schedule'
  import { t } from '../lib/i18n.svelte'
  import { dur } from '../lib/format'
  import { toast, errMsg } from '../lib/ui.svelte'
  import Sunrise from '../lib/Sunrise.svelte'
  import Plant from '../lib/Plant.svelte'
  import Icon from '../lib/Icon.svelte'

  let editing = $state<Zone | null>(null)
  let dialog: HTMLDialogElement
  let outputs = $state(8)
  let maxOpen = $state(0)

  let now = $state(Date.now())
  onMount(() => {
    loadZones()
    api<{ outputs: number }>('GET', '/api/info')
      .then((i) => (outputs = i.outputs))
      .catch(() => {})
    api<Settings>('GET', '/api/settings')
      .then((s) => (maxOpen = s.max_open_zones))
      .catch(() => {})
    const id = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(id)
  })

  // The run (running, waiting or queued) of each zone, from the live state.
  const { active, queued } = $derived(displayRuns(live.status?.runner))
  const runs = $derived.by(() => {
    // eslint-disable-next-line svelte/prefer-svelte-reactivity -- rebuilt by $derived, never mutated after
    const m = new Map<number, RunView>()
    for (const v of [...active, ...queued]) if (!m.has(v.zone_id)) m.set(v.zone_id, v)
    return m
  })
  const openCount = $derived(active.length)

  let showDisabled = $state(false)
  const disabledCount = $derived(cache.zones.filter((z) => !z.enabled && !runs.has(z.id)).length)
  const visible = $derived(
    cache.zones.filter((z) => (z.enabled || showDisabled || runs.has(z.id)) && runs.get(z.id)?.state !== 'running'),
  )
  const left = (r: RunView) => remainingSeconds(r, now + live.clockSkewMs)
  async function stop(r: RunView) {
    try {
      await api('POST', '/api/stop', { run_id: r.run_id })
    } catch (e) {
      toast(errMsg(e), true)
    }
  }

  function open(z?: Zone) {
    const used = new Set(cache.zones.map((x) => x.output_index))
    let free = 0
    while (used.has(free)) free++
    editing = z
      ? { ...z }
      : {
          id: 0,
          output_index: free,
          name: '',
          enabled: true,
          group_id: 1,
          uses_master: false,
          ignore_rain: false,
          ignore_sensor: false,
          max_minutes: 60,
          sort_order: free,
        }
    dialog.showModal()
  }

  async function save(e: Event) {
    e.preventDefault()
    if (!editing) return
    try {
      const z = {
        ...editing,
        output_index: Number(editing.output_index),
        group_id: Number(editing.group_id),
        max_minutes: Number(editing.max_minutes),
      }
      if (z.id) await api('PUT', `/api/zones/${z.id}`, z)
      else await api('POST', '/api/zones', z)
      await loadZones()
      dialog.close()
      toast(t('saved'))
    } catch (err) {
      toast(errMsg(err), true)
    }
  }

  async function test(z: Zone) {
    try {
      await api('POST', '/api/run/zone', { zone_id: z.id, seconds: 60 })
      toast(`${z.name}: ${t('test_1min')}`)
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
</script>

<Sunrise title={t('zones')} />
{#if openCount}
  <div class="card feature">
    <div class="eyebrow">
      <Icon name="droplet" size={16} />{maxOpen ? t('open_of', { n: openCount, max: maxOpen }) : t('running_now')}
    </div>
    {#each active as r (r.run_id)}
      {@const z = cache.zones.find((zone) => zone.id === r.zone_id)}
      <div class="row current">
        <Plant zone={r.zone_id} />
        <button class="ghost grow edit" disabled={!z} onclick={() => z && open(z)}
          ><span
            ><strong>{z?.name ?? '#' + r.zone_id}</strong>
            {#if z}<span class="muted small" style="display:block"
                >{t('zone')} {z.output_index + 1} · ≤ {z.max_minutes} {t('min')}</span
              >{/if}</span
          ></button
        >
        <strong class="tnum">{dur(left(r))}</strong>
        <button class="icon-btn round danger" aria-label="{t('stop')} {z?.name}" onclick={() => stop(r)}
          ><Icon name="stop" /></button
        >
      </div>
      <div class="bar"><i style="width:{Math.max(0, 100 - (left(r) / r.seconds) * 100)}%"></i></div>
    {/each}
  </div>
{/if}
<header class="top">
  {#if openCount}<h2>{t('other_zones')}</h2>{:else if maxOpen}<span class="small muted"
      >{t('open_of', { n: openCount, max: maxOpen })}</span
    >{/if}
  {#if disabledCount}<button
      class="ghost small"
      aria-pressed={showDisabled}
      onclick={() => (showDisabled = !showDisabled)}
      >{showDisabled ? t('hide_disabled') : t('disabled')} ({disabledCount})</button
    >{/if}
  {#if cache.zones.length < outputs}<button class="primary" onclick={() => open()}
      ><Icon name="plus" />{t('new_zone')}</button
    >{/if}
</header>

{#if visible.length}<div class="card zone-list">
    <ul class="list">
      {#each visible as z (z.id)}
        {@const r = runs.get(z.id)}

        <li>
          <div class="row">
            <span class="zone-num">{z.output_index + 1}</span>
            <button
              class="ghost grow"
              style="justify-content:flex-start;text-align:left;padding:4px"
              onclick={() => open(z)}
            >
              <span class="grow">
                <span class:muted={!z.enabled} style="font-weight:600">{z.name}</span>
                <span class="small muted" style="display:block">
                  {z.enabled ? '' : t('disabled') + ' · '}{z.group_id
                    ? `${t('group_short')} ${z.group_id}`
                    : t('parallel')}{z.ignore_rain ? ' · ' + t('ignore_rain') : ''}{z.uses_master
                    ? ' · ' + t('uses_master')
                    : ''} · ≤ {z.max_minutes}
                  {t('min')}
                </span>
              </span>
              <Icon name="edit" size={20} />
            </button>
            {#if r}
              <span class="chip warn small">{t('waiting_slot')}</span>
              <button class="icon-btn round danger" onclick={() => stop(r)} aria-label={t('stop')} title={t('stop')}
                ><Icon name="stop" /></button
              >
            {:else}
              <button
                class="test"
                onclick={() => test(z)}
                disabled={!z.enabled}
                aria-label={t('test_1min')}
                title={t('test_1min')}><Icon name="play" size={17} />1 {t('min')}</button
              >
            {/if}
          </div>
        </li>
      {/each}
    </ul>
  </div>{/if}

<dialog bind:this={dialog}>
  {#if editing}
    <form class="stack" onsubmit={save}>
      <div class="row spread">
        <h3 class="ellipsis">{editing.id ? editing.name : t('new_zone')}</h3>
        <button type="button" class="icon-btn ghost" aria-label={t('cancel')} onclick={() => dialog.close()}
          ><Icon name="x" /></button
        >
      </div>
      <label class="field"><span>{t('name')}</span><input bind:value={editing.name} required maxlength="40" /></label>
      <div class="grid2">
        <label class="field"
          ><span>{t('output')}</span>
          <select bind:value={editing.output_index}>
            {#each Array.from({ length: outputs }, (_, i) => i) as i}<option value={i}>{i + 1}</option>{/each}
          </select>
        </label>
        <label class="field"
          ><span>{t('max_minutes')}</span><input
            type="number"
            min="1"
            max="720"
            bind:value={editing.max_minutes}
            required
          /></label
        >
      </div>
      <label class="field"
        ><span>{t('group')} <small>({t('group_hint')})</small></span><input
          type="number"
          min="0"
          max="99"
          bind:value={editing.group_id}
        /></label
      >
      <label class="check"><input type="checkbox" bind:checked={editing.enabled} />{t('enabled')}</label>
      <label class="check"><input type="checkbox" bind:checked={editing.ignore_rain} />{t('ignore_rain')}</label>
      <label class="check"><input type="checkbox" bind:checked={editing.ignore_sensor} />{t('ignore_sensor')}</label>
      <label class="check"><input type="checkbox" bind:checked={editing.uses_master} />{t('uses_master')}</label>
      <div class="row">
        <button type="button" class="grow" onclick={() => dialog.close()}>{t('cancel')}</button>
        <button class="primary grow"><Icon name="check" />{t('save')}</button>
      </div>
    </form>
  {/if}
</dialog>

<style>
  .top {
    margin: 8px 0;
  }
  .top h2 {
    margin: 0;
  }
  .top button.ghost {
    color: var(--accent);
    padding: 4px;
  }
  .current {
    margin-top: 10px;
  }
  .edit {
    justify-content: flex-start;
    text-align: left;
    padding: 2px;
  }
  .test {
    background: var(--accent-soft);
    color: var(--accent);
    font-size: 0.77rem;
    padding: 5px 10px;
    gap: 4px;
    border: none;
    white-space: nowrap;
  }
  @media (max-width: 350px) {
    .list .ghost :global(.icon) {
      display: none;
    }
  }
  .zone-num {
    width: 34px;
    height: 34px;
    background: var(--bg);
  }
  li .small {
    font-size: 0.77rem;
  }

  @media (min-width: 820px) {
    .zone-list {
      background: none;
      border: none;
      padding: 0;
      box-shadow: none;
    }
    .zone-list .list {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 16px var(--gap);
    }
    .zone-list li {
      padding: 18px;
      background: var(--surface);
      border: 1px solid var(--line);
      border-radius: var(--radius);
      box-shadow: var(--shadow);
    }
    .zone-num {
      background: var(--accent-soft);
      color: var(--accent);
      width: 44px;
      height: 44px;
    }
    li .small,
    .test {
      font-size: 0.85rem;
    }
  }
</style>
