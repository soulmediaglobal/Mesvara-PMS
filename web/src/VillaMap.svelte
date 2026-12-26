<!-- Peta gelembung semua villa. Besar gelembung mengikuti pendapatan atau malam terisi di periode yang dipilih. -->
<script>
  import { DISTRICTS, SHAPE, VILLAGES, flat } from './mapDiy.js';
  import { rupiah } from './shared.js';

  // villas: { id, name, color, gross, brief, filled, stay, starts }. starts hanya diisi kalau villanya belum beroperasi.
  // places: dari /api/peta, null selama masih dimuat.
  let { villas, places, failed, period, chosen, pick } = $props();

  let mode = $state('gross');
  let width = $state(1100);
  const HIGH = 280;

  let spots = $derived.by(() => {
    const at = new Map((places ?? []).map((p) => [p.id, p]));
    return villas.map((v) => {
      const p = at.get(v.id);
      const guess = p && !p.point ? VILLAGES[p.wilayah] : null;
      return { ...v, linked: !!p, guess: !!guess, at: p?.point ? flat(p.point.lat, p.point.lng) : guess };
    });
  });
  let shown = $derived(spots.filter((v) => v.at));
  let notes = $derived([
    ['Titik perkiraan di tengah desa, link Maps belum terbaca', spots.filter((v) => v.guess)],
    ['Link Maps belum terbaca', spots.filter((v) => v.linked && !v.at)],
    ['Belum ada link Maps', spots.filter((v) => !v.linked)],
  ].filter(([, list]) => list.length));

  // Peta selalu memuat semua titik, dan tidak lebih dekat dari sekitar 13 km supaya nama kecamatannya tetap terbaca.
  let view = $derived.by(() => {
    if (!shown.length) return null;
    const [xs, ys] = [0, 1].map((n) => shown.map((v) => v.at[n]));
    const [x1, x2, y1, y2] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)];
    const side = width < 600 ? 70 : 130;
    const zoom = Math.min((width - side * 2) / Math.max(x2 - x1, 1), (HIGH - 116) / Math.max(y2 - y1, 1), width / 1200, 0.42);
    return { zoom, x: width / 2 - ((x1 + x2) / 2) * zoom, y: HIGH / 2 + 6 - ((y1 + y2) / 2) * zoom };
  });
  const hit = (a, b) => a[0] < b[2] && b[0] < a[2] && a[1] < b[3] && b[1] < a[3];
  let marks = $derived.by(() => {
    if (!view) return [];
    const size = (v) => (v.starts ? 0 : mode === 'gross' ? Math.max(0, v.gross) : v.filled);
    const most = Math.max(...shown.map(size));
    const full = width < 600 ? 38 : 50;
    const list = shown.map((v) => ({ ...v, x: view.x + v.at[0] * view.zoom, y: view.y + v.at[1] * view.zoom, r: size(v) > 0 ? Math.max(8, full * Math.sqrt(size(v) / most)) : 7, text: v.starts ? `Mulai ${v.starts}` : mode === 'gross' ? v.brief : `${v.filled}%` })).sort((a, b) => b.r - a.r);
    // Nama ditaruh di dalam gelembung kalau muat. Kalau tidak, di sisi yang belum terpakai.
    const taken = list.map((m) => [m.x - m.r, m.y - m.r, m.x + m.r, m.y + m.r]);
    taken.push([0, 0, 130, 40], [width - 232, 0, width, 50]);
    return list.map((m) => {
      const w = Math.max(m.name.length * 8.4, m.text.length * 7.4);
      if (w < m.r * 1.8) return { ...m, lx: m.x, ly: m.y - 3, anchor: 'middle', inside: true };
      const sides = [
        { lx: m.x + m.r + 8, ly: m.y - 2, anchor: 'start', box: [m.x + m.r + 6, m.y - 17, m.x + m.r + 10 + w, m.y + 19] },
        { lx: m.x - m.r - 8, ly: m.y - 2, anchor: 'end', box: [m.x - m.r - 10 - w, m.y - 17, m.x - m.r - 6, m.y + 19] },
        { lx: m.x, ly: m.y + m.r + 17, anchor: 'middle', box: [m.x - w / 2, m.y + m.r + 3, m.x + w / 2, m.y + m.r + 38] },
        { lx: m.x, ly: m.y - m.r - 23, anchor: 'middle', box: [m.x - w / 2, m.y - m.r - 38, m.x + w / 2, m.y - m.r - 2] },
      ];
      const inside = (b) => b[0] >= 2 && b[1] >= 0 && b[2] <= width - 2 && b[3] <= HIGH;
      const best = sides.find((s) => inside(s.box) && !taken.some((t) => hit(s.box, t))) ?? sides.find((s) => inside(s.box)) ?? sides[0];
      taken.push(best.box);
      return { ...m, ...best };
    });
  });
  // Nama kecamatan hanya muncul di tempat yang kosong.
  let names = $derived.by(() => {
    if (!view || view.zoom < 0.2) return [];
    const taken = [[0, 0, 134, 48], [width - 240, 0, width, 54], ...marks.flatMap((m) => [[m.x - m.r - 3, m.y - m.r - 3, m.x + m.r + 3, m.y + m.r + 3], ...(m.box ? [m.box] : [])])];
    return DISTRICTS.flatMap(([name, a, b]) => {
      const [x, y] = [view.x + a * view.zoom, view.y + b * view.zoom];
      const box = [x - name.length * 3.8, y - 12, x + name.length * 3.8, y + 5];
      if (box[0] < 4 || box[2] > width - 4 || box[1] < 2 || box[3] > HIGH - 4 || taken.some((t) => hit(box, t))) return [];
      taken.push(box);
      return [{ name, x, y }];
    });
  });
  const detail = (m) => (m.starts ? `${m.name}: mulai beroperasi ${m.starts}` : `${m.name}: pendapatan ${rupiah.format(m.gross)}, terisi ${m.filled}% (${m.stay.nights} dari ${m.stay.available} malam)`);
