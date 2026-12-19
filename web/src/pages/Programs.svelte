<script lang="ts">
  import { onMount } from 'svelte'
  import { api, cache, loadPrograms, loadZones, type Program } from '../lib/api.svelte'
  import { t } from '../lib/i18n.svelte'
  import { daySummary, startSummary, zoneSummary } from '../lib/format'
  import { toast, errMsg, go } from '../lib/ui.svelte'
  import Plant from '../lib/Plant.svelte'
  import Sunrise from '../lib/Sunrise.svelte'
  import Icon from '../lib/Icon.svelte'

  onMount(() => {
    loadPrograms()
    loadZones()
  })

  async function toggle(p: Program) {
    try {
      await api('PUT', `/api/programs/${p.id}`, { ...p, enabled: !p.enabled })
      await loadPrograms()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }

  async function runNow(p: Program) {
    try {
      await api('POST', `/api/programs/${p.id}/run`, {})
      toast(`${p.name}: ${t('run_now')}`)
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
</script>

<Sunrise title={t('programs')} />
<header class="top">
  <div class="seg" role="group">
    <button aria-pressed="true">{t('list_view')}</button>
    <button aria-pressed="false" onclick={() => go('/week')}>{t('week')}</button>
  </div>
  <button class="primary" onclick={() => go('/programs/new')}><Icon name="plus" size={18} />{t('new_program')}</button>
</header>

<div class="programs">
  {#each cache.programs as p (p.id)}
    <div class="card">
      <div class="row spread" style="align-items:flex-start">
        <Plant zone={p.zones[0]?.zone_id} />
        <a class="grow" href={'#/programs/' + p.id} style="color:inherit;text-decoration:none">
          <div style="font-weight:600;font-size:1.05rem" class:muted={!p.enabled}>{p.name}</div>
          <div class="small muted">{daySummary(p)} · {startSummary(p.start_rule)}</div>
        </a>
        <input
          type="checkbox"
          checked={p.enabled}
          onchange={() => toggle(p)}
          aria-label={t('enabled')}
          title={p.enabled ? t('enabled') : t('disabled')}
        />
      </div>
      <div class="row small muted summary"><Icon name="clock" size={17} />{zoneSummary(p, cache.zones)}</div>
      <div class="row actions">
        <button class="grow" onclick={() => runNow(p)}><Icon name="play" />{t('run_now')}</button>
        <a class="btn grow" href={'#/programs/' + p.id}><Icon name="edit" />{t('edit')}</a>
      </div>
    </div>
  {:else}
    <p class="muted">—</p>
  {/each}
</div>

<style>
  .summary {
    margin: 13px 0;
  }
  .actions {
    border-top: 1px solid var(--line);
    padding-top: 5px;
    margin-bottom: -7px;
  }
  .actions > * {
    color: var(--accent);
    border: 0;
    background: none;
    padding: 6px;
    border-radius: 0;
    font-size: 0.86rem;
  }
  .actions a {
    border-left: 1px solid var(--line);
  }
  .actions :global(.icon) {
    width: 18px;
    height: 18px;
  }

  @media (min-width: 820px) {
    .programs {
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(350px, 1fr));
      gap: var(--gap);
    }
    .programs .card {
      margin: 0;
      display: flex;
      flex-direction: column;
    }
    .actions {
      margin-top: auto;
    }
    .summary {
      line-height: 1.55;
      align-items: flex-start;
    }
    .summary :global(.icon) {
      margin-top: 2px;
    }
  }
</style>
