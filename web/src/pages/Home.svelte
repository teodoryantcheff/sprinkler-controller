<script lang="ts">
  import { onMount } from 'svelte'
  import { api, live, cache, session, type RunView } from '../lib/api.svelte'
  import { displayRuns, remainingSeconds } from '../lib/schedule'
  import { t } from '../lib/i18n.svelte'
  import { dur, clock, when, dateLabel, zoneName, programName, minutes } from '../lib/format'
  import { toast, errMsg } from '../lib/ui.svelte'
  import { install, promptInstall } from '../lib/install.svelte'
  import Plant from '../lib/Plant.svelte'
  import Sunrise from '../lib/Sunrise.svelte'
  import Icon from '../lib/Icon.svelte'

  const s = $derived(live.status)
  const tz = $derived(s?.timezone || 'Europe/Sofia')
  let now = $state(Date.now())
  onMount(() => {
    const id = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(id)
  })
  const serverNow = $derived(now + live.clockSkewMs)

  const runs = $derived(displayRuns(s?.runner))
  const first = $derived(runs.active[0])
  const left = (r: RunView) => remainingSeconds(r, serverNow)
  const upcoming = $derived(
    s?.runner.fault || s?.runner.paused || s?.clock_waiting || !s?.controller_on ? undefined : s.next[0],
  )

  const caption = $derived.by(() => {
    if (!s) return t('loading')
    if (first) return t('left_of', { time: dur(first.seconds) })
    if (s.runner.fault) return ''
    if (upcoming) return t('up_next')
    return runs.queued.length ? t('queued') : t('idle')
  })

  function countdown(n: number) {
    return n >= 3600 ? dur(n) : [Math.floor(n / 60), n % 60].map((v) => String(v).padStart(2, '0')).join(':')
  }

  let runDialog: HTMLDialogElement
  let rainDialog: HTMLDialogElement
  let pickZone = $state(0)
  let pickMinutes = $state(10)
  let busy = $state(false)

  const runnable = $derived(cache.zones.filter((z) => z.enabled))
  const maxMinutes = $derived(cache.zones.find((z) => z.id === pickZone)?.max_minutes ?? 60)
  const runningZones = $derived(new Set(runs.active.map((r) => r.zone_id)))

  async function act(fn: () => Promise<unknown>, ok?: string) {
    busy = true
    try {
      await fn()
      if (ok) toast(ok)
    } catch (e) {
      toast(errMsg(e), true)
    } finally {
      busy = false
    }
  }

  function openRun(zoneId?: number) {
    pickZone = zoneId ?? pickZone ?? runnable[0]?.id
    if (!pickZone && runnable.length) pickZone = runnable[0].id
    runDialog.showModal()
  }

  function step(d: number) {
    const v = Math.round(Number(pickMinutes) || 0) + d
    pickMinutes = Math.min(maxMinutes, Math.max(1, v))
  }

  async function startRun(e: Event) {
    e.preventDefault()
    const name = zoneName(cache.zones, pickZone)
    await act(
      () => api('POST', '/api/run/zone', { zone_id: pickZone, seconds: Math.round(pickMinutes * 60) }),
      `${name}: ${minutes(pickMinutes * 60)}`,
    )
    runDialog.close()
  }

  async function stopAll() {
    if (!confirm(t('confirm_stop_all'))) return
    await act(() => api('POST', '/api/stop', {}), t('stop_all'))
  }

  async function rainDelay(hours: number) {
    await act(() => api('POST', '/api/raindelay', { hours }))
    rainDialog.close()
  }
</script>