</script>

<div class="map" bind:clientWidth={width}>
  <div class="top"><h2>Lokasi villa</h2>
    <div class="mode" role="group" aria-label="Besar gelembung">{#each [['gross', 'Pendapatan'], ['filled', 'Malam terisi']] as [key, name] (key)}<button type="button" class={mode === key ? 'on' : ''} aria-pressed={mode === key} onclick={() => (mode = key)}>{name}</button>{/each}</div></div>
  {#if view}
    <svg {width} height={HIGH} role="group" aria-label="Peta lokasi villa, {period}">
      <path class="land" d={SHAPE} transform="translate({view.x} {view.y}) scale({view.zoom})" />
      {#each names as n (n.name)}<text class="area" x={n.x} y={n.y} text-anchor="middle">{n.name}</text>{/each}
      {#snippet mark(m)}
        <title>{detail(m)}</title>
        <circle cx={m.x} cy={m.y} r={m.r} fill={m.color} stroke={m.color} class={[(m.starts || m.guess) && 'dash', m.starts && 'open']} />
        <text x={m.lx} y={m.ly} text-anchor={m.anchor} class="name">{m.name}</text><text x={m.lx} y={m.ly + 16} text-anchor={m.anchor} class={m.inside ? 'name thin' : ''}>{m.text}</text>
      {/snippet}
      {#each marks as m (m.id)}
        {#if m.starts}<g>{@render mark(m)}</g>
        {:else}<g class={['tap', chosen && chosen !== m.id && 'dim']} role="button" tabindex="0" aria-pressed={chosen === m.id} aria-label={detail(m)} onclick={() => pick(m.id)} onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); pick(m.id); } }}>{@render mark(m)}</g>{/if}
      {/each}
    </svg>
  {:else}<p class="wait">{failed ? 'Peta belum bisa dimuat. Muat ulang halaman untuk mencoba lagi.' : places ? 'Belum ada villa dengan link Maps yang terbaca.' : 'Memuat lokasi villa...'}</p>{/if}
</div>
{#if places && notes.length}<p class="note">{#each notes as [text, list] (text)}<span>{text}: {list.map((v) => v.name).join(', ')}.</span>{/each}</p>{/if}

<style>
  .map { position: relative; min-height: 280px; overflow: hidden; }
  .top { position: absolute; z-index: 1; inset: 0 0 auto; display: flex; align-items: flex-start; justify-content: space-between; padding: 14px 16px 0 18px; pointer-events: none; }
  .top h2 { margin: 0; font-size: 17px; }
  .mode { display: flex; padding: 3px; pointer-events: auto; background: #11181a; border: 1px solid #3b4240; border-radius: 9px; }
  .mode button { min-height: 30px; padding: 0 11px; font-size: 13px; font-weight: 600; color: #c5c0b4; border-radius: 6px; }
  .mode .on { color: #211a0b; background: #cfa953; }
  svg { display: block; }
  .land { fill: #1d282b; stroke: #11181a; stroke-width: 1.6; stroke-linejoin: round; vector-effect: non-scaling-stroke; }
  text { font-family: inherit; font-size: 13px; fill: #d4cfc3; }
  .area { font-size: 12px; fill: #8b9594; }
  .name { font-size: 14px; font-weight: 600; fill: #f6f0e5; }
  .thin { font-size: 13px; font-weight: 400; }
  text:not(.area) { paint-order: stroke; stroke: #11181a; stroke-width: 3px; stroke-opacity: 0.55; stroke-linejoin: round; }
  circle { fill-opacity: 0.42; stroke-width: 2; }
  .dash { stroke-dasharray: 4 3; }
  .open { fill-opacity: 0.1; }
  .tap { cursor: pointer; outline: none; }
  .tap:hover circle { fill-opacity: 0.6; }
  .tap:focus-visible circle { stroke: #f6f0e5; stroke-width: 3; }
  .dim { opacity: 0.4; }
  .wait { display: grid; place-items: center; min-height: 280px; margin: 0; padding: 0 18px; color: #b5b0a4; }
  .note { display: flex; flex-wrap: wrap; gap: 2px 18px; margin: 0; padding: 9px 18px; font-size: 13px; color: #b5b0a4; border-top: 1px solid #262e2e; }
</style>
