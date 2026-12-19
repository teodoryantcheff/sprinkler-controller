<script lang="ts">
  import { live, session } from './api.svelte'
  import { t } from './i18n.svelte'
  import Icon from './Icon.svelte'

  let {
    title,
    home = false,
    date = '',
    progress = 0,
    value = '',
    caption = '',
    back = false,
  }: {
    title: string
    home?: boolean
    date?: string
    progress?: number
    value?: string
    caption?: string
    back?: boolean
  } = $props()

  const grove = [
    [11, 160, 73],
    [27, 166, 50],
    [321, 164, 45],
    [339, 154, 77],
    [355, 161, 57],
    [266, 177, 28],
    [274, 178, 35],
    [96, 204, 41],
    [106, 205, 26],
    // The outer trees are visible in the wider desktop landscape.
    [-129, 158, 66],
    [-110, 150, 88],
    [-98, 152, 49],
    [-47, 166, 42],
    [-36, 167, 57],
    [409, 152, 56],
    [423, 157, 41],
    [475, 145, 85],
    [492, 149, 63],
    [504, 151, 42],
  ]
  const ridge = [
    [22, 111, 42],
    [34, 106, 32],
    [85, 109, 26],
    [300, 100, 37],
    [313, 99, 48],
    [327, 101, 32],
    [361, 103, 43],
  ]
</script>

