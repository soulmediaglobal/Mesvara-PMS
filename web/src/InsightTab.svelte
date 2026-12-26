<!-- Tab Intisari: performa property dalam chart. Uangnya dari Pencatatan Arus Kas, malam terisi dari Booking. -->
<script>
  import OwnerReturn from './OwnerReturn.svelte';
  import { addMonths, slotsOf, summarize } from './bookingStats.js';
  import { dueOf, flowOf, shareAt, sharedTo } from './cashStats.js';
  import { api, day, problem, rupiah, today } from './shared.js';

  let { property, home, open } = $props();

  // Warna sudah diuji untuk buta warna di latar gelap. Tiap tujuan uang selalu memakai warna yang sama.
  const PARTS = [
    { key: 'ota', label: 'Dipotong OTA', color: '#cf6549' },
    { key: 'opex', label: 'OPEX', color: '#3a8fb7' },
    { key: 'owner', label: 'Pemilik', color: '#c2922e' },
    { key: 'management', label: 'Manajemen', color: '#8f7fd6' },
    { key: 'unshared', label: 'Belum dibagi', color: '#7b827f' },
  ];
  const now = `${today().slice(0, 7)}-01`;

  let cash = $state.raw(null);
  let bookings = $state.raw([]);
  let error = $state('');
  let yearly = $state(false);
  let month = $state(now); // hari pertama bulan yang dipilih
  let hover = $state('');
  let table = $state(false);
  let loaded = '';

  let year = $derived(month.slice(0, 4));
  async function load() {
    error = '';
    const wanted = year;
    loaded = wanted;
    const base = `/api/property/${property.id}`;
    const [money, guests] = await Promise.all([api('GET', `${base}/arus-kas`), api('GET', `${base}/booking?dari=${Number(wanted) - 1}-12-01&sampai=${Number(wanted) + 1}-01-01`)]);
    if (wanted !== year) return;
    if (money.status !== 200 || guests.status !== 200) error = problem(money.status !== 200 ? money.status : guests.status);
    else {
      cash = money.data.cash;
      bookings = guests.data.bookings;
    }
  }
  $effect(() => {
    if (year !== loaded) load();
  });

  const label = (m, options = { month: 'long', year: 'numeric' }) => new Date(`${m}T00:00:00Z`).toLocaleDateString('id-ID', { ...options, timeZone: 'UTC' });
  const short = new Intl.NumberFormat('id-ID', { notation: 'compact', maximumFractionDigits: 1 });
  const pct = (part, all) => (all > 0 ? (Math.round((part / all) * 1000) / 10).toLocaleString('id-ID') : '0');
  const otaOf = (id) => cash.pockets.find((p) => p.id === id)?.ota ?? 'OTA';
  const flow = (prefix) => flowOf(cash.rows.filter((r) => r.doneOn.startsWith(prefix)), cash.shares, otaOf);
  const nights = (from, to) => summarize(bookings, slotsOf(property), from, to, property.operationalOn);

  let sum = $derived(cash && flow(yearly ? year : month.slice(0, 7)));
  let last = $derived(cash && flow(yearly ? String(Number(year) - 1) : addMonths(month, -1).slice(0, 7)));
  let period = $derived(yearly ? `Tahun ${year}` : label(month));
  let stay = $derived(yearly ? nights(`${year}-01-01`, `${Number(year) + 1}-01-01`) : nights(month, addMonths(month, 1)));
  let filled = $derived(stay.available ? stay.nights / stay.available : 0);
  let delta = $derived(last?.gross > 0 ? Math.round(((sum.gross - last.gross) / last.gross) * 100) : null);
  let parts = $derived(!sum ? [] : PARTS.map((p) => ({ ...p, amount: sum[p.key] })).filter((p) => p.amount > 0 || (p.key !== 'unshared' && (p.key !== 'owner' && p.key !== 'management' || cash.shares.length))));

  // Aliran uang: satu batang di kiri terbagi ke tiap tujuan di kanan. Lebarnya sesuai nominal, jarak labelnya minimal 46.
  const TALL = 236;
  let ribbons = $derived.by(() => {
    const live = parts.filter((p) => p.amount > 0);
    const all = live.reduce((n, p) => n + p.amount, 0);
    if (!all) return null;
    const slots = live.map((p) => Math.max(46, (p.amount / all) * TALL));
    const height = Math.max(TALL, slots.reduce((n, s) => n + s, 0) + 10 * (live.length - 1));
    let left = (height - TALL) / 2;
    let right = (height - slots.reduce((n, s) => n + s, 0) - 10 * (live.length - 1)) / 2;
    return { height, top: left, items: live.map((p, i) => {
      const size = Math.max(2, (p.amount / all) * TALL);
      const y = right + (slots[i] - size) / 2;
      const d = `M18 ${left}C190 ${left} 190 ${y} 372 ${y}V${y + size}C190 ${y + size} 190 ${left + size} 18 ${left + size}Z`;
      const item = { ...p, d, y, size, middle: y + size / 2 };
      left += (p.amount / all) * TALL;
      right += slots[i] + 10;
      return item;
    }) };
  });

  let trend = $derived(!cash ? [] : Array.from({ length: 12 }, (_, i) => {
    const first = `${year}-${String(i + 1).padStart(2, '0')}-01`;
    return { first, ...flow(first.slice(0, 7)) };
  }));
  // Bulan yang rugi: batangnya setinggi pengeluaran, bukan pendapatan.
  const tall = (m) => m.ota + m.opex + m.owner + m.management + m.unshared;
  let top = $derived(Math.max(1, ...trend.map(tall)));
  let shown = $derived(trend.find((m) => m.first === (hover || (yearly ? '' : month))));

  let since = $derived((cash?.rows ?? []).filter((r) => r.counted));
  let owed = $derived(cash && dueOf(cash, otaOf));
  // Pemilik: yang masih ada di tangannya, dari transfer kita dan dari OTA yang cair ke rekeningnya. Lebihnya adalah tagihan.
  // Manajemen: yang sudah dipindahkan ke penampung atau diambil, dan sisanya yang masih memutar operasional villa.
  let dues = $derived.by(() => {
    if (!owed) return [];
    const percent = (n) => `${n.toLocaleString('id-ID')}%`;
    const share = shareAt(cash.shares, today()).owner;
    const taken = sharedTo(since, 'Manajemen');
    const left = owed.earned - taken;
    const waiting = Math.min(Math.max(0, left), owed.management); // ada di pemilik, belum disetor
    const kept = left - waiting;
    const ota = cash.pockets.filter((p) => p.party === 'ota').reduce((n, p) => n + p.balance, 0);
    const place = cash.pockets.some((p) => p.forShare) ? 'masuk penampung' : 'diambil';
    return [
      { name: 'Pemilik', share: percent(share), due: owed.owner, color: PARTS[2].color, paid: owed.owner + owed.amount, lines: [[owed.amount > 0 ? 'Sudah diterima, termasuk yang harus disetor' : 'Sudah ditransfer', owed.owner + owed.amount], ...(owed.amount > 0 ? [['Harus disetor pemilik', owed.amount]] : owed.amount < 0 ? [['Belum ditransfer', -owed.amount]] : [])] },
      { name: 'Manajemen', share: percent(100 - share), due: owed.earned, color: PARTS[3].color, paid: taken, lines: [[`Sudah ${place}`, taken], ...(kept > 1 ? [[ota > 0 ? 'Masih di kas operasional atau di OTA' : 'Masih di kas operasional villa', kept]] : kept < -1 ? [['Diambil melebihi haknya', -kept]] : []), ...(waiting > 1 ? [['Belum disetor pemilik', waiting]] : [])] },
    ];
  });
  let notes = $derived(!sum ? [] : [
    sum.noRate && [`${sum.noRate} booking OTA belum ada komisinya, jadi potongan OTA masih terlalu kecil.`, `${home}/booking`, 'Lengkapi di Booking'],
    !cash.shares.length && ['Persentase bagi hasil di PKS belum ada, jadi hasilnya belum dibagi.', `/pendaftaran-property/${property.villaId}`, 'Buka PKS'],
    cash.shares.length && sum.outside && ['Sebagian tanggal di luar masa berlaku PKS. Dihitung dengan persentase PKS terdekat.', `/pendaftaran-property/${property.villaId}`, 'Buka PKS'],
    sum.noProof && [`${sum.noProof} pengeluaran belum ada notanya.`, `${home}/arus-kas`, 'Buka Arus Kas'],
  ].filter(Boolean));
  let empty = $derived(sum && !sum.gross && !sum.ota && !sum.opex);

  function move(n) {
    const next = addMonths(month, yearly ? n * 12 : n);
    if (next <= now) month = next;
    else if (yearly && next.slice(0, 4) === now.slice(0, 4)) month = now;
  }
  let latest = $derived(yearly ? year === now.slice(0, 4) : month === now);
  const point = (share) => `${60 + 48 * Math.sin(2 * Math.PI * share)} ${60 - 48 * Math.cos(2 * Math.PI * share)}`;
