<!-- Dashboard semua villa. Makin ke atas makin global, makin ke bawah makin rinci, dan kata-kata paling bawah. Hanya dibaca. -->
<script>
  import { addMonths, shift } from './bookingStats.js';
  import { actionsOf, ahead, firstMonth, flowAll, flowIn, hasData, isWeekend, moneyOf, monthsOf, nightsAll, ranking, todayOf } from './overviewStats.js';
  import OpexFlow from './OpexFlow.svelte';
  import VillaMap from './VillaMap.svelte';
  import { api, day, problem, rupiah, today } from './shared.js';

  let { open } = $props();

  // Warna tujuan uang sama dengan Intisari, dan warna asal booking sama dengan tab Booking.
  const PARTS = [
    { key: 'ota', label: 'Dipotong OTA', color: '#cf6549' },
    { key: 'opex', label: 'OPEX', color: '#3a8fb7' },
    { key: 'owner', label: 'Pemilik', color: '#c2922e' },
    { key: 'management', label: 'Manajemen', color: '#8f7fd6' },
    { key: 'unshared', label: 'Belum dibagi', color: '#7b827f' },
  ];
  const SOURCES = { Langsung: '#cfa953', Airbnb: '#d9756b', 'Booking.com': '#5b7fd6', Agoda: '#5f9f97', Traveloka: '#8cc3ea', 'Tiket.com': '#9a86d8', 'Trip.com': '#d58ab5', Vilacation: '#93b765', Lainnya: '#9aa19d' };
  const GROSS = '#f0d99f';
  const PROFIT = '#8fc79a';
  // Warna menempel ke villanya, bukan ke urutannya, dan berbeda dari empat warna tujuan uang.
  const VILLA = ['#6fb3a2', '#d99a78', '#a9b765', '#c78bb0', '#8fa5cc'];
  const date = today();
  const now = `${date.slice(0, 7)}-01`;
  const end = addMonths(now, 1);

  let units = $state.raw([]);
  let all = $state.raw([]);
  let ready = $state(false);
  let places = $state.raw(null);
  let lost = $state(false); // peta gagal dimuat, bagian lain tetap jalan
  let error = $state('');
  let scope = $state('semua'); // semua, tahun, bulan
  let month = $state(now);
  let villa = $state(0); // 0 berarti semua villa
  let hover = $state(-1);
  let wide = $state(600);

  async function load() {
    error = '';
    const list = await api('GET', '/api/property');
    if (list.status !== 200) return (error = problem(list.status));
    const running = list.data.properties.filter((u) => u.operationalOn <= date);
    const parts = await Promise.all(running.map(async (u) => {
      const base = `/api/property/${u.id}`;
      const [detail, money] = await Promise.all([api('GET', base), api('GET', `${base}/arus-kas`)]);
      const bad = [detail, money].find((p) => p.status !== 200);
      if (bad) return { bad };
      // Server membatasi 1200 hari sekali ambil, jadi rentang yang panjang dibagi.
      const spans = [];
      for (let from = [u.operationalOn, money.data.cash.startedOn || u.operationalOn].sort()[0]; from <= shift(date, 31); from = shift(from, 1100)) spans.push([from, [shift(from, 1100), shift(date, 32)].sort()[0]]);
      const stays = await Promise.all(spans.map(([from, to]) => api('GET', `${base}/booking?dari=${from}&sampai=${to}`)));
      const failed = stays.find((p) => p.status !== 200);
      if (failed) return { bad: failed };
      return { ...u, property: detail.data.property, cash: money.data.cash, bookings: [...new Map(stays.flatMap((p) => p.data.bookings).map((b) => [b.id, b])).values()] };
    }));
    const bad = parts.find((p) => p.bad);
    if (bad) return (error = problem(bad.bad.status));
    units = list.data.properties;
    all = parts;
    ready = true;
    // Terpisah, karena link Maps yang pendek perlu dibuka dulu oleh server.
    const map = await api('GET', '/api/peta');
    lost = map.status !== 200;
    if (!lost) places = map.data.places;
  }
  load();

  const label = (m, options = { month: 'long', year: 'numeric' }) => new Date(`${m}T00:00:00Z`).toLocaleDateString('id-ID', { ...options, timeZone: 'UTC' });
  const short = new Intl.NumberFormat('id-ID', { notation: 'compact', maximumFractionDigits: 1 });
  const brief = (n) => (Math.abs(n) < 1e6 ? rupiah.format(n) : `${n < 0 ? '-' : ''}Rp ${short.format(Math.abs(n))}`);
  const pct = (part, whole) => (whole > 0 ? (Math.round((part / whole) * 1000) / 10).toLocaleString('id-ID') : '0');
  const share = (part, whole) => (whole > 0 ? Math.round((part / whole) * 100) : 0);

  let villas = $derived(villa ? all.filter((v) => v.id === villa) : all);
  let start = $derived(firstMonth(all, now));
  let year = $derived(month.slice(0, 4));
  // Periode berhenti di bulan ini, supaya bulan yang belum datang tidak dihitung sebagai malam kosong.
  let range = $derived(scope === 'semua' ? [start, end] : scope === 'tahun' ? [`${year}-01-01`, [`${Number(year) + 1}-01-01`, end].sort()[0]] : [month, addMonths(month, 1)]);
  let period = $derived(scope === 'semua' ? `${label(start, { month: 'short', year: 'numeric' })} sampai ${label(now, { month: 'short', year: 'numeric' })}` : scope === 'tahun' ? `Tahun ${year}` : label(month));
  let earlier = $derived(scope === 'semua' ? null : scope === 'tahun' ? [`${Number(year) - 1}-01-01`, `${year}-01-01`] : [addMonths(month, -1), month]);
  let before = $derived(scope === 'tahun' ? String(Number(year) - 1) : label(addMonths(month, -1), { month: 'short' }));
  let atStart = $derived(scope === 'tahun' ? year <= start.slice(0, 4) : month <= start);
  let atEnd = $derived(scope === 'tahun' ? year >= now.slice(0, 4) : month >= now);
  function move(n) {
    month = [start, [now, addMonths(month, scope === 'tahun' ? n * 12 : n)].sort()[0]].sort()[1];
    hover = -1;
  }
  function choose(next) {
    scope = next;
    hover = -1;
  }

  // Level 1
  let total = $derived(flowAll(villas, ...range));
  let last = $derived(earlier && flowAll(villas, ...earlier));
  let stay = $derived(nightsAll(villas, ...range));
  let lastStay = $derived(earlier && nightsAll(villas, ...earlier));
  let months = $derived(monthsOf(...range).map((m) => ({ first: m, ...flowAll(villas, m, addMonths(m, 1)) })));
  const rate = (s) => (s?.available ? s.nights / s.available : 0);
  const night = (s) => (s?.nights ? Math.round(s.gross / s.nights) : 0);
  let cards = $derived.by(() => {
    const step = (a, b, up = 1) => (!earlier || !(b > 0) ? null : { n: Math.round(((a - b) / b) * 100), up });
    const of = (n) => `${pct(n, total.gross)}% dari pendapatan`;
    return [
      { name: 'Pendapatan kotor', value: brief(total.gross), full: rupiah.format(total.gross), note: `Selama ${months.length} bulan`, step: step(total.gross, last?.gross) },
      { name: 'OPEX', value: brief(total.opex), full: rupiah.format(total.opex), note: of(total.opex), step: step(total.opex, last?.opex, -1) },
      { name: 'Hak pemilik', value: brief(total.owner), full: rupiah.format(total.owner), note: of(total.owner), step: step(total.owner, last?.owner) },
      { name: 'Hak manajemen', value: brief(total.management), full: rupiah.format(total.management), note: of(total.management), step: step(total.management, last?.management) },
      { name: 'Malam terisi', value: `${share(stay.nights, stay.available)}%`, note: `${stay.nights} dari ${stay.available} malam`, step: step(rate(stay), rate(lastStay)) },
      { name: 'Harga per malam', value: !stay.nights ? '-' : night(stay) < 1e6 ? brief(night(stay)) : `Rp ${(night(stay) / 1e6).toLocaleString('id-ID', { maximumFractionDigits: 2 })} jt`, full: rupiah.format(night(stay)), note: 'Rata-rata', step: step(night(stay), night(lastStay)) },
    ];
  });

  // Garis: per bulan, atau terkumpul per hari kalau yang dipilih satu bulan.
  let line = $derived.by(() => {
    if (scope !== 'bulan') return months.map((m) => ({ at: m.first, name: label(m.first), tick: label(m.first, { month: 'short' }), gross: m.gross, result: m.result }));
    const until = [shift(date, 1), range[1]].sort()[0];
    const out = [];
    for (let on = month; on < until; on = shift(on, 1)) {
      const f = flowAll(villas, month, shift(on, 1));
      out.push({ at: on, name: `Sampai ${day(on)}`, tick: String(Number(on.slice(8))), gross: f.gross, result: f.result });
    }
    return out;
  });
  const HIGH = 250;
  let axis = $derived.by(() => {
    const top = Math.max(1, ...line.map((p) => p.gross), ...line.map((p) => p.result));
    const least = Math.min(0, ...line.map((p) => p.result));
    const low = -least < top * 0.05 ? 0 : least; // minus yang sangat kecil tidak perlu ruang sendiri
    const raw = (top - low) / 4;
    const unit = 10 ** Math.floor(Math.log10(raw));
    const step = [1, 2, 2.5, 5, 10].map((n) => n * unit).find((n) => n >= raw);
    const from = Math.floor(low / step) * step;
    const to = Math.ceil(top / step) * step;
    const y = (n) => 10 + ((to - Math.max(from, n)) / (to - from)) * (HIGH - 40);
    const x = (i) => 52 + (line.length > 1 ? (i / (line.length - 1)) * (wide - 72) : (wide - 72) / 2);
    const path = (key) => line.map((p, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)} ${y(p[key]).toFixed(1)}`).join('');
    const every = Math.ceil(line.length / Math.max(3, Math.floor((wide - 72) / 44)));
    return { x, y, gross: path('gross'), result: path('result'), area: line.length > 1 ? `${path('gross')}L${x(line.length - 1).toFixed(1)} ${y(from)}L${x(0)} ${y(from)}Z` : '', every, ticks: Array.from({ length: Math.round((to - from) / step) + 1 }, (_, i) => from + i * step) };
  });
  let focus = $derived(line[hover] ?? null);

  function slices(items) {
    const whole = items.reduce((n, p) => n + p.amount, 0);
    let from = 0;
    return items.map((p) => {
      const size = Math.min(p.amount / whole, 0.9999);
      const at = (r, t) => `${(80 + r * Math.sin(t * 2 * Math.PI)).toFixed(2)} ${(80 - r * Math.cos(t * 2 * Math.PI)).toFixed(2)}`;
      const d = `M${at(74, from)}A74 74 0 ${size > 0.5 ? 1 : 0} 1 ${at(74, from + size)}L${at(43, from + size)}A43 43 0 ${size > 0.5 ? 1 : 0} 0 ${at(43, from)}Z`;
      from += size;
      return { ...p, d, percent: pct(p.amount, whole) };
    });
  }
  let split = $derived(slices(PARTS.map((p) => ({ name: p.label, color: p.color, amount: total[p.key] })).filter((p) => p.amount > 0)));
  let origin = $derived(slices(total.sources.map((s) => ({ ...s, color: SOURCES[s.name] ?? '#6f7773' }))));
  let bars = $derived(all.map((v) => ({ id: v.id, name: v.name, amount: flowIn(v, ...range).gross })).sort((a, b) => b.amount - a.amount));
  let widest = $derived(Math.max(1, ...bars.map((b) => b.amount)));
  let actions = $derived(actionsOf(villas, date));
  let pins = $derived(units.map((u) => {
    const n = all.findIndex((v) => v.id === u.id);
    if (n < 0) return { id: u.id, name: u.name, color: '#aaa599', gross: 0, filled: 0, starts: day(u.operationalOn) };
    const gross = flowIn(all[n], ...range).gross;
    const nights = nightsAll([all[n]], ...range);
    return { id: u.id, name: u.name, color: VILLA[n % VILLA.length], gross, brief: brief(gross), filled: share(nights.nights, nights.available), stay: nights };
  }));

  // Level 2
  let spenders = $derived.by(() => {
    const list = villas.map((v) => ({ id: v.id, name: v.name, color: VILLA[all.indexOf(v) % VILLA.length], categories: flowIn(v, ...range).categories.filter((c) => c.amount > 0) }));
    if (list.length <= 5) return list;
    const size = (v) => v.categories.reduce((n, c) => n + c.amount, 0);
    list.sort((a, b) => size(b) - size(a));
    const rest = new Map();
    for (const c of list.slice(5).flatMap((v) => v.categories)) rest.set(c.name, (rest.get(c.name) ?? 0) + c.amount);
    // Lima terbesar diberi warna ulang supaya tidak ada yang kembar.
    return [...list.slice(0, 5).map((v, i) => ({ ...v, color: VILLA[i] })), { id: 0, name: 'Villa lain', color: '#7b827f', categories: [...rest].map(([name, amount]) => ({ name, amount })) }];
  });
  let shownMonths = $derived(scope === 'bulan' ? monthsOf(`${year}-01-01`, [`${Number(year) + 1}-01-01`, end].sort()[0]) : months.map((m) => m.first));
  let stacks = $derived(shownMonths.map((m) => months.find((x) => x.first === m) ?? { first: m, ...flowAll(villas, m, addMonths(m, 1)) }));
  let tall = $derived(Math.max(1, ...stacks.map((m) => PARTS.reduce((n, p) => n + m[p.key], 0))));
  let cells = $derived(villas.map((v) => ({ id: v.id, name: v.name, months: shownMonths.map((m) => ({ first: m, ...nightsAll([v], m, addMonths(m, 1)) })) })));
  let until = $derived([date, shift(range[1], -1)].sort()[0]);
  let money = $derived(moneyOf(villas, until));
  let where = $derived([
    { label: 'Kas operasional', amount: money.ops, color: '#aaa088' },
    { label: 'Penampung bagi hasil', amount: money.share, color: '#e7dcc2' },
    { label: 'Tertahan di OTA', amount: money.ota, color: '#6b6757' },
  ]);
  let whose = $derived([
    { label: 'Hak manajemen', amount: money.management, color: PARTS[3].color },
    { label: 'Hak pemilik', amount: money.owner, color: PARTS[2].color },
    { label: 'Titipan', amount: money.funds, color: '#5f8f86' },
    { label: 'Saldo awal dan penyesuaian', amount: money.opening, color: '#747b79' },
  ].filter((p) => p.label !== 'Titipan' || p.amount));

  // Level 3 sampai 5
  let rows = $derived(ranking(villas, ...range));
  let guests = $derived(todayOf(villas, date));
  let days = $derived(villas.map((v) => ({ id: v.id, name: v.name, nights: ahead(v, date) })));
  let waiting = $derived(units.filter((u) => u.operationalOn > date));
  const STATE = ['Kosong', 'Terisi', 'Diblokir', 'Terisi sebagian'];
  const stateOf = (n) => (n.guest >= n.all ? 1 : n.guest ? 3 : n.blocked ? 2 : 0);

  // Ringkasan ditulis dari hitungan di atas, jadi selalu ikut periode dan villa yang dipilih.
  let story = $derived.by(() => {
    if (!total.gross && !total.opex) return [`Belum ada pendapatan atau OPEX di ${period}.`];
    const out = [`Dari pendapatan ${rupiah.format(total.gross)}, ${rupiah.format(total.ota)} dipotong OTA dan ${rupiah.format(total.opex)} dipakai OPEX. Sisanya ${rupiah.format(total.result)}, dibagi ke pemilik dan manajemen.`];
    const filled = months.filter((m) => m.gross > 0);
    if (filled.length > 2) {
      const best = filled.reduce((a, b) => (b.gross > a.gross ? b : a));
      const worst = filled.reduce((a, b) => (b.gross < a.gross ? b : a));
      out.push(`Bulan terbaik ${label(best.first)} dengan ${rupiah.format(best.gross)}, dan terendah ${label(worst.first)} dengan ${rupiah.format(worst.gross)}.`);
      const lost = filled.filter((m) => m.lost < -100000);
      if (lost.length) out.push(`Ada ${lost.length} bulan dengan villa yang rugi: ${lost.map((m) => label(m.first, { month: 'short', year: 'numeric' })).join(', ')}.`);
    }
    if (!villa && bars.filter((b) => b.amount > 0).length > 1) out.push(`${bars[0].name} menyumbang ${share(bars[0].amount, total.gross)}% pendapatan, terbesar dari ${bars.filter((b) => b.amount > 0).length} villa.`);
    const direct = total.sources.find((s) => s.name === 'Langsung')?.amount ?? 0;
    if (total.ota > 0) out.push(`Tamu langsung memberi ${share(direct, total.gross)}% pendapatan tanpa potongan. Sisanya lewat OTA, dengan potongan rata-rata ${pct(total.ota, total.gross - direct)}%.`);
    const heavy = rows.filter((r) => r.ratio !== null).sort((a, b) => b.ratio - a.ratio)[0];
    if (heavy) out.push(`OPEX paling berat di ${heavy.name}, ${share(heavy.flow.opex, heavy.flow.gross)}% dari pendapatannya.`);
    return out;
  });
  const go = (event, id) => {
    event.preventDefault();
    document.getElementById(id).scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
  };
</script>

{#snippet pie(items, title, value)}
  {#if items.length}
    <div class="pie">
      <svg viewBox="0 0 160 160" role="img" aria-label="{title}: {items.map((p) => `${p.name} ${p.percent}%`).join(', ')}">
        {#each items as p (p.name)}<path d={p.d} fill={p.color} stroke="#11181a" stroke-width="2"><title>{p.name}: {rupiah.format(p.amount)}</title></path>{/each}
        <text x="80" y="77" text-anchor="middle" class="cap">Total</text><text x="80" y="94" text-anchor="middle" class="sum">{value}</text>
      </svg>
      <ul>{#each items as p (p.name)}<li title={rupiah.format(p.amount)}><i style:background={p.color}></i><span>{p.name}</span><b>{p.percent}%</b></li>{/each}</ul>
    </div>
  {:else}<p class="soft blank">Belum ada data di periode ini.</p>{/if}
{/snippet}
{#snippet strip(title, items)}
  {@const whole = items.reduce((n, p) => n + Math.max(0, p.amount), 0)}
  <div class="strip"><p class="sub">{title}</p><div class="belt">{#each items as p (p.label)}{#if p.amount > 0}<span style:flex={p.amount / whole} style:background={p.color} title="{p.label}: {rupiah.format(p.amount)}"></span>{/if}{/each}</div>
    <ul>{#each items as p (p.label)}<li><i style:background={p.color}></i><span>{p.label}</span><b class={p.amount < 0 ? 'warn' : ''}>{rupiah.format(p.amount)}</b></li>{/each}</ul></div>
{/snippet}

<section class="cfg">
  <div class="bar"><h1>Dashboard</h1></div>

  {#if error}
    <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if ready && !all.length}
    <p class="notice">Belum ada villa yang beroperasi. Dashboard terisi setelah tanggal mulai operasional villa pertama tiba. <a href="/pendaftaran-property" onclick={(e) => open(e, '/pendaftaran-property')}>Buka Pendaftaran Property</a></p>
  {:else if ready}
    <div class="filter">
      <div class="pick" role="group" aria-label="Periode">{#each [['semua', 'Semua'], ['tahun', 'Tahun'], ['bulan', 'Bulan']] as [key, name] (key)}<button type="button" class={scope === key ? 'on' : ''} aria-pressed={scope === key} onclick={() => choose(key)}>{name}</button>{/each}</div>
      {#if scope === 'semua'}<b class="span">{period}</b>{:else}<div class="step"><button type="button" aria-label="Periode sebelumnya" disabled={atStart} onclick={() => move(-1)}>‹</button><b aria-live="polite">{period}</b><button type="button" aria-label="Periode berikutnya" disabled={atEnd} onclick={() => move(1)}>›</button></div>{/if}
      <select aria-label="Villa" bind:value={villa}><option value={0}>Semua villa ({all.length})</option>{#each all as v (v.id)}<option value={v.id}>{v.name}</option>{/each}</select>
      <a class={['jump', actions.length && 'busy']} href="#tindakan" onclick={(e) => go(e, 'tindakan')}>{actions.length ? `${actions.length} perlu tindakan` : 'Tidak ada tindakan'}</a>
    </div>

    <div class="cards">
      {#each cards as c (c.name)}<div class="card" title={c.full}><p>{c.name}</p><b>{c.value}</b>{#if c.step}<small class={c.step.n * c.step.up < 0 ? 'warn' : c.step.n ? 'good' : ''}>{c.step.n > 0 ? '▲' : c.step.n < 0 ? '▼' : ''} {Math.abs(c.step.n)}% dari {before}</small>{:else}<small>{c.note}</small>{/if}</div>{/each}
    </div>

    <div class="panel flush"><VillaMap villas={pins} {places} failed={lost} {period} chosen={villa} pick={(id) => (villa = villa === id ? 0 : id)} /></div>

    <div class="grid two-one">
      <div class="panel">
        <div class="head"><h2>Pendapatan dan laba{scope === 'bulan' ? ', terkumpul per hari' : ''}</h2><p class="key"><span><i style:background={GROSS}></i>Pendapatan</span><span><i style:background={PROFIT}></i>Laba sebelum dibagi</span></p></div>
        <p class="read">{#if focus}<b>{focus.name}</b> pendapatan {rupiah.format(focus.gross)}, laba {rupiah.format(focus.result)}{/if}</p>
        <div bind:clientWidth={wide}>
          <svg width={wide} height={HIGH} role="img" aria-label="Pendapatan dan laba {period}" onmouseleave={() => (hover = -1)}>
            {#each axis.ticks as t (t)}<line x1="52" x2={wide - 12} y1={axis.y(t)} y2={axis.y(t)} stroke={t === 0 ? '#4a5150' : '#232b2b'} /><text x="44" y={axis.y(t) + 4} text-anchor="end">{t ? short.format(t) : '0'}</text>{/each}
            <path d={axis.area} fill={GROSS} opacity="0.09" />
            <path d={axis.result} fill="none" stroke={PROFIT} stroke-width="2" stroke-linejoin="round" /><path d={axis.gross} fill="none" stroke={GROSS} stroke-width="2.2" stroke-linejoin="round" />
            {#each line as p, i (p.at)}
              {#if i % axis.every === 0}<text x={axis.x(i)} y={HIGH - 6} text-anchor="middle">{p.tick}{scope === 'semua' && p.at.endsWith('-01-01') ? ` ${p.at.slice(2, 4)}` : ''}</text>{/if}
              {#if i === hover || line.length < 3}<line x1={axis.x(i)} x2={axis.x(i)} y1="8" y2={HIGH - 28} stroke="#766b4c" stroke-dasharray="3 3" /><circle cx={axis.x(i)} cy={axis.y(p.gross)} r="4.5" fill={GROSS} stroke="#11181a" stroke-width="2" /><circle cx={axis.x(i)} cy={axis.y(p.result)} r="4.5" fill={PROFIT} stroke="#11181a" stroke-width="2" />{/if}
              <rect x={axis.x(i) - (wide - 72) / line.length / 2} y="0" width={(wide - 72) / line.length} height={HIGH} fill="transparent" role="presentation" onmouseenter={() => (hover = i)} />
            {/each}
          </svg>
        </div>
      </div>
      <div class="panel"><h2>Pendapatan terbagi ke mana</h2>{@render pie(split, 'Pembagian pendapatan', short.format(total.gross))}</div>
    </div>

    <div class="grid even">
      <div class="panel"><h2>Pendapatan per villa</h2>
        <div class="villas">{#each bars as b (b.id)}<button type="button" class={[villa && villa !== b.id && 'dim']} aria-pressed={villa === b.id} title={villa === b.id ? 'Tampilkan semua villa' : `Tampilkan hanya ${b.name}`} onclick={() => (villa = villa === b.id ? 0 : b.id)}><span>{b.name}</span><b>{brief(b.amount)}</b><i style:width="{(b.amount / widest) * 100}%"></i></button>{/each}</div>
      </div>
      <div class="panel"><h2>Asal pendapatan</h2>{@render pie(origin, 'Asal pendapatan', short.format(total.gross))}</div>
    </div>

    <h2 class="level">Lebih rinci</h2>
      <div class="panel">
        <div class="head"><h3>Pembagian tiap bulan{scope === 'bulan' ? ` di ${year}` : ''}</h3><p class="key">{#each PARTS.filter((p) => stacks.some((m) => m[p.key] > 0)) as p (p.key)}<span><i style:background={p.color}></i>{p.label}</span>{/each}</p></div>
        <div class="scroll"><div class="months" role="group" aria-label="Pilih bulan" style:min-width="{stacks.length * 24}px">
          {#each stacks as m (m.first)}<button type="button" class={[scope === 'bulan' && m.first === month && 'on']} title="{label(m.first)}: pendapatan {rupiah.format(m.gross)}, OTA {rupiah.format(m.ota)}, OPEX {rupiah.format(m.opex)}, pemilik {rupiah.format(m.owner)}, manajemen {rupiah.format(m.management)}" aria-label="Lihat {label(m.first)}" onclick={() => { month = m.first; choose('bulan'); }}>
            <span class="stack">{#each [...PARTS].reverse() as p (p.key)}{#if m[p.key] > 0}<i style:height="{(m[p.key] / tall) * 176}px" style:background={p.color}></i>{/if}{/each}</span><span class="mon">{label(m.first, { month: 'short' })}{#if m.first.endsWith('-01-01') || m === stacks[0]}<br />{m.first.slice(0, 4)}{:else}<br />&nbsp;{/if}</span></button>{/each}
        </div></div>
      </div>
      <div class="panel"><h3>Malam terisi per bulan</h3>
        <div class="scroll"><div class="fill" style:grid-template-columns="104px repeat({shownMonths.length}, minmax(29px, 1fr))">
          <span></span>{#each shownMonths as m, i (m)}<span class={['hd', scope === 'bulan' && m === month && 'eve']}>{label(m, { month: 'narrow' })}{#if m.endsWith('-01-01') || !i}<br />{m.slice(2, 4)}{/if}</span>{/each}
          {#each cells as v (v.id)}<span class="nm">{v.name}</span>{#each v.months as c (c.first)}{@const n = share(c.nights, c.available)}<span class="cell" class:none={!c.available} style:background={c.available ? `rgb(216 174 82 / ${0.06 + n * 0.0086})` : ''} style:color={n > 62 ? '#17140a' : '#d4cfc3'} title="{v.name}, {label(c.first)}: {c.available ? `${c.nights} dari ${c.available} malam` : 'belum beroperasi'}">{c.available ? n : ''}</span>{/each}{/each}
        </div></div>
        <p class="soft">Angka dalam persen. Makin terang, makin penuh.</p>
      </div>
    <div class="grid even">
      <div class="panel"><h3>OPEX per kategori</h3>
        {#if total.categories.length}<OpexFlow villas={spenders} categories={total.categories} />{:else}<p class="soft blank">Belum ada OPEX di periode ini.</p>{/if}
      </div>
      <div class="panel"><h3>Posisi uang di {day(until)}</h3>
        {@render strip('Ada di mana', where)}{@render strip('Milik siapa', whose)}
        {#if money.gap}<p class="warn">Selisih {rupiah.format(money.gap)} belum bisa dijelaskan dari catatan. Cek Pencatatan Arus Kas.</p>{/if}
      </div>
    </div>

    <h2 class="level">Per villa</h2>
    <div class="panel"><div class="scroll"><table>
      <thead><tr><th>Villa</th><th>Pendapatan</th><th>Potongan OTA</th><th>OPEX</th><th>Hak pemilik</th><th>Hak manajemen</th><th>Terisi</th><th>Per malam</th><th>Balik modal</th></tr></thead>
      <tbody>{#each rows as r (r.id)}<tr><td><a href={r.to} onclick={(e) => open(e, r.to)}>{r.name}</a></td>
        {#if !r.data || (!r.stay.available && !r.flow.gross && !r.flow.opex)}<td colspan="8" class="soft">{r.data ? 'Belum beroperasi di periode ini.' : 'Belum ada data. Muncul setelah booking atau transaksi pertama dicatat.'}</td>{:else}
          {#each [r.flow.gross, r.flow.ota, r.flow.opex, r.flow.owner, r.flow.management] as n, i (i)}<td>{rupiah.format(n)}{#if i === 2 && r.ratio !== null}<small class={r.ratio >= 0.6 ? 'warn' : ''}>{Math.round(r.ratio * 100)}% pendapatan</small>{/if}</td>{/each}
          <td>{share(r.stay.nights, r.stay.available)}%<small>{r.stay.nights}/{r.stay.available} malam</small></td><td>{r.stay.nights ? rupiah.format(night(r.stay)) : '-'}</td>
          <td>{#if !r.back || r.back.invest === null}<span class="soft">Modal belum diisi</span>{:else if r.back.bep}<span class="good">Sudah BEP</span><small>{r.back.bep === 'awal' ? '' : label(`${r.back.bep}-01`, { month: 'short', year: 'numeric' })}</small>{:else}{pct(Math.max(0, r.back.earned), r.back.invest)}%<span class="track"><i style:width="{r.back.invest > 0 ? Math.max(0, Math.min(100, (r.back.earned / r.back.invest) * 100)) : 0}%"></i></span>{/if}</td>{/if}</tr>{/each}</tbody>
      {#if rows.length > 1}<tfoot><tr><td>Total</td>{#each [total.gross, total.ota, total.opex, total.owner, total.management] as n, i (i)}<td>{rupiah.format(n)}</td>{/each}<td>{share(stay.nights, stay.available)}%</td><td>{stay.nights ? rupiah.format(night(stay)) : '-'}</td><td></td></tr></tfoot>{/if}
    </table></div></div>

    <h2 class="level">Operasional hari ini <small>Kondisi {day(date)}, tidak ikut filter periode</small></h2>
    <div class="panel now">
      {#each [['Check-in', guests.arrive], ['Check-out', guests.leave], ['Sedang menginap', guests.stay]] as [name, who] (name)}<div><p class="soft">{name}</p><b>{who.length}</b>{#each who as b (b.id)}<a href={b.to} onclick={(e) => open(e, b.to)}>{b.guestName}, {b.villa}</a>{/each}</div>{/each}
      <div><p class="soft">Check-in berikutnya</p>{#if guests.next}<b>{day(guests.next.startOn)}</b><a href={guests.next.to} onclick={(e) => open(e, guests.next.to)}>{guests.next.guestName}, {guests.next.villa}</a>{:else}<b>-</b><p class="soft">Belum ada booking</p>{/if}</div>
    </div>
    <div class="panel"><h3>30 hari ke depan</h3>
      <div class="scroll"><div class="heat">
        <span></span>{#each days[0].nights as n (n.on)}<span class={['hd', isWeekend(n.on) && 'eve']}>{label(n.on, { weekday: 'narrow' })}<b>{Number(n.on.slice(8))}</b></span>{/each}
        {#each days as v (v.id)}<span class="nm">{v.name}</span>{#each v.nights as n (n.on)}<i class="c{stateOf(n)}" title="{v.name}, {day(n.on)}: {STATE[stateOf(n)]}{n.all > 1 ? `, ${n.guest} dari ${n.all} kamar` : ''}"></i>{/each}{/each}
      </div></div>
      <p class="key"><span><i class="c1"></i>Terisi</span>{#if days.some((v) => v.nights.some((n) => stateOf(n) === 3))}<span><i class="c3"></i>Terisi sebagian</span>{/if}<span><i class="c0"></i>Kosong</span><span><i class="c2"></i>Diblokir</span><span class="eve">Tanggal emas: malam Jumat dan Sabtu</span></p>
    </div>

    <h2 class="level">Ringkasan dan penjelasan</h2>
    <div class="grid even words">
      <div class="panel"><h3>Ringkasan {villa ? `${villas[0].name}, ` : ''}{period}</h3><ul class="story">{#each story as s (s)}<li>{s}</li>{/each}</ul>
        <h3>Cara membaca</h3>
        <p class="soft">Uang booking OTA dihitung di tanggal check-in, dan tamu langsung di tanggal bayar. Laba adalah pendapatan dikurangi potongan OTA dan OPEX, sebelum dibagi ke pemilik dan manajemen. Hitungannya sama dengan Intisari tiap villa.</p>
        <p class="soft">Harga per malam dihitung dari harga booking sebelum potongan OTA. Balik modal selalu dihitung sejak pencatatan dimulai.</p>
        {#if waiting.length}<p class="soft">Belum dihitung: {waiting.map((u) => `${u.name}, mulai ${day(u.operationalOn)}`).join('; ')}.</p>{/if}
      </div>
      <div class="panel" id="tindakan"><h3>Perlu tindakan <small>Kondisi hari ini</small></h3>
        {#each actions as a (a.key)}<div class="act"><div><b>{a.villa}</b><p>{a.text}</p><p>{#if a.amount}<b>{rupiah.format(a.amount)}</b> {/if}<span class="warn">{a.note}</span></p></div><a class="edge" href={a.to} onclick={(e) => open(e, a.to)}>{a.action}</a></div>
        {:else}<p class="soft">Semua aman. Tidak ada yang perlu dibereskan hari ini.</p>{/each}
      </div>
    </div>
  {:else}<p class="soft">Memuat data semua villa...</p>{/if}
</section>

<style>
  section { font-variant-numeric: tabular-nums; }
  .bar { display: flex; align-items: center; min-height: 44px; margin: -72px 130px 16px 0; }
  .bar h1 { font-size: 28px; }
  b { font-weight: 600; }
  small { font-size: 13px; color: #b5b0a4; }
  small.warn { color: #ffb499; }
  small.good { color: #a9cba8; }
  .eve { color: #ebcd88; }
  ul { margin: 0; padding: 0; list-style: none; }
  li i, .key i { flex: none; width: 10px; height: 10px; border-radius: 2px; }

  .filter { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 14px; margin-bottom: 14px; }
  .pick { display: flex; padding: 3px; background: #11181a; border: 1px solid #3b4240; border-radius: 10px; }
  .pick button { min-height: 34px; padding: 0 16px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .pick .on { color: #211a0b; background: #cfa953; }
  .step { display: flex; align-items: center; }
  .step b, .span { min-width: 132px; font-size: 15px; text-align: center; color: #ebcd88; }
  .step button { width: 38px; height: 40px; font-size: 22px; line-height: 1; color: #ebcd88; border-radius: 8px; }
  .step button:hover:enabled { background: #2c2614; }
  .step button:disabled { color: #55523f; }
  select { height: 42px; padding: 0 12px; font: inherit; font-size: 14px; color: #f6f0e5; background: #11181a; border: 1px solid #766b4c; border-radius: 8px; }
  .jump { margin-left: auto; padding: 8px 14px; font-size: 14px; font-weight: 600; color: #a9cba8; border: 1px solid #3b4240; border-radius: 8px; }
  .jump.busy { color: #ffb499; border-color: #8a5b4b; }
  .jump:hover { background: rgb(216 174 82 / 0.1); }

  .cards { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 10px; margin-bottom: 14px; }
  .card { min-width: 0; padding: 12px 14px; background: rgb(17 24 26 / 0.95); border: 1px solid #3f3922; border-top: 2px solid #cfa953; border-radius: 4px; }
  .card p { font-size: 13px; color: #c5c0b4; }
  .card b { display: block; font-size: 23px; line-height: 1.4; white-space: nowrap; letter-spacing: -0.03em; color: #f0d99f; }
  .card small { display: block; line-height: 1.35; }

  .panel { --c: #8b7a4e; min-width: 0; margin-bottom: 14px; padding: 16px 18px; font-size: 14px; background:
    linear-gradient(var(--c), var(--c)) 0 0 / 14px 1.5px, linear-gradient(var(--c), var(--c)) 0 0 / 1.5px 14px, linear-gradient(var(--c), var(--c)) 100% 0 / 14px 1.5px, linear-gradient(var(--c), var(--c)) 100% 0 / 1.5px 14px,
    linear-gradient(var(--c), var(--c)) 0 100% / 14px 1.5px, linear-gradient(var(--c), var(--c)) 0 100% / 1.5px 14px, linear-gradient(var(--c), var(--c)) 100% 100% / 14px 1.5px, linear-gradient(var(--c), var(--c)) 100% 100% / 1.5px 14px, rgb(17 24 26 / 0.95); background-repeat: no-repeat; }
  .flush { padding: 0; }
  .panel h2, .panel h3 { margin-bottom: 10px; font-size: 17px; }
  .level { margin: 22px 0 12px; font-size: 21px; }
  .level small, .panel h3 small { margin-left: 8px; font-family: 'Mesvara Sans', system-ui, sans-serif; }
  .grid { display: grid; gap: 0 14px; }
  .two-one { grid-template-columns: minmax(0, 1.9fr) minmax(0, 1fr); }
  .even { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 2px 16px; }
  .key { display: flex; flex-wrap: wrap; gap: 4px 14px; font-size: 13px; color: #c5c0b4; }
  .key span { display: flex; align-items: center; gap: 7px; }
  .read { min-height: 21px; font-size: 13px; color: #c5c0b4; }
  .read b { color: #ebcd88; }
  svg { display: block; }
  svg text { font-family: inherit; font-size: 13px; fill: #aaa599; }
  .blank { padding: 24px 0; }

  .pie { display: flex; flex-wrap: wrap; align-items: center; justify-content: center; gap: 14px 22px; }
  .pie svg { flex: none; width: 160px; height: 160px; }
  .pie .cap { font-size: 12px; }
  .pie .sum { font-size: 17px; font-weight: 600; fill: #f0d99f; }
  .pie ul { flex: 1 1 170px; max-width: 330px; }
  .pie li, .strip li { display: flex; align-items: center; gap: 9px; padding: 3px 0; color: #d4cfc3; }
  .pie li b, .strip li b { margin-left: auto; white-space: nowrap; color: #f6f0e5; }
  .strip li b.warn { color: #ffb499; }

  .villas { display: grid; gap: 4px; max-height: 260px; overflow-y: auto; }
  .villas button { display: grid; grid-template-columns: 1fr auto; gap: 5px 10px; padding: 7px 8px; text-align: left; border-radius: 6px; }
  .villas button:hover, .villas button[aria-pressed='true'] { background: rgb(216 174 82 / 0.09); }
  .villas i { grid-column: 1 / -1; min-width: 2px; height: 14px; background: #cfa953; border-radius: 0 4px 4px 0; }
  .villas .dim { opacity: 0.42; }

  .scroll { overflow-x: auto; scrollbar-width: thin; scrollbar-color: #3b4240 transparent; }
  .months { display: flex; gap: 2px; margin-top: 6px; }
  .months button { flex: 1 1 0; min-width: 0; display: flex; flex-direction: column; justify-content: flex-end; height: 230px; border-radius: 6px; }
  .months button:hover { background: rgb(216 174 82 / 0.08); }
  .stack { display: flex; flex-direction: column; align-items: center; gap: 2px; width: 100%; }
  .stack i { width: min(24px, 72%); min-height: 1px; }
  .stack i:first-child { border-radius: 4px 4px 0 0; }
  .mon { margin-top: 4px; padding-top: 4px; font-size: 12px; line-height: 1.35; text-align: center; color: #b5b0a4; border-top: 1px solid #3b4240; }
  .months .on .mon { font-weight: 600; color: #ebcd88; border-color: #ebcd88; }

  .fill { display: grid; gap: 3px; margin-bottom: 8px; }
  .hd { align-self: end; font-size: 13px; line-height: 1.25; text-align: center; color: #aaa599; }
  .hd.eve { color: #ebcd88; }
  .hd b { display: block; font-weight: 500; }
  .nm { align-self: center; overflow: hidden; font-weight: 600; white-space: nowrap; text-overflow: ellipsis; }
  .cell { padding: 6px 0; font-size: 13px; text-align: center; border-radius: 3px; }
  .none { background: repeating-linear-gradient(135deg, #1c2324 0 3px, transparent 3px 7px); }
  .strip + .strip { margin-top: 14px; }
  .sub { font-size: 13px; color: #b5b0a4; }
  .belt { display: flex; gap: 2px; height: 16px; margin: 5px 0; overflow: hidden; border-radius: 3px; background: #252d2c; }
  .strip li { font-size: 13px; padding: 2px 0; }

  table { width: 100%; min-width: 890px; font-size: 13.5px; border-spacing: 0; }
  th { padding: 2px 10px 8px 0; font-size: 13px; font-weight: 600; text-align: right; color: #aaa599; }
  td { padding: 10px 10px 10px 0; text-align: right; vertical-align: top; white-space: nowrap; color: #d4cfc3; border-top: 1px solid #2b3231; }
  th:first-child, td:first-child, td[colspan] { text-align: left; }
  td small { display: block; font-size: 12.5px; }
  td a { font-weight: 600; color: #f6f0e5; }
  td a:hover { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  tfoot td { font-weight: 600; color: #f0d99f; border-top-color: #766b4c; }
  .track { display: block; width: 80px; height: 6px; margin: 4px 0 0 auto; background: #252d2c; border-radius: 3px; overflow: hidden; }
  .track i { display: block; height: 100%; background: #c2922e; }

  .now { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px 24px; }
  .now b { display: block; font-size: 21px; line-height: 1.35; color: #f0d99f; }
  .now a { display: block; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .heat { display: grid; grid-template-columns: 104px repeat(30, minmax(20px, 1fr)); gap: 3px; align-items: center; min-width: 800px; margin-bottom: 10px; }
  .heat > i { height: 25px; border-radius: 2px; }
  .c0 { box-shadow: inset 0 0 0 1px #3b4240; }
  .c1 { background: #cfc6ae; }
  .c2 { background: repeating-linear-gradient(135deg, #ffb499 0 2px, #4a3029 2px 6px); }
  .c3 { background: linear-gradient(135deg, #cfc6ae 50%, #252d2c 50%); }

  .words { align-items: start; }
  .story { margin-bottom: 20px; }
  .story li { padding: 7px 0; color: #e7e1d5; border-top: 1px solid #2b3231; }
  .story li:first-child { padding-top: 0; border: 0; }
  .words .soft + .soft { margin-top: 8px; }
  .act { display: flex; align-items: center; justify-content: space-between; gap: 14px; padding: 10px 0; line-height: 1.45; color: #d4cfc3; border-top: 1px solid #2b3231; }
  .act b { margin-right: 6px; color: #f6f0e5; }
  .act .edge { flex: none; min-height: 36px; padding: 0 12px; font-size: 13px; }
  #tindakan { scroll-margin-top: 16px; }

  @media (max-width: 1130px) { .cards { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
  @media (max-width: 1000px) { .two-one, .even { grid-template-columns: minmax(0, 1fr); } }
  @media (max-width: 900px) { .bar { margin: 0 0 12px; } }
  @media (max-width: 600px) {
    .cards, .now { grid-template-columns: 1fr 1fr; }
    .card b { font-size: 20px; }
    .panel:not(.flush) { padding: 14px; }
    .jump { margin-left: 0; }
    .fill { min-width: max-content; }
  }
</style>
