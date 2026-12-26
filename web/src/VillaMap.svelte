<!-- Peta gelembung semua villa. Besar gelembung mengikuti pendapatan atau malam terisi di periode yang dipilih. -->
<script>
  import { DISTRICTS, SHAPE, flat, villageAt } from './mapDiy.js';
  import { untrack } from 'svelte';
  import { rupiah } from './shared.js';

  // villas: { id, name, color, gross, brief, filled, stay, starts }. starts hanya diisi kalau villanya belum beroperasi.
  // places: dari /api/peta, null selama masih dimuat.
  let { villas, places, failed, period, chosen, pick } = $props();

  let mode = $state('gross');
  let width = $state(1100);
  const HIGH = 280;
  let real = $state(false); // peta jalan sudah tampil. Sebelum itu, atau kalau gagal, latarnya gambar kecamatan.
  let streets = $state.raw(null);
  let box = $state(null);
  const CLOSEST = $derived(real ? 18 : 2); // piksel per satuan peta. 2 sekitar 5,5 meter per piksel, 18 sekitar 0,6 meter
  let cam = $state.raw(null); // { zoom, x, y } setelah digeser atau di-zoom. null berarti semua villa kelihatan.

  let spots = $derived.by(() => {
    const at = new Map((places ?? []).map((p) => [p.id, p]));
    return villas.map((v) => {
      const p = at.get(v.id);
      const guess = p && !p.point ? villageAt(p.wilayah) : null;
      return { ...v, linked: !!p, link: p?.link, guess: !!guess, at: p?.point ? flat(p.point.lat, p.point.lng) : guess };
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
  let eye = $derived(cam ?? view);
  let picked = $derived(shown.find((v) => v.id === chosen && v.link));
  // Batas geser: wilayah DIY ditambah semua villa, supaya peta tidak hilang dari layar.
  let edge = $derived([0, 1].map((n) => [Math.min([0, 200][n], ...shown.map((v) => v.at[n])), Math.max([8600, 7200][n], ...shown.map((v) => v.at[n]))]));
  let far = $derived(view ? Math.min(view.zoom, width / (edge[0][1] - edge[0][0]), HIGH / (edge[1][1] - edge[1][0])) : 0);
  const keep = (n, [low, high]) => Math.max(low, Math.min(high, n));

  // Ganti jarak pandang tanpa memindahkan titik (px, py), lalu geser sejauh (dx, dy).
  function look(times, px = width / 2, py = HIGH / 2, dx = 0, dy = 0) {
    const zoom = keep(eye.zoom * times, [far, CLOSEST]);
    const real = zoom / eye.zoom;
    const [x, y] = [px - (px - eye.x) * real + dx, py - (py - eye.y) * real + dy];
    const [cx, cy] = [keep((width / 2 - x) / zoom, edge[0]), keep((HIGH / 2 - y) / zoom, edge[1])];
    cam = { zoom, x: width / 2 - cx * zoom, y: HIGH / 2 - cy * zoom };
  }
  $effect(() => {
    void width; // ukuran layar berubah, kembali ke tampilan awal
    cam = null;
  });

  // Tombol mengarah ke villa yang dipilih, atau ke tengah peta.
  const press = (times) => (picked ? look(times, eye.x + picked.at[0] * eye.zoom, eye.y + picked.at[1] * eye.zoom) : look(times));

  // Peta jalan dimuat sekali, begitu ada titik villa yang bisa ditampilkan.
  $effect(() => {
    if (!box) return;
    let gone = false;
    let made = null;
    import('./streetMap.js').then((m) => {
      if (gone) return;
      const drop = () => { real = false; streets = null; };
      made = m.streets(box, untrack(() => eye), untrack(() => width), HIGH, { ready: () => (real = true), failed: drop });
      streets = made;
    }).catch(() => {}); // tanpa internet atau tanpa WebGL, gambar kecamatan tetap dipakai
    return () => {
      gone = true;
      made?.stop();
      real = false;
      streets = null;
    };
  });
  $effect(() => { void width; streets?.resize(); });
  $effect(() => { if (eye) streets?.follow(eye, width, HIGH); });

  function wheel(e) {
    if (!e.ctrlKey && !e.metaKey) return; // scroll biasa tetap menggulir halaman
    e.preventDefault();
    const box = e.currentTarget.getBoundingClientRect();
    const step = keep(e.deltaMode ? e.deltaY * 16 : e.deltaY, [-60, 60]);
    look(Math.exp(-step * 0.01), e.clientX - box.left, e.clientY - box.top);
  }
  // Satu jari atau mouse menggeser, dua jari mencubit.
  const touches = new Map();
  let moved = $state(false);
  let first = null;
  function down(e) {
    if (e.button) return;
    if (!touches.size) moved = false;
    touches.set(e.pointerId, [e.clientX, e.clientY]);
    first = [e.clientX, e.clientY];
  }
  function drag(e) {
    const old = touches.get(e.pointerId);
    if (!old) return;
    if (!moved && touches.size < 2 && Math.hypot(e.clientX - first[0], e.clientY - first[1]) < 5) return;
    moved = true;
    e.currentTarget.setPointerCapture(e.pointerId);
    const spot = [e.clientX, e.clientY];
    const other = [...touches].find(([id]) => id !== e.pointerId)?.[1];
    touches.set(e.pointerId, spot);
    if (!other) return look(1, 0, 0, spot[0] - old[0], spot[1] - old[1]);
    const box = e.currentTarget.getBoundingClientRect();
    const apart = (p) => Math.max(20, Math.hypot(p[0] - other[0], p[1] - other[1]));
    look(apart(spot) / apart(old), (old[0] + other[0]) / 2 - box.left, (old[1] + other[1]) / 2 - box.top, (spot[0] - old[0]) / 2, (spot[1] - old[1]) / 2);
  }
  const up = (e) => touches.delete(e.pointerId);
  const tap = (id) => moved || pick(id);

  const hit = (a, b) => a[0] < b[2] && b[0] < a[2] && a[1] < b[3] && b[1] < a[3];
  // Tempat judul, tombol, dan link, supaya tidak tertimpa nama.
  let corners = $derived([[0, 0, 134, 46], [width - 236, 0, width, 52], [width - (cam ? 250 : 96), HIGH - 64, width, HIGH], ...(picked ? [width < 600 ? [width - 180, HIGH - 106, width, HIGH - 56] : [0, HIGH - 64, 190, HIGH]] : [])]);
  let marks = $derived.by(() => {
    if (!view) return [];
    const size = (v) => (v.starts ? 0 : mode === 'gross' ? Math.max(0, v.gross) : v.filled);
    const most = Math.max(...shown.map(size));
    const full = width < 600 ? 38 : 50;
    const list = shown.map((v) => ({ ...v, x: eye.x + v.at[0] * eye.zoom, y: eye.y + v.at[1] * eye.zoom, r: size(v) > 0 ? Math.max(8, full * Math.sqrt(size(v) / most)) : 7, text: v.starts ? `Mulai ${v.starts}` : mode === 'gross' ? v.brief : `${v.filled}%` })).sort((a, b) => b.r - a.r);
    // Nama ditaruh di dalam gelembung kalau muat. Kalau tidak, di sisi yang belum terpakai.
    const taken = list.map((m) => [m.x - m.r, m.y - m.r, m.x + m.r, m.y + m.r]);
    taken.push(...corners);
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
      const best = sides.find((s) => inside(s.box) && !taken.some((t) => hit(s.box, t))) ?? null;
      // Tidak ada tempat kosong: namanya disembunyikan, muncul lagi setelah di-zoom. Yang dipilih selalu tampil.
      if (!best && m.id !== chosen) return m;
      const side = best ?? sides[0];
      taken.push(side.box);
      return { ...m, ...side };
    });
  });
  // Nama kecamatan hanya muncul di tempat yang kosong.
  let names = $derived.by(() => {
    if (!eye || eye.zoom < 0.2) return [];
    const taken = [...corners, ...marks.flatMap((m) => [[m.x - m.r - 3, m.y - m.r - 3, m.x + m.r + 3, m.y + m.r + 3], ...(m.box ? [m.box] : [])])];
    return DISTRICTS.flatMap(([name, a, b]) => {
      const [x, y] = [eye.x + a * eye.zoom, eye.y + b * eye.zoom];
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
    <div class="streets" class:real bind:this={box} aria-hidden="true"></div>
    <svg {width} height={HIGH} role="group" aria-label="Peta lokasi villa, {period}" class={[cam && 'free']} onwheel={wheel} onpointerdown={down} onpointermove={drag} onpointerup={up} onpointercancel={up} onpointerleave={(e) => e.buttons || up(e)}>
      {#if !real}<path class="land" d={SHAPE} transform="translate({eye.x} {eye.y}) scale({eye.zoom})" />{/if}
      {#if !real}{#each names as n (n.name)}<text class="area" x={n.x} y={n.y} text-anchor="middle">{n.name}</text>{/each}{/if}
      {#snippet mark(m)}
        <title>{detail(m)}</title>
        <circle cx={m.x} cy={m.y} r={m.r} fill={m.color} stroke={m.color} class={[(m.starts || m.guess) && 'dash', m.starts && 'open']} />
        {#if m.anchor}<text x={m.lx} y={m.ly} text-anchor={m.anchor} class="name">{m.name}</text><text x={m.lx} y={m.ly + 16} text-anchor={m.anchor} class={m.inside ? 'name thin' : ''}>{m.text}</text>{/if}
      {/snippet}
      {#each marks as m (m.id)}
        {#if m.starts}<g>{@render mark(m)}</g>
        {:else}<g class={['tap', chosen && chosen !== m.id && 'dim']} role="button" tabindex="0" aria-pressed={chosen === m.id} aria-label={detail(m)} onclick={() => tap(m.id)} onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); pick(m.id); } }}>{@render mark(m)}</g>{/if}
      {/each}
    </svg>
    {#if real}<p class="credit"><a href="https://openfreemap.org" target="_blank" rel="noopener noreferrer">OpenFreeMap</a> <a href="https://www.openmaptiles.org/" target="_blank" rel="noopener noreferrer">© OpenMapTiles</a> Data dari <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener noreferrer">OpenStreetMap</a></p>{/if}
    {#if picked}<a class="maps" href={picked.link} target="_blank" rel="noopener noreferrer" aria-label="Buka {picked.name} di Google Maps">Buka di Google Maps</a>{/if}
    <div class="lens">
      {#if cam}<button type="button" onclick={() => (cam = null)}>Tampilkan semua</button>{/if}
      <button type="button" class="sign" aria-label="Perkecil peta" title="Perkecil" disabled={eye.zoom <= far * 1.001} onclick={() => press(1 / 1.6)}>−</button><button type="button" class="sign" aria-label="Perbesar peta" title="Perbesar (Cmd + scroll)" disabled={eye.zoom >= CLOSEST * 0.999} onclick={() => press(1.6)}>+</button>
    </div>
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
  .streets { position: absolute; inset: 0 0 auto; height: 280px; opacity: 0; transition: opacity 0.3s; }
  .real { opacity: 1; }
  .credit { position: absolute; left: 0; bottom: 0; margin: 0; padding: 1px 8px 2px; font-size: 11px; color: #aaa599; background: rgb(17 24 26 / 0.7); }
  .credit a { color: inherit; text-decoration: none; }
  .credit a:hover { text-decoration: underline; }
  svg { position: relative; display: block; cursor: grab; touch-action: pan-y; user-select: none; -webkit-user-select: none; }
  svg:active { cursor: grabbing; }
  @media (prefers-reduced-motion: reduce) { .streets { transition: none; } }
  .free { touch-action: none; }
  .lens, .maps { position: absolute; bottom: 24px; }
  .lens { right: 16px; display: flex; gap: 6px; }
  .lens button, .maps { display: grid; place-items: center; height: 36px; padding: 0 12px; font-size: 13px; font-weight: 600; color: #ebcd88; background: #11181a; border: 1px solid #766b4c; border-radius: 8px; }
  .lens .sign { width: 36px; padding: 0; font-size: 20px; line-height: 1; }
  .lens button:hover:enabled, .maps:hover { background: #2c2614; }
  .lens button:disabled { color: #6b6757; border-color: #3b4240; }
  .maps { left: 16px; text-decoration: none; }
  @media (max-width: 600px) { .maps { right: 16px; bottom: 66px; left: auto; } }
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