</script>

<section>
  <div class="bar">
    <h2>Intisari</h2>
    <div class="pick" role="group" aria-label="Periode"><button type="button" class={!yearly ? 'on' : ''} aria-pressed={!yearly} onclick={() => (yearly = false)}>Bulan</button><button type="button" class={yearly ? 'on' : ''} aria-pressed={yearly} onclick={() => (yearly = true)}>Tahun</button></div>
    <div class="step"><button type="button" aria-label="Periode sebelumnya" onclick={() => move(-1)}>‹</button><b aria-live="polite">{period}</b><button type="button" aria-label="Periode berikutnya" disabled={latest} onclick={() => move(1)}>›</button></div>
  </div>

  {#if error}
    <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if sum}
    <div class="panel hero">
      <div class="lead">
        <p class="soft">Pendapatan kotor</p>
        <p class="huge">{rupiah.format(sum.gross)}</p>
        {#if delta === 0}<p class="soft">Sama dengan {yearly ? Number(year) - 1 : label(addMonths(month, -1), { month: 'long' })}</p>{:else if delta !== null}<p class={delta < 0 ? 'warn' : 'good'}>{delta < 0 ? '▼' : '▲'} {Math.abs(delta)}% dari {yearly ? Number(year) - 1 : label(addMonths(month, -1), { month: 'long' })}</p>{:else}<p class="soft">Belum ada pembanding</p>{/if}
        <dl><dt>Hasil dibagi</dt><dd class={sum.result < 0 ? 'warn' : ''}>{rupiah.format(sum.result)}</dd><dt>Bagian pemilik di PKS</dt><dd>{cash.shares.length ? `${shareAt(cash.shares, yearly ? `${year}-12-31` : month).owner.toLocaleString('id-ID')}%` : '-'}</dd></dl>
      </div>
      {#if empty}<p class="soft blank">Belum ada uang masuk atau keluar di {period}.</p>
      {:else if ribbons}
        <div class="flow">
          <svg viewBox="0 0 640 {ribbons.height}" role="img" aria-label="Pembagian uang: {parts.map((p) => `${p.label} ${rupiah.format(p.amount)}`).join(', ')}">
            <rect x="8" y={ribbons.top} width="10" height={TALL} rx="2" fill="#f0d99f" />
            {#each ribbons.items as p (p.key)}<g><title>{p.label}: {rupiah.format(p.amount)}</title><path d={p.d} fill={p.color} fill-opacity="0.42" /><rect x="372" y={p.y} width="10" height={p.size} rx="2" fill={p.color} />
              <text x="396" y={p.middle - 5} class="name">{p.label}</text><text x="396" y={p.middle + 14} class="value">{rupiah.format(p.amount)}{sum.gross > 0 ? `  ·  ${pct(p.amount, sum.gross)}%` : ''}</text></g>{/each}
          </svg>
        </div>
        <ul class="legend">{#each parts as p (p.key)}<li><i style:background={p.color}></i><span>{p.label}</span><b>{rupiah.format(p.amount)}</b><small>{pct(p.amount, sum.gross)}%</small></li>{/each}</ul>
      {/if}
      {#if sum.result < 0}<p class="warn full">Pengeluaran lebih besar dari pendapatan di {period}, jadi belum ada yang dibagi.</p>{/if}
    </div>

    {#if notes.length}<ul class="notes">{#each notes as [text, to, action] (text)}<li>{text} <a href={to} onclick={(e) => open(e, to)}>{action}</a></li>{/each}</ul>{/if}

    <div class="grid2">
      <div class="panel">
        <div class="head"><h3>Tren {year}</h3><button type="button" class="link" aria-pressed={table} onclick={() => (table = !table)}>{table ? 'Lihat chart' : 'Lihat tabel'}</button></div>
        {#if table}
          <div class="scroll"><table><thead><tr><th>Bulan</th><th>Kotor</th><th>OTA</th><th>OPEX</th><th>Pemilik</th><th>Manajemen</th></tr></thead>
            <tbody>{#each trend.filter((m) => m.first <= now) as m (m.first)}<tr><th>{label(m.first, { month: 'short' })}</th>{#each [m.gross, m.ota, m.opex, m.owner, m.management] as n, i (i)}<td>{n ? short.format(n) : '-'}</td>{/each}</tr>{/each}</tbody></table></div>
        {:else}
          <p class="read">{#if shown}<b>{label(shown.first)}</b> kotor {rupiah.format(shown.gross)}, OTA {rupiah.format(shown.ota)}, OPEX {rupiah.format(shown.opex)}, hasil {rupiah.format(shown.result)}{:else}Arahkan ke satu bulan untuk melihat rinciannya.{/if}</p>
          <div class="months" role="group" aria-label="Pilih bulan">
            {#each trend as m (m.first)}
              <button type="button" class={[!yearly && m.first === month && 'now']} disabled={m.first > now} aria-label="{label(m.first)}, pendapatan {rupiah.format(m.gross)}" onmouseenter={() => (hover = m.first)} onmouseleave={() => (hover = '')} onfocus={() => (hover = m.first)} onblur={() => (hover = '')} onclick={() => { month = m.first; yearly = false; }}>
                <span class="stack">{#each [...PARTS].reverse() as p (p.key)}{#if m[p.key] > 0}<i style:height="{(m[p.key] / top) * 150}px" style:background={p.color}></i>{/if}{/each}</span>
                <span class="mon">{label(m.first, { month: 'short' })}</span>
              </button>
            {/each}
          </div>
          <p class="key">{#each PARTS.filter((p) => trend.some((m) => m[p.key] > 0)) as p (p.key)}<span><i style:background={p.color}></i>{p.label}</span>{/each}</p>
        {/if}
      </div>
      <div class="panel">
        <h3>Malam terisi</h3>
        <div class="fill">
          <svg viewBox="0 0 120 120" width="132" height="132" role="img" aria-label="Terisi {Math.round(filled * 100)} persen">
            <circle cx="60" cy="60" r="48" fill="none" stroke="#252d2c" stroke-width="9" />
            {#if filled >= 0.999}<circle cx="60" cy="60" r="48" fill="none" stroke="#c2922e" stroke-width="9" />{:else if filled > 0}<path d="M{point(0)}A48 48 0 {filled > 0.5 ? 1 : 0} 1 {point(filled)}" fill="none" stroke="#c2922e" stroke-width="9" stroke-linecap="round" />{/if}
            <text x="60" y="68" text-anchor="middle" class="ring">{stay.available ? Math.round(filled * 100) : 0}%</text>
          </svg>
          <dl><dt>Terisi</dt><dd>{stay.nights} dari {stay.available} malam</dd><dt>Harga rata-rata per malam</dt><dd>{stay.nights ? rupiah.format(Math.round(stay.gross / stay.nights)) : '-'}</dd></dl>
        </div>
      </div>
    </div>

    <div class="grid2 even">
      <div class="panel">
        <h3>OPEX dipakai untuk apa</h3>
        {#each sum.categories as c (c.name)}<div class="bars"><p><span>{c.name}</span><b>{rupiah.format(c.amount)}</b><small>{pct(c.amount, sum.opex)}%</small></p><i style:width="{(c.amount / sum.categories[0].amount) * 100}%" style:background={PARTS[1].color}></i></div>
        {:else}<p class="soft blank">Belum ada OPEX di {period}.</p>{/each}
      </div>
      <div class="panel">
        <h3>Asal pendapatan dan potongannya</h3>
        {#each sum.sources as s (s.name)}{@const wide = Math.max(1, ...sum.sources.map((x) => Math.max(x.gross, x.cut)))}
          <div class="bars"><p><span>{s.name}</span><b>{rupiah.format(s.gross)}</b><small class={s.cut > 0 ? 'cut' : ''}>{s.cut > 0 ? (s.gross > 0 ? `dipotong ${pct(s.cut, s.gross)}%` : `dipotong ${rupiah.format(s.cut)}`) : 'tanpa potongan'}</small></p>
            <span class="pair"><i style:width="{(Math.max(0, s.gross - Math.max(0, s.cut)) / wide) * 100}%" style:background="#5f7a72"></i>{#if s.cut > 0}<i style:width="{(s.cut / wide) * 100}%" style:background={PARTS[0].color}></i>{/if}</span></div>
        {:else}<p class="soft blank">Belum ada pendapatan di {period}.</p>{/each}
        {#if sum.sources.length}<p class="key"><span><i style:background="#5f7a72"></i>Diterima</span><span><i style:background={PARTS[0].color}></i>Dipotong</span></p>{/if}
      </div>
    </div>

    <div class="panel"><OwnerReturn {cash} {otaOf} {property} {home} {open} /></div>

    <div class="panel">
      <h3>Pembagian laba</h3>
      {#if dues.length}
        <p class="soft">Sejak mulai pencatatan {day(cash.startedOn)}, tidak mengikuti periode di atas.</p>
        <div class="dues">{#each dues as d (d.name)}<div class="bars"><p><span>{d.name} {d.share}</span><b>{rupiah.format(d.due)}</b></p><span class="track"><i style:width="{d.due ? Math.min(100, (Math.max(0, d.paid) / d.due) * 100) : 0}%" style:background={d.color}></i></span>{#each d.lines as [label, amount] (label)}<p class="soft"><span>{label}</span><span>{rupiah.format(amount)}</span></p>{/each}</div>{/each}</div>
      {:else}<p class="soft blank">Muncul setelah Pencatatan Arus Kas dimulai dan persentase bagi hasil di PKS terisi.</p>{/if}
    </div>
    <p class="soft foot">Uang booking OTA dihitung di tanggal check-in, dan tamu langsung di tanggal bayar. Bagi hasil dihitung dari pendapatan kotor dikurangi potongan OTA dan OPEX.</p>
  {/if}
</section>

<style>
  .bar { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 18px; margin-bottom: 14px; }
  .bar h2 { margin-right: auto; }
  .pick { display: flex; padding: 3px; background: #11181a; border: 1px solid #3b4240; border-radius: 10px; }
  .pick button { min-height: 34px; padding: 0 16px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .pick .on { color: #211a0b; background: #cfa953; }
  .step { display: flex; align-items: center; gap: 4px; }
  .step b { min-width: 136px; font-size: 15px; font-weight: 600; text-align: center; color: #ebcd88; }
  .step button { width: 40px; height: 40px; font-size: 22px; line-height: 1; color: #ebcd88; border-radius: 8px; }
  .step button:hover:enabled { background: #2c2614; }
  .step button:disabled { color: #55523f; }

  /* Sudut bergaris emas seperti layar kendali. */
  .panel { --c: #8b7a4e; position: relative; min-width: 0; margin-bottom: 14px; padding: 18px 20px; background:
    linear-gradient(var(--c), var(--c)) 0 0 / 14px 1.5px, linear-gradient(var(--c), var(--c)) 0 0 / 1.5px 14px, linear-gradient(var(--c), var(--c)) 100% 0 / 14px 1.5px, linear-gradient(var(--c), var(--c)) 100% 0 / 1.5px 14px,
    linear-gradient(var(--c), var(--c)) 0 100% / 14px 1.5px, linear-gradient(var(--c), var(--c)) 0 100% / 1.5px 14px, linear-gradient(var(--c), var(--c)) 100% 100% / 14px 1.5px, linear-gradient(var(--c), var(--c)) 100% 100% / 1.5px 14px, #11181a; background-repeat: no-repeat; }
  .panel h3 { margin-bottom: 10px; }
  .hero { display: grid; grid-template-columns: minmax(220px, 0.8fr) minmax(0, 2fr); gap: 12px 28px; align-items: center; }
  .huge { margin: 2px 0 4px; font-size: clamp(24px, 2.2vw, 34px); font-weight: 600; line-height: 1.15; font-variant-numeric: tabular-nums; color: #f0d99f; overflow-wrap: anywhere; }
  .lead { font-size: 14px; }
  dl { margin: 18px 0 0; }
  dt { font-size: 13px; color: #b5b0a4; }
  dd { margin: 0 0 10px; font-size: 16px; font-weight: 600; font-variant-numeric: tabular-nums; }
  .flow svg { display: block; width: 100%; height: auto; }
  .flow text { fill: #f6f0e5; font-family: inherit; }
  .flow .name { font-size: 15px; font-weight: 600; }
  .flow .value { font-size: 14px; fill: #c5c0b4; font-variant-numeric: tabular-nums; }
  .legend { display: none; margin: 0; padding: 0; list-style: none; }
  .full { grid-column: 1 / -1; font-size: 14px; }
  .blank { padding: 14px 0; }
  .notes { margin: 0 0 14px; padding: 0; font-size: 14px; list-style: none; color: #ffb499; }
  .notes li { padding: 3px 0; }
  .notes a, .link { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .grid2 { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 1fr); gap: 0 14px; }
  .even { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }
  .head { display: flex; justify-content: space-between; gap: 12px; font-size: 14px; }
  .read { min-height: 40px; font-size: 13px; color: #c5c0b4; }
  .read b { font-weight: 600; color: #ebcd88; }
  .months { display: flex; gap: 2px; }
  .months button { flex: 1 1 0; min-width: 0; display: flex; flex-direction: column; justify-content: flex-end; height: 188px; padding: 4px 0 0; border-radius: 6px; }
  .months button:hover:enabled { background: rgb(216 174 82 / 0.08); }
  .stack { display: flex; flex-direction: column; align-items: center; gap: 2px; width: 100%; }
  .stack i { width: min(22px, 70%); min-height: 1px; }
  .stack i:first-child { border-radius: 4px 4px 0 0; }
  .mon { margin-top: 4px; padding: 4px 0; font-size: 13px; text-align: center; color: #b5b0a4; border-top: 1px solid #3b4240; }
  .months .now .mon { font-weight: 600; color: #ebcd88; border-color: #ebcd88; }
  .key { display: flex; flex-wrap: wrap; gap: 4px 16px; margin-top: 10px; font-size: 13px; color: #c5c0b4; }
  .key span { display: flex; align-items: center; gap: 7px; }
  .key i, .legend i { flex: none; width: 10px; height: 10px; border-radius: 2px; }
  .fill { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 20px; }
  .fill dl { flex: 1 1 130px; margin: 0; }
  .ring { font-size: 24px; font-weight: 600; fill: #f0d99f; }
  .bars { padding: 7px 0; font-size: 14px; }
  .bars p { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 10px; }
  .bars p > :first-child { flex: 1; min-width: 90px; }
  .bars b { font-weight: 600; font-variant-numeric: tabular-nums; }
  .bars small { min-width: 48px; font-size: 13px; text-align: right; color: #b5b0a4; }
  .bars small.cut { color: #f0a48f; }
  .bars i { display: block; height: 8px; margin-top: 5px; border-radius: 0 4px 4px 0; }
  .pair { display: flex; gap: 2px; }
  .track { display: block; margin: 5px 0; background: #252d2c; border-radius: 4px; }
  .track i { margin: 0; }
  .dues { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr)); gap: 4px 36px; margin-top: 8px; }
  .scroll { overflow-x: auto; }
  table { width: 100%; font-size: 13px; border-spacing: 0; font-variant-numeric: tabular-nums; }
  th, td { padding: 5px 8px; text-align: right; font-weight: 400; border-bottom: 1px solid #252d2c; }
  th:first-child { text-align: left; color: #c5c0b4; }
  thead th { font-weight: 600; color: #b5b0a4; }
  .foot { margin-top: 2px; }
  @media (max-width: 1000px) { .hero, .grid2, .even { grid-template-columns: minmax(0, 1fr); } }
  @media (max-width: 640px) {
    .flow { display: none; }
    .legend { display: block; }
    .legend li { display: grid; grid-template-columns: 10px 1fr auto 52px; gap: 10px; align-items: center; min-height: 36px; font-size: 14px; border-bottom: 1px solid #252d2c; }
    .legend b { font-weight: 600; font-variant-numeric: tabular-nums; }
    .legend small { font-size: 13px; text-align: right; color: #b5b0a4; }
    .panel { padding: 16px 14px; }
    .bar h2 { flex: 1 1 100%; }
    .mon { font-size: 11px; }
  }
</style>