<header class:home>
  <svg class="scape" aria-hidden="true" viewBox={home ? '0 0 374 309' : '0 0 374 120'}>
    <defs>
      <linearGradient id="sky" x2="0" y2="1"
        ><stop stop-color="var(--sky)" /><stop offset=".54" stop-color="var(--mid)" /><stop
          offset="1"
          stop-color="var(--low)"
        /></linearGradient
      >
      <radialGradient id="glow"
        ><stop stop-color="#ffce88" /><stop offset="1" stop-color="#ffce88" stop-opacity="0" /></radialGradient
      >
      <linearGradient id="sun" x2="0" y2="1"
        ><stop stop-color="var(--disc)" /><stop offset=".66" stop-color="var(--disc-end)" /><stop
          offset="1"
          stop-color="var(--low)"
        /></linearGradient
      >
      <path id="cypress" d="M0-80Q-6-75-7-28Q-7-7 0-7Q13-6 0-80" />
    </defs>
    <rect x={home ? -160 : 0} width={home ? 694 : 374} height={home ? 230 : 115} fill="url(#sky)" />
    <g class="stars">
      {#each Array(48).keys() as i (i)}
        <circle
          cx={home ? ((i * 137) % 694) - 160 : (i * 137) % 374}
          cy={(i * 41) % (home ? 118 : 73)}
          r={0.4 + (i % 3) * 0.25}
          fill="#ffefdc"
          opacity=".58"
        />
      {/each}
    </g>
    {#if home}
      <circle cx="187" cy="147" r="126" fill="url(#glow)" opacity=".72" />
      <circle cx="187" cy="147" r="84" fill="url(#sun)" />
      <path d="M10 103q12-6 30-4q14-14 31-4l11 1 19 7M277 94q5-5 24-5q13-12 30-3l29 8" fill="#fff9df" opacity=".42" />
      <path
        d="M53 80q5-1 10 4q2-6 8-7m4-8q3-1 7 3q2-4 6-4m199 53q5-1 8 3q1-4 6-5"
        fill="none"
        stroke="var(--far)"
        stroke-width="1.5"
        stroke-linecap="round"
      />
      <path d="M116 170A75 75 0 1 1 258 170" fill="none" stroke="var(--arc)" stroke-width="5" stroke-linecap="round" />
      {#if progress > 0}
        <path
          d="M116 170A75 75 0 1 1 258 170"
          pathLength="100"
          stroke-dasharray="{progress} 101"
          fill="none"
          stroke="var(--accent)"
          stroke-width="5"
          stroke-linecap="round"
        />
      {/if}
      <path
        fill="var(--mount)"
        d="M-160 116Q-88 84 0 138Q41 110 67 138L145 185 214 197 285 157 343 129 374 114Q448 81 534 118V310H-160Z"
      />
      <path
        fill="var(--far)"
        d="M-160 132Q-95 165 0 149Q49 136 101 165T208 188Q259 182 298 158T374 141Q455 155 534 109V310H-160"
      />
      <path
        fill="var(--tree)"
        d="M-160 127Q-73 136 0 170Q65 139 142 184T305 174Q332 153 374 160Q440 172 534 137V310H-160"
      />
      <path fill="var(--field)" d="M-160 158Q-49 140 0 179Q93 190 185 187Q323 150 374 181Q451 192 534 147V310H-160" />
      <path fill="var(--sunlit)" d="M-160 175Q-58 191 0 170Q101 159 210 201L-160 232Z" />
      <path fill="var(--near)" d="M-160 169Q-78 195 0 186Q73 164 160 194T374 167Q466 134 534 163V310H-160Z" />
      <path fill="var(--path)" d="M210 186Q262 195 198 206T166 249H127Q98 218 188 204T210 186Z" />
    {:else}
      <circle cx="251" cy="82" r="52" fill="url(#glow)" opacity=".78" /><circle
        cx="251"
        cy="82"
        r="24"
        fill="var(--small-sun)"
      />
      <path
        d="M181 59q5-2 9 2q2-5 7-5m6-10q4-1 7 3q2-4 5-4"
        stroke="var(--text)"
        stroke-linecap="round"
        fill="none"
        stroke-width="1.45"
      />
      <path fill="var(--mount)" d="M0 83Q46 56 93 79L179 94 225 83 263 89 344 62 374 59V166H0Z" />
      <path fill="var(--far)" d="M0 71Q38 72 76 90T216 96Q279 75 318 84T374 65V166H0" />
      <path fill="var(--tree)" d="M0 87Q71 77 163 99T374 71V166H0" />
      <path fill="var(--field)" d="M0 84Q66 95 161 100T374 81V166H0" />
      <path fill="var(--near)" d="M0 91Q78 82 202 118Q318 90 374 86V166H0" />
      <path fill="var(--path)" d="M234 97Q275 103 209 110T192 125H163Q144 113 201 108T234 97" />
    {/if}
    {#each home ? grove : ridge as [x, y, h], i (x)}
      <use
        href="#cypress"
        transform="translate({x} {y}) scale({h / 80})"
        fill={i % 2 ? 'var(--shade)' : 'var(--deep)'}
      />
    {/each}
    {#if home}
      <path fill="var(--shade)" d="M-160 157Q-72 161 0 179Q77 191 150 232Q291 183 374 177Q432 168 534 176V310H-160Z" />
      <path
        fill="var(--deep)"
        d="M-160 134q24-2 33 32q34-30 52 16q17-12 37 2Q-22 146 0 157Q16 158 24 182Q48 162 62 201Q96 191 109 219Q140 198 183 239Q229 203 259 217Q287 187 310 197Q333 169 348 185Q357 155 374 161q25-9 37 14q23-19 42 5q20-39 49-20q8-30 32-27V310H-160Z"
      />
    {:else}
      <path
        fill="var(--deep)"
        d="M0 97Q20 88 38 107Q74 91 121 118Q202 135 257 113Q315 90 332 102Q353 82 374 85V120H0Z"
      />
    {/if}
    {#each Array(home ? 144 : 48).keys() as i (i)}
      {@const x = home ? ((i * 137) % 623) - 124 : (i * 137) % 374}
      {@const y = home
        ? 187 + ((i * i * 7) % 37) + Math.max(0, Math.sin(x / 119)) * 40
        : 103 + ((i * 11) % 13) + Math.sin(x / 119) * 16}
      {#if home}<path d="M{x} {y}l{(i % 5) - 2} 15" stroke="var(--near)" />{/if}
      <circle cx={x} cy={y} r={1 + (i % 3) * (home ? 0.61 : 0.38)} fill={['#f5c376', '#fce6b8', '#ec855f'][i % 3]} />
    {/each}
  </svg>
  <div class="row heading">
    {#if back}<a href="#/programs" aria-label={t('back')}><Icon name="back" /></a>{/if}
    {#if home}<Icon name="leaf" size={26} />{/if}
    <h1 class="grow ellipsis" {title}>
      <span>{title}</span>{#if home}<span class="date">{date}</span>{/if}
    </h1>
    {#if live.connected}<span class="live">{t('live')}</span>{:else if session.loggedIn}<span class="offline"
        ><Icon name="wifioff" size={16} />{t('offline')}</span
      >{/if}
  </div>
  {#if home}
    <div class="dial tnum">
      {#if value}<strong class:long={value.length > 5}>{value}</strong>{:else}<Icon name="leaf" size={36} />{/if}
      <span>{caption}</span>
    </div>
  {/if}
</header>

<style>
  header {
    --sky: #bde6de;
    --mid: #e9edcd;
    --low: #fff1c8;
    --mount: #b9c697;
    --far: #94b28b;
    --tree: #6d9667;
    --field: #b8cc68;
    --sunlit: #eada88;
    --near: #719648;
    --shade: #3f7951;
    --deep: #245843;
    --path: #f4df9a;
    --disc: #fffae5;
    --disc-end: #fff9de;
    --arc: #e1dfbd;
    --small-sun: #fffad9;
    position: relative;
    margin: 0 calc(-1 * var(--gutter)) 0;
    isolation: isolate;
    aspect-ratio: 374/120;
    container-type: inline-size;
  }
  :global([data-theme='dark']) header {
    --sky: #101932;
    --mid: #403c5a;
    --low: #db886f;
    --mount: #715673;
    --far: #534766;
    --tree: #30435f;
    --field: #46746f;
    --sunlit: #5b8173;
    --near: #234d50;
    --shade: #162f3d;
    --deep: #121927;
    --path: #eaa872;
    --disc: #1b243e;
    --disc-end: #433147;
    --arc: #674d58;
    --small-sun: #ffcf94;
  }
  :global([data-theme='dark']) header.home {
    --mid: #815c75;
    --low: #ffac6f;
  }
  .stars {
    display: none;
  }
  :global([data-theme='dark']) .stars {
    display: block;
  }
  header.home {
    aspect-ratio: 374/234;
    z-index: 0;
  }
  .scape {
    position: absolute;
    width: 100%;
    top: 0;
    left: 0;
    z-index: -1;
    pointer-events: none;
  }
  .home .scape {
    clip-path: ellipse(100% 100% at 50% 0);
  }
  .heading {
    padding: 5.5% 5.5% 0;
    gap: 7px;
  }
  .heading a {
    color: inherit;
    padding: 5px;
  }
  .home h1 {
    font-size: clamp(1.2rem, 6.15cqw, 1.65rem);
  }
  .live,
  .offline {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--good);
    font-weight: 620;
    font-size: 0.81rem;
  }
  .live::before {
    content: '';
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: currentColor;
    box-shadow: 0 0 0 4px color-mix(in srgb, currentColor 14%, transparent);
  }

  .offline {
    color: var(--warn);
    background: var(--warn-soft);
    border-radius: 16px;
    padding: 4px 8px;
  }
  .dial {
    position: absolute;
    top: 58%;
    left: 50%;
    transform: translate(-50%, -50%);
    display: grid;
    justify-items: center;
    gap: 4px;
    line-height: 1.15;
    font-size: clamp(0.72rem, 3.55cqw, 1rem);
    text-align: center;
    max-width: 37%;
    white-space: nowrap;
  }
  .dial strong {
    font-size: 12cqw;
    letter-spacing: -0.055em;
    font-weight: 670;
  }
  .dial .long {
    font-size: 9cqw;
  }

  .date {
    display: none;
  }
  @media (min-width: 820px) {
    :global(.login) header {
      border-radius: var(--radius) var(--radius) 0 0;
      overflow: hidden;
      margin: 0;
    }
    :global(main) header {
      margin: 0 0 18px;
      aspect-ratio: auto;
      height: 110px;
      overflow: hidden;
      border-radius: var(--radius);
      background: linear-gradient(105deg, var(--sky), var(--mid) 68%, var(--low));
    }
    :global(main) header:not(.home) .scape {
      inset: auto 0 0 auto;
      width: 450px;
      mask-image: linear-gradient(to right, transparent, black 44%);
    }
    :global(main) .heading {
      padding: 0 var(--gap);
      height: 100%;
      gap: 14px;
    }
    :global(main) header:not(.home) h1 {
      flex: 0 1 auto;
      max-width: calc(100% - 380px);
    }
    :global(main) header.home {
      aspect-ratio: auto;
      height: 265px;
      margin-bottom: 0;
      border-radius: var(--radius) var(--radius) 0 0;
    }
    /* Extend the hills beyond the phone viewBox while keeping the dial circular. */
    .home .scape {
      width: 430px;
      left: 50%;
      transform: translateX(-50%);
      overflow: visible;
      clip-path: none;
    }
    .date {
      display: block;
    }
    .home .heading {
      height: auto;
      padding-top: 20px;
      gap: 8px;
    }
    .home h1 {
      font-size: 1.05rem;
      letter-spacing: -0.02em;
    }
    .home h1 span:first-child,
    .home .heading > :global(.icon) {
      display: none;
    }
    .dial {
      top: 156px;
      font-size: 1rem;
    }
    .dial strong {
      font-size: 3.1rem;
    }
    .dial .long {
      font-size: 2.3rem;
    }
  }
</style>
