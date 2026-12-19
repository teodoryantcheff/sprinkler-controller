<script lang="ts">
  // A decorative marker, consistent for a given valve throughout the app.
  import { cache } from './api.svelte'
  let { zone }: { zone: number | undefined } = $props()
  const output = $derived(cache.zones.find((z) => z.id === zone)?.output_index)
</script>

<span aria-hidden="true" class:trees={output === 4} class:flowers={output === 6}>
  <svg width="28" height="28" viewBox="0 0 28 28">
    {#if output === 4}
      <path fill="#43795a" d="M2 22L8 6l6 16M14 22l6-14 6 14" /><path fill="#205942" d="M7 23L14 2l7 21" />
    {:else if output === 6}
      <path fill="#688748" d="M14 26Q3 25 3 16Q13 16 14 26Q15 16 25 16Q24 25 14 26" /><path
        d="M14 25V10"
        stroke="#487537"
        stroke-width="2"
      />
      {#each Array(6).keys() as i (i)}
        <ellipse cx="14" cy="6" rx="3.3" ry="5" transform="rotate({60 * i} 14 10)" fill="#df7546" />
      {/each}
      <circle cx="14" cy="10" r="3" fill="#ffda78" />
    {:else}
      <path fill="#458441" d="M4 23Q5 16 1 10Q8 13 10 21Q10 10 17 4Q13 15 15 21Q17 12 26 11Q21 15 20 23Z" /><path
        fill="#7ea436"
        d="M10 23Q10 14 6 6Q14 10 14 23M16 23Q17 17 26 16L21 23"
      />
    {/if}
  </svg></span
>

<style>
  span {
    width: 40px;
    height: 40px;
    flex: none;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: #e3eed1;
  }
  .trees {
    background: #dceee2;
  }
  .flowers {
    background: #f9e3ce;
  }
  :global([data-theme='dark']) span {
    background: #303d38;
  }
  :global([data-theme='dark']) .trees {
    background: #203d40;
  }
  :global([data-theme='dark']) .flowers {
    background: #433239;
  }
  :global([data-theme='dark']) svg {
    filter: brightness(1.48) saturate(0.86);
  }
</style>