<div class="columns">
  <div class="overview">
    <Sunrise
      home
      date={s ? dateLabel(s.now, tz) : t('loading')}
      title={session.deviceName || 'Sprinkler'}
      progress={first ? Math.max(0, 100 - (100 * left(first)) / first.seconds) : 0}
      value={first ? countdown(left(first)) : upcoming ? clock(upcoming.est_start, tz) : ''}
      {caption}
    />

    {#if s}
      <div class="panel">
        {#if s.runner.fault}
          <div class="banner bad" role="alert">
            <Icon name="alert" />
            <div class="grow">
              <strong>{t('fault')}</strong>
              <div class="small">{s.runner.fault}</div>
              <button
                class="danger"
                style="margin-top:8px"
                onclick={() => act(() => api('POST', '/api/fault/clear', {}))}
                ><Icon name="check" />{t('clear_fault')}</button
              >
            </div>
          </div>
        {/if}
        {#if s.clock_waiting}<div class="banner warn" role="alert"><Icon name="alert" />{t('clock_waiting')}</div>{/if}
        {#if !s.controller_on}<div class="banner warn"><Icon name="alert" />{t('controller_off')}</div>{/if}
        {#if s.runner.driver === 'sim'}<div class="banner info"><Icon name="chip" />{t('driver_sim')}</div>{/if}

        {#if s.sensor.error}<div class="banner warn" role="alert">{t('sensor_error')} · {s.sensor.error}</div>{/if}
        {#if s.runner.paused}
          <div class="banner warn row spread">
            <Icon name="pause" /><span class="grow">{t('paused')}</span><button
              onclick={() => act(() => api('POST', '/api/resume', {}))}><Icon name="play" />{t('resume')}</button
            >
          </div>
        {/if}
        <div class="card feature">
          {#if first}
            <div class="row spread">
              <span class="eyebrow"><Icon name="droplet" size={16} />{t('watering_now')}</span>
              {#if !s.runner.paused}<button
                  class="ghost small pause"
                  onclick={() => act(() => api('POST', '/api/pause', {}))}
                  ><Icon name="pause" size={18} />{t('pause')}</button
                >{/if}
            </div>
            {#each runs.active as r, i (r.run_id)}
              <div class="row active-run">
                <div class="grow">
                  <strong class="zone-name">{zoneName(cache.zones, r.zone_id)}</strong>
                  <div class="small muted">{programName(cache.programs, r.program_id)} · {dur(r.seconds)}</div>
                </div>
                {#if i > 0}<strong class="tnum">{countdown(left(r))}</strong>{/if}
                <button
                  class="icon-btn round danger"
                  aria-label="{t('stop')} {zoneName(cache.zones, r.zone_id)}"
                  title={t('stop')}
                  onclick={() => act(() => api('POST', '/api/stop', { run_id: r.run_id }))}><Icon name="stop" /></button
                >
              </div>
              {#if i > 0}<div class="bar">
                  <i style="width:{Math.max(0, 100 - (left(r) / r.seconds) * 100)}%"></i>
                </div>{/if}
            {/each}
          {:else}
            <div class="row spread">
              <div class="grow">
                <strong class="zone-name"
                  >{s.runner.fault ? t('fault') : runs.queued.length ? t('queued') : t('idle_zones')}</strong
                >
                {#if upcoming}<div class="small muted">
                    {zoneName(cache.zones, upcoming.zone_id)} · {when(upcoming.est_start, tz, new Date(serverNow))}
                  </div>{/if}
              </div>
              {#if s.sun}<span class="small muted daylight"
                  ><Icon name="sun" size={17} />{clock(s.sun.sunrise, tz)} – {clock(s.sun.sunset, tz)}</span
                >{/if}
            </div>
          {/if}
          <div class="row controls">
            <button class="primary big" onclick={() => openRun()} disabled={!runnable.length || busy}
              ><Icon name="play" />{t('run_zone')}</button
            >
            <button class="danger big" onclick={stopAll} disabled={busy}><Icon name="stop" />{t('stop_all')}</button>
          </div>
        </div>
        <div class="stats">
          <div title={t('wl_manual')}>
            <Icon name="droplet" size={21} /><small>{t('level')}</small><strong>{s.watering_level}%</strong>
          </div>
          {#if s.sensor.enabled}<div class:alert={s.sensor.wet || s.sensor.error}>
              <Icon name="sensor" size={21} /><small>{t('sensor')}</small><strong
                >{s.sensor.error ? '—' : s.sensor.wet ? t('wet') : t('dry')}</strong
              >
            </div>{/if}
          <button
            class:alert={s.rain_delay_until}
            onclick={() => rainDialog.showModal()}
            aria-label={t('set_rain_delay')}
            ><Icon name="rain" size={21} /><small>{t('delay')}</small><strong
              >{s.rain_delay_until ? t('on') : t('off')}</strong
            ></button
          >
        </div>
        {#if s.rain_delay_until}<button class="banner warn" onclick={() => rainDialog.showModal()}
            >{t('rain_delay_until', { t: when(s.rain_delay_until, tz, new Date(serverNow), true) })}</button
          >{/if}
        {#if first && s.sun}<div class="small muted daylight">
            <Icon name="sun" size={17} />{clock(s.sun.sunrise, tz)} – {clock(s.sun.sunset, tz)}
          </div>{/if}
      </div>
    {/if}
  </div>
  {#if s}
    <div class="agenda">
      {#if runs.queued.length}
        <h2><Icon name="list" />{t('queued')}</h2>
        <div class="card">
          <ul class="list">
            {#each runs.queued as r (r.run_id)}
              <li class="row spread">
                <div class="grow">
                  <div class="ellipsis">{zoneName(cache.zones, r.zone_id)}</div>
                  <div class="small muted ellipsis">
                    {programName(cache.programs, r.program_id)} · {dur(r.remaining)}
                  </div>
                </div>
                <span class="tnum small muted">{clock(r.est_start, tz)}</span>
                <button
                  class="icon-btn ghost"
                  aria-label={t('stop')}
                  title={t('stop')}
                  onclick={() => act(() => api('POST', '/api/stop', { run_id: r.run_id }))}><Icon name="x" /></button
                >
              </li>
            {/each}
          </ul>
        </div>
      {/if}

      <div class="schedule">
        <h2 class="row spread">
          <span>{t('up_next')}</span>
          <a class="small" href="#/week">{t('week_view')}<Icon name="right" size={16} /></a>
        </h2>
        <div class="upcoming">
          {#if s.next.length === 0}
            <span class="muted">{t('no_next')}</span>
          {:else}
            <ul class="list">
              {#each s.next as n}
                <li class="row spread">
                  <Plant zone={n.zone_id} />
                  <div class="grow">
                    <div class="ellipsis"><strong>{zoneName(cache.zones, n.zone_id)}</strong></div>
                    <div class="small muted ellipsis">
                      {programName(cache.programs, n.program_id)}{n.scale_pct !== 100 ? ` · ${n.scale_pct}%` : ''}
                    </div>
                  </div>
                  <div style="text-align:right">
                    <div class="tnum">{when(n.est_start, tz, new Date(serverNow))}</div>
                    <div class="small muted">{dur(n.seconds)}</div>
                  </div>
                </li>
              {/each}
            </ul>
          {/if}
        </div>
      </div>

      {#if runnable.length}
        <section class="shortcuts">
          <h2 class="row spread">
            <span>{t('zones')}</span>
            <a class="small" href="#/zones">{t('manage_zones')}<Icon name="right" size={16} /></a>
          </h2>
          <div class="zone-grid">
            {#each runnable as z (z.id)}
              <button
                disabled={busy}
                onclick={() => openRun(z.id)}
                aria-label="{t('run_zone')} · {z.output_index + 1} · {z.name}"
              >
                <Plant zone={z.id} />
                <span class="grow">
                  <small class="muted">{t('zone')} {z.output_index + 1}</small>
                  <span>{z.name}</span>
                </span>
                {#if runningZones.has(z.id)}<span class="live-dot" title={t('running_now')}></span>{:else}<Icon
                    name="play"
                    size={18}
                  />{/if}
              </button>
            {/each}
          </div>
        </section>
      {/if}

      {#if s.sensor.sim && s.sensor.enabled}
        <h2><Icon name="sensor" />{t('sim_sensor')}</h2>
        <div class="card row spread">
          <span>{s.sensor.raw ? t('sensor_wet') : t('sensor_dry')}</span>
          <button onclick={() => act(() => api('POST', '/api/sim/sensor', { wet: !s.sensor.raw }))}
            >{s.sensor.raw ? t('make_dry') : t('make_wet')}</button
          >
        </div>
      {/if}
      {#if install.canPrompt && !install.installed}<button class="small" onclick={promptInstall}
          >{t('install_app')}</button
        >{/if}
    </div>
  {/if}
</div>
<dialog bind:this={runDialog}>
  <form class="stack" onsubmit={startRun}>
    <div class="row spread">
      <h3>{t('run_zone')}</h3>
      <button type="button" class="icon-btn ghost" aria-label={t('cancel')} onclick={() => runDialog.close()}
        ><Icon name="x" /></button
      >
    </div>
    <div class="tiles" role="group" aria-label={t('zone')}>
      {#each runnable as z (z.id)}
        <button type="button" class="tile" aria-pressed={pickZone === z.id} onclick={() => (pickZone = z.id)}>
          <span class="row" style="gap:6px"
            ><Icon name="droplet" size={18} /><span class="num">{z.output_index + 1}</span>
            {#if runningZones.has(z.id)}<span class="live-dot" title={t('running_now')}></span>{/if}</span
          >
          <span class="name">{z.name}</span>
        </button>
      {/each}
    </div>
    <div>
      <div class="small muted" style="margin-bottom:6px">{t('minutes')}</div>
      <div class="stepper">
        <button type="button" class="icon-btn lg round" aria-label="−1" onclick={() => step(-1)}
          ><Icon name="minus" /></button
        >
        <input
          type="number"
          inputmode="decimal"
          min="0.1"
          max={maxMinutes}
          step="any"
          bind:value={pickMinutes}
          required
          aria-label={t('minutes')}
        />
        <button type="button" class="icon-btn lg round" aria-label="+1" onclick={() => step(1)}
          ><Icon name="plus" /></button
        >
      </div>
    </div>
    <div class="row wrap-row">
      {#each [1, 5, 10, 20, 30] as m}<button
          type="button"
          class="chip {pickMinutes === m ? 'ok' : ''}"
          onclick={() => (pickMinutes = m)}>{m} {t('min')}</button
        >{/each}
    </div>
    <button class="primary big" style="width:100%" disabled={busy || !pickZone}><Icon name="play" />{t('start')}</button
    >
  </form>
</dialog>

<dialog bind:this={rainDialog}>
  <div class="stack">
    <div class="row spread">
      <h3 class="row" style="gap:8px"><Icon name="rain" />{t('set_rain_delay')}</h3>
      <button type="button" class="icon-btn ghost" aria-label={t('cancel')} onclick={() => rainDialog.close()}
        ><Icon name="x" /></button
      >
    </div>
    <div class="grid2" style="grid-template-columns:1fr 1fr">
      {#each [12, 24, 48, 72] as h}<button style="min-height:56px" onclick={() => rainDelay(h)}>{h} {t('hours')}</button
        >{/each}
    </div>
    {#if s?.rain_delay_until}<button style="width:100%" onclick={() => rainDelay(0)}
        ><Icon name="x" />{t('clear')}</button
      >{/if}
  </div>
</dialog>

<style>
  .panel {
    position: relative;
  }
  .zone-name {
    font-size: 1.28rem;
    letter-spacing: -0.03em;
  }
  .daylight {
    display: flex;
    align-items: center;
    gap: 4px;
    white-space: nowrap;
    font-size: 0.76rem;
  }
  .controls {
    margin-top: 14px;
  }
  .active-run + .active-run,
  .bar + .active-run {
    margin-top: 12px;
  }

  .pause {
    margin: -5px 0 2px;
    padding: 4px;
    color: var(--accent);
  }
  .stats {
    display: flex;
    margin: 14px 0;
    align-items: center;
  }
  .stats > * {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 2px 6px;
    align-items: center;
    flex: 1;
    padding: 5px 0 5px 9px;
    border: none;
    text-align: left;
    background: none;
    border-radius: 0;
    color: var(--text);
    font-size: 1rem;
  }
  .stats > * + * {
    border-left: 1px solid var(--line);
  }
  .stats :global(.icon) {
    grid-row: span 2;
    color: var(--accent);
  }
  .stats button small {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .stats small {
    color: var(--muted);
    font-size: 0.77rem;
    font-weight: 450;
  }
  .stats .alert {
    color: var(--warn);
    background: var(--warn-soft);
  }
  .upcoming {
    font-size: 0.9rem;
  }
  h2 {
    margin-top: 12px;
  }
  h2 a {
    display: flex;
    align-items: center;
    gap: 3px;
    letter-spacing: 0;
  }
  @media (max-width: 360px) {
    .stats > * {
      padding-left: 4px;
      column-gap: 3px;
    }
    .daylight {
      flex-direction: column;
    }
  }

  .live-dot {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--water);
  }

  .shortcuts {
    display: none;
  }
  @media (min-width: 820px) {
    .overview,
    .schedule {
      background: var(--surface);
      border: 1px solid var(--line);
      border-radius: var(--radius);
      box-shadow: var(--shadow);
    }
    .panel,
    .schedule {
      padding: var(--gap);
    }
    .panel .feature {
      background: none;
      border: 0;
      box-shadow: none;
      padding: 0;
    }
    .stats {
      margin: 20px 0 0;
      padding-top: 16px;
      border-top: 1px solid var(--line);
    }
    .stats ~ * {
      margin: 16px 0 0;
    }
    .agenda > h2:first-child,
    .schedule h2 {
      margin-top: 0;
    }
    .agenda > .card + .schedule,
    .shortcuts {
      margin-top: var(--gap);
    }
    .upcoming {
      font-size: 1rem;
    }
    .upcoming li:last-child {
      padding-bottom: 0;
    }
    .shortcuts {
      display: block;
    }
    .zone-grid {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 12px;
    }
    .zone-grid button {
      text-align: left;
      padding: 14px;
      gap: 10px;
      border-radius: var(--radius);
      box-shadow: var(--shadow);
    }
    .zone-grid button:hover {
      background: var(--accent-soft);
      border-color: var(--accent);
    }
    .zone-grid small {
      display: block;
      font-weight: 450;
    }
    .zone-grid :global(.icon) {
      color: var(--accent);
    }
  }
  @media (820px <= width < 1040px) {
    .zone-grid button {
      padding: 10px;
      gap: 6px;
      font-size: 0.86rem;
    }
    .zone-grid :global(.icon) {
      display: none;
    }
  }
</style>
