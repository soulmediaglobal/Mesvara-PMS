<!-- Tab Pencatatan Arus Kas: grafik per bulan, posisi uang, lalu garis tengah dengan uang masuk di kiri dan keluar di kanan. Booking dan kegiatan masuk otomatis. -->
<script>
  import { untrack } from 'svelte';
  import { addMonths, shift } from './bookingStats.js';
  import CashForm from './CashForm.svelte';
  import CashMonths from './CashMonths.svelte';
  import CashQuick from './CashQuick.svelte';
  import { deltaOf, dueOf, FLOWS, flowOf, held, lacksPocket, lacksProof, OWN, positionOf, shareAt, sideOf, totalsOf } from './cashStats.js';
  import { api, day, explain, page, problem, rupiah, today } from './shared.js';

  let { property, home, open } = $props();

  let cash = $state.raw(null);
  let error = $state('');
  let flash = $state('');
  let failure = $state('');
  let form = $state.raw(null); // dompet yang saldonya sedang disesuaikan
  let editing = $state.raw(null); // transaksi yang sedang diubah
  let payFor = $state.raw(page.payFor); // dibawa dari tab Booking
  page.payFor = null;
  let adding = $state(untrack(() => payFor !== null)); // form transaksi baru terbuka
  let detail = $state(false); // rincian pocket terbuka
  let mode = $state('Bulanan');
  let month = $state(today().slice(0, 7)); // bulan yang dipilih, sekaligus penentu kuartal, semester, dan tahunnya
  let whole = $state(false); // seluruh periode di grafik, bukan satu bulan
  let from = $state(`${today().slice(0, 7)}-01`); // rentang Custom
  let until = $state(today());
  let full = $state.raw(new Set()); // tanggal ramai yang dibuka semua
  let allRest = $state(false);
  let pocket = $state(null);
  let search = $state('');
  let only = $state(''); // saringan "perlu dilengkapi"
  let type = $state(''); // masuk, keluar, atau pindah. Kosong berarti semua jenis
  let opened = $state('');

  async function load() {
    error = failure = '';
    const { status, data } = await api('GET', `/api/property/${property.id}/arus-kas`);
    if (status === 200) cash = data.cash;
    else error = problem(status);
  }
  load();

  const age = (on) => Math.round((Date.parse(today()) - Date.parse(on)) / 86400000);
  const key = (r) => `${r.source}${r.id}`;
  const monthName = (m) => new Date(`${m}-01T00:00:00Z`).toLocaleDateString('id-ID', { month: 'long', year: 'numeric', timeZone: 'UTC' });
  const part = (on, options) => new Date(`${on}T00:00:00Z`).toLocaleDateString('id-ID', { ...options, timeZone: 'UTC' });
  let pockets = $derived(cash?.pockets ?? []);
  let names = $derived(new Map(pockets.map((p) => [p.id, p.name])));
  const coming = (id) => cash.rows.filter((r) => r.future && r.kind === 'booking' && r.toId === id).reduce((n, r) => n + r.amount, 0);
  const total = (list) => list.reduce((n, p) => n + p.balance, 0);
  let split = $derived(pockets.some((p) => p.forShare));
  let groups = $derived(!cash ? [] : [
    { key: 'manajemen', name: split ? 'Kas operasional villa' : 'Manajemen', list: pockets.filter((p) => p.party === 'manajemen' && !p.forShare) },
    ...(split ? [{ key: 'bagi', name: 'Penampung bagi hasil', list: pockets.filter((p) => p.forShare) }] : []),
    // Dompet OTA yang listing-nya sudah tidak ada disembunyikan setelah kosong.
    { key: 'ota', name: 'Tertahan di OTA', list: pockets.filter((p) => p.kind === 'ota' && (p.listed || p.balance || coming(p.id))) },
  ]);
  let funds = $derived(cash ? held(cash, 'Dana Pemilik') : 0);
  let due = $derived(cash ? dueOf(cash, ota) : null);
  let dueOpen = $state(false);
  let soon = $derived(!cash ? 0 : pockets.filter((p) => p.kind === 'ota').reduce((n, p) => n + coming(p.id), 0));

  const STEPS = { Bulanan: 6, Kuartal: 3, Semester: 6, Tahunan: 12 }; // jumlah bulan di grafik
  const next = (m, n) => addMonths(`${m}-01`, n).slice(0, 7);
  const lastDay = (m) => shift(addMonths(`${m}-01`, 1), -1);
  let months = $derived.by(() => {
    const size = STEPS[mode] ?? 0;
    const first = `${month.slice(0, 4)}-${String(Math.floor((Number(month.slice(5)) - 1) / (size || 1)) * size + 1).padStart(2, '0')}`;
    return Array.from({ length: size }, (_, n) => next(first, n));
  });
  let step = $derived(mode === 'Bulanan' ? 1 : months.length);
  let wrong = $derived(mode === 'Custom' && (!from || !until || from > until));
  let range = $derived(mode === 'Custom' ? (wrong ? ['', ''] : [from, until]) : whole ? [`${months[0]}-01`, lastDay(months.at(-1))] : [`${month}-01`, lastDay(month)]);
  let spanName = $derived(mode === 'Kuartal' ? `Kuartal ${Math.ceil(Number(month.slice(5)) / 3)}, ${month.slice(0, 4)}` : mode === 'Semester' ? `Semester ${Number(month.slice(5)) > 6 ? 2 : 1}, ${month.slice(0, 4)}` : mode === 'Tahunan' ? `Tahun ${month.slice(0, 4)}` : monthName(month));
  let rangeName = $derived(mode === 'Custom' ? (wrong ? '' : `${day(from)} sampai ${day(until)}`) : whole ? (mode === 'Bulanan' ? `${monthName(months[0])} sampai ${monthName(months.at(-1))}` : spanName) : monthName(month));
  // Batas geser: dari transaksi atau mulai pencatatan paling awal, sampai transaksi paling akhir.
  let edges = $derived.by(() => {
    const list = [today(), ...(cash?.startedOn ? [cash.startedOn] : []), ...(cash?.rows ?? []).map((r) => r.doneOn)].map((on) => on.slice(0, 7)).sort();
    return [list[0], list.at(-1)];
  });
  let canBack = $derived((mode === 'Bulanan' ? month : months[0] ?? '') > edges[0]);
  let canNext = $derived((mode === 'Bulanan' ? month : months.at(-1) ?? '') < edges[1]);
  const clamp = (m) => (m < edges[0] ? edges[0] : m > edges[1] ? edges[1] : m);
  const move = (n) => (month = clamp(next(month, n * step)));
  function setMode(key) {
    if (key === 'Custom' && !wrong && range[0]) [from, until] = range;
    mode = key;
    whole = false;
  }
  function choose(m) {
    whole = m === '';
    if (m) month = m;
  }

  // Dompet yang dilihat: semua dompet manajemen, atau satu dompet pilihan.
  const ids = (list) => new Set(list.map((p) => p.id));
  let mine = $derived(pocket === null ? ids(pockets.filter((p) => p.party === 'manajemen')) : new Set([pocket]));
  let hanging = $derived(ids(pockets.filter((p) => p.kind === 'ota')));
  let bars = $derived(!cash?.startedOn ? [] : months.map((m) => {
    const list = cash.rows.filter((r) => r.doneOn.startsWith(m));
    return { month: m, ...totalsOf(list, mine), money: positionOf(cash, mine, `${m}-01`, lastDay(m)).close, ota: positionOf(cash, hanging, `${m}-01`, lastDay(m)).close };
  }));
  let ranged = $derived((cash?.rows ?? []).filter((r) => range[0] && r.doneOn >= range[0] && r.doneOn <= range[1]));
  let sums = $derived(totalsOf(ranged, mine));
  let position = $derived(positionOf(cash ?? {}, mine, ...range));
  let places = $derived(!cash?.startedOn || !range[0] ? [] : [
    ...(pocket === null ? groups.filter((g) => g.key !== 'ota').map((g) => ({ name: g.name, ...positionOf(cash, ids(g.list), ...range) })) : []),
    { name: pocket === null ? 'Total di dompet' : names.get(pocket), ...position, main: true },
    ...(pocket === null ? [{ name: 'Duit gantung di OTA', ...positionOf(cash, hanging, ...range), ota: true }] : []),
  ]);
  const CHECKS = { nota: ['belum ada nota', (r) => lacksProof(r)], pocket: ['belum pilih dompet', lacksPocket], komisi: ['komisi belum diisi', (r) => r.noRate] };
  let checks = $derived(Object.entries(CHECKS).map(([id, [label, test]]) => ({ id, label, n: ranged.filter((r) => (pocket === null || r.fromId === pocket || r.toId === pocket) && test(r)).length })).filter((c) => c.n));
  let words = $derived(search.toLowerCase().split(/\s+/).filter(Boolean));
  let shown = $derived(ranged.filter((r) => (pocket === null || r.fromId === pocket || r.toId === pocket) && (!type || sideOf(r, mine) === type) && (!only || CHECKS[only][1](r)) && words.every((w) => `${title(r)} ${r.category} ${path(r).join(' ')}`.toLowerCase().includes(w))));
  let filtering = $derived(!!only || words.length > 0);
  // Per tanggal: masuk di kiri, keluar dan pindah kas di kanan, isi dompet di akhir tanggal itu di tengah.
  let days = $derived.by(() => {
    const out = new Map();
    for (const r of shown) {
      const side = sideOf(r, mine);
      if (side === 'lain') continue;
      const d = out.get(r.doneOn) ?? { on: r.doneOn, masuk: [], keluar: [] };
      d[side === 'masuk' ? 'masuk' : 'keluar'].push(r);
      out.set(r.doneOn, d);
    }
    const change = new Map();
    for (const r of ranged) change.set(r.doneOn, (change.get(r.doneOn) ?? 0) + deltaOf(r, mine));
    let left = position.open ?? 0;
    const after = new Map([...change].sort(([a], [b]) => (a < b ? -1 : 1)).map(([on, n]) => [on, (left += n)]));
    return [...out.values()].sort((a, b) => (a.on < b.on ? -1 : 1)).map((d) => ({ ...d, left: after.get(d.on) }));
  });
  let rest = $derived(shown.filter((r) => sideOf(r, mine) === 'lain').sort((a, b) => lacksPocket(b) - lacksPocket(a))); // yang perlu dilengkapi di atas
  const MANY = 4; // lebih dari ini di satu sisi pada tanggal yang sama, sisanya dilipat
  const REST = 6;
  const cut = (list, on) => (filtering || full.has(on) || list.length <= MANY ? list : list.slice(0, MANY - 1));
  /** Kenapa satu transaksi tidak mengubah isi dompet manajemen. */
  function reason(r) {
    if (r.future) return 'Belum terjadi';
    if (!r.counted) return 'Sebelum mulai pencatatan';
    if (lacksPocket(r)) return 'Belum pilih dompet';
    if (hanging.has(r.toId)) return `Masuk duit gantung ${ota(r.toId)}`;
    if (hanging.has(r.fromId)) return `Mengurangi duit gantung ${ota(r.fromId)}`;
    if (r.ownerSide) return ['booking', 'bayar', 'masuk', 'cair', 'titip'].includes(r.kind) ? 'Diterima pemilik' : 'Dibayar pemilik';
    return r.kind === 'keluar' ? `Ditanggung ${r.payer.toLowerCase()}` : 'Tidak memindahkan uang';
  }

  const title = (r) => ({ bayar: `Pembayaran ${r.guest || 'tamu'}`, kembali: `Dikembalikan ke ${r.guest || 'tamu'}`, penyesuaian: `Penyesuaian: ${r.description}`, bagi: r.description || (r.category === 'Pemilik' ? 'Bagi hasil ke pemilik' : 'Bagi hasil manajemen'), cair: r.description || `Disburse dari ${ota(r.fromId)}`, pindah: r.description || 'Pindah kas',
    titip: r.description || { 'Investasi Awal': 'Investasi awal pemilik', 'Investasi Tambahan': 'Tambahan investasi pemilik' }[r.category] || r.category, setor: r.description || 'Setoran dari pemilik', titip_kembali: r.description || (r.category === 'Deposit Tamu' ? 'Deposit tamu dikembalikan' : 'Sisa investasi dikembalikan'), titip_pakai: r.description || `${r.category} terpakai` }[r.kind] ?? (r.description || r.category));
  const ota = (id) => pockets.find((p) => p.id === id)?.ota ?? 'OTA';
  /** Dari dan ke mana uangnya, termasuk pihak di luar pocket. */
  function path(r) {
    const outside = { booking: r.category, bayar: 'Tamu', kembali: 'Tamu', masuk: 'Pendapatan lain', titip: r.category === 'Deposit Tamu' ? 'Tamu' : 'Pemilik', titip_kembali: r.category === 'Deposit Tamu' ? 'Tamu' : 'Pemilik', setor: 'Pemilik', bagi: r.category, penyesuaian: 'Penyesuaian', keluar: r.payer === OWN ? 'OPEX' : `Biaya ${r.payer.toLowerCase()}` }[r.kind] ?? '-';
    if (r.kind === 'titip_pakai') return ['Titipan', r.category === 'Deposit Tamu' ? 'Pendapatan' : 'Terpakai'];
    if (r.ownerSide) return ['booking', 'bayar', 'masuk', 'cair', 'titip'].includes(r.kind) ? [names.get(r.fromId) ?? outside, 'Pemilik'] : ['Pemilik', outside];
    if (r.accountId) return [names.get(r.fromId) ?? outside, `Pemilik ${r.account}`];
    if (r.kind === 'keluar' && r.fromId === null) return [r.payer === OWN ? 'Belum dipilih' : r.payer, outside];
    return [names.get(r.fromId) ?? outside, names.get(r.toId) ?? outside];
  }
  /** Hitungan bagi hasil untuk bulan sebelum tanggal transfernya. */
  function basis(r) {
    const m = new Date(Date.UTC(Number(r.doneOn.slice(0, 4)), Number(r.doneOn.slice(5, 7)) - 2, 1)).toISOString().slice(0, 7);
    const list = cash.rows.filter((x) => x.counted && x.doneOn.startsWith(m));
    if (!list.length || !cash.shares.length) return null;
    const share = shareAt(cash.shares, `${m}-01`).owner;
    const flow = flowOf(list, cash.shares, ota);
    return { month: monthName(m), ...flow, percent: r.category === 'Pemilik' ? share : 100 - share, due: r.category === 'Pemilik' ? flow.owner : flow.management };
  }
  const account = (p) => (p.bank ? `${p.bank} ${p.number}, ${p.holder}` : p.kind === 'kas' ? (p.holder ? `Dipegang ${p.holder}` : 'Cash') : p.kind === 'ota' ? '' : 'Rekening belum diisi');
  const editable = (r) => r.source === 'catatan' && !(r.ownerSide && (r.kind === 'bagi' || r.kind.startsWith('titip'))) && ['keluar', 'pindah', 'setor', 'bagi', 'titip', 'titip_kembali', 'titip_pakai', 'masuk'].includes(r.kind);

  const leave = () => !page.unsaved || confirm('Isian belum disimpan. Buka yang lain?');
  function show(subject) {
    if (!leave()) return;
    form = subject;
    editing = null;
    adding = false;
    flash = failure = '';
    scrollTo({ top: 150, behavior: 'smooth' });
  }
  function begin() {
    payFor = null;
    adding = true;
    flash = failure = '';
  }
  function edit(r) {
    if (!leave()) return;
    editing = r;
    form = null;
    adding = false;
    flash = failure = '';
    scrollTo({ top: 150, behavior: 'smooth' });
  }
  function saved(latest, message, on) {
    cash = latest;
    form = editing = null;
    flash = message;
    if (on && (!range[0] || on < range[0] || on > range[1])) {
      if (mode === 'Custom') mode = 'Bulanan';
      whole = false;
      month = on.slice(0, 7);
    }
  }
  function reload() {
    form = editing = null;
    load();
  }
  async function remove(r) {
    if (!confirm(`Hapus catatan "${title(r)}"?${r.kind === 'cair' ? ' Uangnya kembali tertahan di OTA.' : ''}`)) return;
    failure = flash = '';
    const { status, data } = await api('DELETE', `/api/property/${property.id}/transaksi/${r.id}`, { version: r.version });
    if (status === 200) saved(data.cash, 'Catatan dihapus.');
    else ({ failure } = explain(status, data));
  }
</script>

{#snippet more(r)}
  <div class="more">
    {#if r.kind === 'booking' && r.gross > r.amount}<p>Harga {rupiah.format(r.gross)}, komisi {r.category} {rupiah.format(r.gross - r.amount)}</p>{/if}
    {#if r.kind === 'cair'}
      {@const linked = (r.paid ?? []).reduce((n, b) => n + b.amount, 0)}{@const gross = (r.paid ?? []).reduce((n, b) => n + b.total, 0)}
      <dl class="sum">
        {#if r.paid && linked === r.amount}<dt>{r.paid.length} booking, harga kotor</dt><dd>{rupiah.format(gross)}</dd>{#if gross !== linked}<dt>Komisi OTA</dt><dd>− {rupiah.format(gross - linked)}</dd>{/if}{/if}
        <dt>Ditarik dari {ota(r.fromId)}</dt><dd>{rupiah.format(r.amount)}</dd>
        {#if r.cut + r.fee}<dt>{r.cut + r.fee > 0 ? 'Biaya' : 'Diterima lebih'}</dt><dd>{r.cut + r.fee > 0 ? '− ' : ''}{rupiah.format(Math.abs(r.cut + r.fee))}</dd>{/if}
        <dt class="end">Diterima</dt><dd class="end">{rupiah.format(r.amount - r.fee - r.cut)}</dd>
      </dl>
      {#if r.paid}
        <div class="paid">
          <p class="head"><span>Check-in</span><span>Tamu</span><span>Kotor</span><span>Cair</span></p>
          {#each r.paid as b}<p><span>{day(b.startOn)}</span><span>{b.guest || 'Tamu'}{#if b.code}<small>{b.code}</small>{/if}</span><span>{rupiah.format(b.total)}</span><span>{rupiah.format(b.amount)}</span></p>{/each}
          {#if linked !== r.amount}<p><span></span><span>Tanpa booking</span><span></span><span>{rupiah.format(r.amount - linked)}</span></p>{/if}
        </div>
      {:else}<p>Booking yang cair belum ditandai.</p>{/if}
    {/if}
    {#if r.kind === 'bagi'}
      {@const b = basis(r)}
      {#if b}
        <dl class="sum">
          <dt class="note">Hitungan {b.month}</dt>
          <dt>Pendapatan kotor</dt><dd>{rupiah.format(b.gross)}</dd>
          <dt>Dipotong OTA</dt><dd>{b.ota ? '− ' : ''}{rupiah.format(b.ota)}</dd>
          <dt>OPEX</dt><dd>{b.opex ? '− ' : ''}{rupiah.format(b.opex)}</dd>
          <dt>Hasil dibagi</dt><dd>{rupiah.format(b.result)}</dd>
          <dt class="end">Hak {r.category.toLowerCase()} {b.percent.toLocaleString('id-ID')}%</dt><dd class="end">{rupiah.format(b.due)}</dd>
          {#if Math.abs(r.amount - b.due) > 1}<dt class="note">Yang ditransfer berbeda {rupiah.format(Math.abs(r.amount - b.due))}. Bisa karena biaya yang tercatat di bulan lain, atau transfernya bukan untuk satu bulan ini saja.</dt>{/if}
        </dl>
      {/if}
    {/if}
    {#if r.kind !== 'cair' && r.fee}<p>Biaya {rupiah.format(r.fee)} {r.feeAdded ? 'ditambahkan ke nominal' : 'dipotong dari yang diterima'}, diterima {rupiah.format(r.amount - r.fee)}</p>{/if}
    {#if ['bayar', 'kembali'].includes(r.kind) && r.description}<p>{r.description}</p>{/if}
    {#if r.sender}<p>Pengirim {r.sender}</p>{/if}
    {#if lacksPocket(r)}<p>Belum disebut dibayar dari dompet mana, jadi saldo belum berkurang.</p>{/if}
    {#if !r.counted && !r.future}<p>Sebelum mulai pencatatan, jadi tidak mengubah saldo.</p>{/if}
    <p class="acts">
      {#if r.proof}<a class="link" href="/api/foto/{r.proof}" target="_blank" rel="noopener">Lihat nota</a>{/if}
      {#if r.source === 'kegiatan'}<a class="link" href="{home}/kegiatan" onclick={(e) => open(e, `${home}/kegiatan`)}>Ubah di Kegiatan</a>
      {:else if r.source === 'booking'}<a class="link" href="{home}/booking" onclick={(e) => open(e, `${home}/booking`)}>Ubah di Booking</a>
      {:else}{#if editable(r)}<button type="button" class="link" onclick={() => edit(r)}>Ubah</button>{/if}
        {#if !['penyesuaian', 'kembali'].includes(r.kind)}<button type="button" class="link" onclick={() => remove(r)}>Hapus</button>{/if}{/if}
    </p>
  </div>
{/snippet}

{#snippet entry(r, side)}
  {@const n = deltaOf(r, mine)}
  <button type="button" class={['entry', side]} aria-expanded={opened === key(r)} onclick={() => (opened = opened === key(r) ? '' : key(r))}>
    <span class="what">{title(r)}{#if r.kind === 'keluar' && r.category !== title(r)}<small>{r.payer === 'Pemilik' ? 'Investasi pemilik' : r.category}</small>{/if}</span>
    <b>{side === 'pindah' ? '' : side === 'masuk' ? '+ ' : '− '}{rupiah.format(side === 'pindah' ? r.amount - r.fee - r.cut : Math.abs(n))}</b>
    <span class="path">{#if side === 'pindah'}<em>Pindah kas</em>{:else}<em class="narrow">{side === 'masuk' ? 'Masuk' : 'Keluar'}</em>{/if}{path(r).join(' → ')}</span>
    {#if side === 'masuk' && r.kind === 'cair' && r.fee + r.cut}<small>ditarik {rupiah.format(r.amount)}</small>{:else if side === 'pindah' && r.fee}<small>biaya {rupiah.format(r.fee)}</small>{:else if lacksProof(r)}<small class="warn">Belum ada nota</small>{/if}
  </button>
{/snippet}

{#snippet column(d, side)}
  {@const list = cut(d[side], d.on)}
  <div class={['side', side, !d[side].length && 'none']}>
    {#each list as r (key(r))}{@render entry(r, sideOf(r, mine))}{#if opened === key(r)}{@render more(r)}{/if}{/each}
    {#if list.length < d[side].length}<button type="button" class="link rest" onclick={() => (full = new Set([...full, d.on]))}>{d[side].length - list.length} transaksi lagi</button>{/if}
  </div>
{/snippet}

<section>
  <div class="title"><h2>Pencatatan Arus Kas</h2>
    {#if cash?.startedOn && !form && !editing && !adding}<button type="button" class="gold" onclick={begin}>Catat transaksi</button>{/if}</div>
  {#if error}
    <p class="notice gap" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if cash}
    {#if !cash.startedOn && !form}
      <div class="notice gap start"><p>Isi dulu tanggal mulai pencatatan dan saldo awal tiap dompet di Profile. Transaksi lama tidak perlu dicatat satu per satu.</p><a class="gold" href={home} onclick={(e) => open(e, home)}>Buka Dompet di Profile</a></div>
    {/if}
    {#if cash.startedOn && !pockets.some((p) => p.party === 'manajemen' && p.active)}<p class="notice gap">Belum ada dompet manajemen. <a href={home} onclick={(e) => open(e, home)}>Buat dompetnya di Profile</a></p>{/if}

    {#if form}<div class="gap">{#key form}<CashForm subject={form} {property} onSaved={saved} onReload={reload} onCancel={() => (form = null)} />{/key}</div>
    {:else if cash.startedOn && (editing || adding)}<div class="gap">{#key editing}<CashQuick row={editing} {payFor} {cash} {property} onSaved={saved} onReload={reload} onCancel={() => { editing = null; adding = false; }} />{/key}</div>{/if}
    {#if flash}<p class="flash" role="status">{flash}</p>{/if}
    {#if failure}<p class="warn flash" role="alert">{failure} <button type="button" class="link" onclick={reload}>Muat data terbaru</button></p>{/if}

    {#if cash.startedOn}
      <div class="now"><b>Sekarang</b>
        {#if due}<span>{due.amount < 0 ? 'Harus ditransfer ke pemilik' : 'Tagihan ke pemilik'} <b class={due.amount > 0 ? 'warn' : ''}>{rupiah.format(Math.abs(due.amount))}</b>{#if due.since}<small>sejak {day(due.since)}, {age(due.since)} hari</small>{:else if due.amount}<small>{due.amount > 0 ? 'belum disetor pemilik' : 'bagi hasil yang belum dibayar'}</small>{/if}</span>
        {:else}<span class="soft">Tagihan ke pemilik belum bisa dihitung, isi persentase bagi hasil di PKS dulu</span>{/if}
        {#if funds}<span class={funds < 0 ? 'warn' : ''}>{funds > 0 ? 'Sisa investasi pemilik' : 'Belanja pemilik belum diganti'} <b>{rupiah.format(Math.abs(funds))}</b></span>{/if}
        {#if soon}<span>Tamu belum check-in <b>{rupiah.format(soon)}</b></span>{/if}
        <span class="acts">{#if due}<button type="button" class="link" aria-expanded={dueOpen} onclick={() => (dueOpen = !dueOpen)}>{dueOpen ? 'Tutup rincian tagihan' : 'Rincian tagihan'}</button>{/if}
          <button type="button" class="link" aria-expanded={detail} onclick={() => (detail = !detail)}>{detail ? 'Tutup rincian dompet' : 'Rincian dompet'}</button></span>
      </div>
      {#if dueOpen && due}
        <dl class="bill">
          {#if due.opening}<dt>Tagihan awal per {day(cash.startedOn)}</dt><dd>{rupiah.format(due.opening)}</dd>{/if}
          <dt>Diterima pemilik dari OTA</dt><dd>{rupiah.format(due.ota)}</dd>
          {#if due.guests}<dt>Diterima pemilik dari tamu langsung</dt><dd>{rupiah.format(due.guests)}</dd>{/if}
          {#if due.shared}<dt>Bagi hasil yang sudah kita transfer</dt><dd>{rupiah.format(due.shared)}</dd>{/if}
          {#if due.spent}<dt>OPEX yang dibayar pemilik</dt><dd>− {rupiah.format(due.spent)}</dd>{/if}
          <dt>Hak bagi hasil pemilik</dt><dd>{due.owner ? '− ' : ''}{rupiah.format(due.owner)}</dd>
          <dt>Sudah disetor pemilik</dt><dd>{due.paid ? '− ' : ''}{rupiah.format(due.paid)}</dd>
          <dt class="end">{due.amount < 0 ? 'Harus ditransfer ke pemilik' : 'Sisa tagihan'}</dt><dd class="end">{rupiah.format(Math.abs(due.amount))}</dd>
          {#if due.amount > 0 && !due.opening}<dt class="note">Terdiri dari OPEX {rupiah.format(due.opex)} dan hak manajemen {rupiah.format(due.management)}. Cocokkan dengan akun OTA sebelum menagih.</dt>{/if}
        </dl>
      {/if}
      {#if detail}
        <div class="detail">
          {#each groups as g (g.name)}{#each g.list.filter((p) => p.active || p.balance) as p (p.id)}
            <div class="pocket"><p>{p.name}{#if account(p)}<span class="soft">{account(p)}</span>{/if}</p><b class={p.balance < 0 ? 'warn' : ''}>{rupiah.format(p.balance)}</b>
              <p class="acts"><button type="button" class="link" aria-label="Sesuaikan saldo {p.name}" onclick={() => show(p)}>Sesuaikan saldo</button></p></div>
          {/each}{/each}
          {#if !groups.find((g) => g.key === 'ota').list.length}<p class="soft none">Dompet OTA muncul otomatis setelah listing OTA yang cair ke manajemen diisi di Profile.</p>{/if}
          <p class="add"><a class="link" href={home} onclick={(e) => open(e, home)}>Atur dompet di Profile</a><span class="soft">Saldo dihitung sejak {day(cash.startedOn)}</span></p>
        </div>
      {/if}

      <div class="period">
        <div class="kinds" role="group" aria-label="Periode">{#each [...Object.keys(STEPS), 'Custom'] as k (k)}<button type="button" class={mode === k ? 'on' : ''} aria-pressed={mode === k} onclick={() => setMode(k)}>{k}</button>{/each}</div>
        {#if mode === 'Custom'}
          <div class="dates"><label>Dari <input type="date" bind:value={from} max={until || undefined} /></label><label>Sampai <input type="date" bind:value={until} min={from || undefined} /></label></div>
        {:else}
          <div class="nav"><button type="button" class="link" disabled={!canBack} onclick={() => move(-1)}>Sebelumnya</button><b aria-live="polite">{spanName}</b><button type="button" class="link" disabled={!canNext} onclick={() => move(1)}>Berikutnya</button></div>
        {/if}
        <select bind:value={pocket} aria-label="Dompet"><option value={null}>Semua dompet</option>{#each pockets as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select>
      </div>

      {#if wrong}<p class="warn flash" role="alert">Isi kedua tanggal, dan "Dari" tidak boleh setelah "Sampai".</p>
      {:else}
        {#if mode !== 'Custom'}<CashMonths {bars} selected={whole ? '' : month} ota={pocket === null} onChoose={choose} />{/if}

        <h3>{rangeName}</h3>
        <div class="strip" style:--n={places.length}>
          {#each places as p (p.name)}
            <div class={p.main ? 'main' : ''}><p class="soft">{p.name}</p><b class={p.close < 0 ? 'warn' : p.ota ? 'ota' : ''}>{p.close === null ? '-' : rupiah.format(p.close)}</b><p class="soft">{p.open === null ? 'belum ada catatan' : `awal ${rupiah.format(p.open)}`}</p></div>
          {/each}
        </div>
        {#if position.close !== null}<p class="soft asof">Posisi {range[1] >= cash.today ? 'hari ini' : `akhir ${day(range[1])}`}{range[0] < cash.startedOn ? `, awal dihitung dari mulai pencatatan ${day(cash.startedOn)}` : ''}</p>{/if}

        <div class="tools">
          <div class="kinds small" role="group" aria-label="Jenis transaksi">{#each [{ key: '', label: 'Semua' }, ...FLOWS] as f (f.key)}<button type="button" class={type === f.key ? 'on' : ''} aria-pressed={type === f.key} onclick={() => (type = f.key)}>{f.label}</button>{/each}</div>
          <input type="search" bind:value={search} placeholder="Cari keterangan atau kategori" aria-label="Cari" autocomplete="off" />
          {#each checks as c (c.id)}<button type="button" class={['check', only === c.id && 'on']} aria-pressed={only === c.id} onclick={() => (only = only === c.id ? '' : c.id)}>{c.n} {c.label}</button>{/each}
        </div>

        <div class="line-list">
          <div class="day head"><div class="side masuk"><span>Uang masuk</span> <b class="in">{rupiah.format(sums.masuk)}</b></div><div class="spine"><span class="soft">Isi dompet</span><b>{position.open === null ? '-' : rupiah.format(position.open)}</b><span class="soft">awal</span></div><div class="side keluar"><span>Uang keluar</span> <b class="out">{rupiah.format(sums.keluar)}</b></div></div>
          {#each days as d (d.on)}
            <div class="day">{@render column(d, 'masuk')}
              <div class="spine"><span class="date">{part(d.on, whole || mode === 'Custom' ? { day: 'numeric', month: 'short', year: '2-digit' } : { day: 'numeric', month: 'short' })}</span><b class={d.left < 0 ? 'warn' : ''}>{rupiah.format(d.left)}</b></div>
              {@render column(d, 'keluar')}</div>
          {:else}<p class="soft none">{rest.length ? 'Belum ada uang yang masuk atau keluar dompet di pilihan ini.' : 'Tidak ada transaksi di pilihan ini.'}</p>{/each}
        </div>

        {#if rest.length}
          <h3>Belum mengubah dompet</h3>
          <div class="others">
            {#each filtering || allRest ? rest : rest.slice(0, REST) as r (key(r))}
              <button type="button" class="other" aria-expanded={opened === key(r)} onclick={() => (opened = opened === key(r) ? '' : key(r))}>
                <span class="date">{part(r.doneOn, { day: 'numeric', month: 'short' })}</span><span class="what">{title(r)}</span><span class={['path', (lacksPocket(r) || r.noRate) && 'warn']}>{reason(r)}{r.noRate ? ', komisi belum diisi' : ''}</span><b>{rupiah.format(r.amount)}</b>
              </button>
              {#if opened === key(r)}{@render more(r)}{/if}
            {/each}
            {#if !filtering && rest.length > REST}<button type="button" class="link rest" aria-expanded={allRest} onclick={() => (allRest = !allRest)}>{allRest ? 'Ringkas lagi' : `Lihat semua, ${rest.length} transaksi`}</button>{/if}
          </div>
        {/if}
      {/if}
    {/if}
  {/if}
</section>

<style>
  .gap { margin-top: 16px; }
  .link { font-size: 14px; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .start { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 24px; }
  .start p { flex: 1 1 320px; }
  .strip { display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); margin-top: 12px; }
  .strip div { min-width: 0; padding: 2px 20px; border-left: 1px solid #3b4240; }
  .strip div:first-child { padding-left: 0; border: 0; }
  .strip b { display: block; font-size: 22px; font-weight: 600; line-height: 1.35; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .strip b:not(.warn) { color: #f0d99f; }
  .bill { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 6px 18px; max-width: 560px; margin: 4px 0 10px; padding: 12px 0; font-size: 14px; border-top: 1px solid #2b3231; border-bottom: 1px solid #2b3231; }
  .bill dt { color: #d4cfc3; }
  .bill dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; }
  .bill .end { padding-top: 8px; font-weight: 600; color: #f0d99f; border-top: 1px solid #2b3231; }
  .bill .note { grid-column: 1 / -1; font-size: 13px; color: #b5b0a4; }
  .detail { padding: 2px 0 6px; border-top: 1px solid #2b3231; border-bottom: 1px solid #2b3231; }
  .pocket { display: grid; grid-template-columns: minmax(0, 1fr) auto 250px; gap: 4px 18px; align-items: center; min-height: 42px; padding: 5px 0; font-size: 14px; border-bottom: 1px solid #1f2625; overflow-wrap: anywhere; }
  .pocket span { margin-left: 10px; }
  .pocket b { font-weight: 600; white-space: nowrap; text-align: right; font-variant-numeric: tabular-nums; }
  .acts { display: flex; flex-wrap: wrap; gap: 4px 16px; }
  .add { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 18px; padding: 10px 0 4px; }
  .flash { margin-top: 12px; font-size: 14px; }
  .flash:not(.warn) { color: #ebcd88; }
  .tools { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin: 16px 0 10px; }
  .tools :is(select, input) { height: 38px; padding: 0 10px; font: inherit; font-size: 14px; color: #f6f0e5; background: #0c1110; border: 1px solid #55502f; border-radius: 8px; }
  .tools input { flex: 1 1 190px; min-width: 0; max-width: 280px; appearance: none; }
  .check { min-height: 34px; padding: 0 12px; font-size: 13px; color: #ffb499; border: 1px solid #6e4a3a; border-radius: 99px; }
  .check.on { background: #3a251d; }
  .date, .path { font-size: 13px; color: #b5b0a4; }
  .what, .path { min-width: 0; overflow-wrap: anywhere; }
  .what small { margin-left: 8px; font-size: 13px; color: #b5b0a4; }
  .more { display: grid; gap: 4px; padding: 4px 8px 12px; font-size: 13px; color: #d4cfc3; }
  .more .acts { margin-top: 4px; }
  .kinds { display: inline-flex; flex-wrap: wrap; padding: 3px; background: #0b1011; border: 1px solid #3b4240; border-radius: 10px; }
  .kinds button { min-height: 36px; padding: 0 16px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .kinds .on { color: #211a0b; background: #cfa953; }
  .sum { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 4px 18px; max-width: 460px; margin: 0; }
  .sum dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; }
  .sum .end { padding-top: 4px; font-weight: 600; color: #f0d99f; border-top: 1px solid #2b3231; }
  .sum .note { grid-column: 1 / -1; color: #b5b0a4; }
  .paid { max-width: 640px; margin-top: 8px; }
  .paid p { display: grid; grid-template-columns: 82px minmax(0, 1fr) 92px 92px; gap: 8px; padding: 5px 0; border-top: 1px solid #1f2625; font-variant-numeric: tabular-nums; }
  .paid .head { color: #b5b0a4; }
  .paid span:nth-child(n + 3) { text-align: right; }
  .paid small { margin-left: 8px; font-size: 12px; color: #b5b0a4; }
  .none { padding: 14px 0; }
  .title { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 20px; }
  h3 { margin-top: 26px; }
  .now { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 24px; margin-top: 14px; padding: 8px 0; font-size: 14px; color: #d4cfc3; border-top: 1px solid #2b3231; border-bottom: 1px solid #2b3231; }
  .now b { font-weight: 600; color: #f6f0e5; font-variant-numeric: tabular-nums; }
  .now b.warn { color: #ffb499; }
  .now small { margin-left: 6px; font-size: 13px; color: #b5b0a4; }
  .now .acts { margin-left: auto; }
  .now .link { min-height: 32px; }
  .period { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 18px; margin-top: 20px; }
  .period select { flex: 1 1 126px; width: 0; max-width: 200px; margin-left: auto; }
  .period :is(select, input) { height: 38px; padding: 0 10px; font: inherit; font-size: 14px; color: #f6f0e5; color-scheme: dark; background: #0c1110; border: 1px solid #55502f; border-radius: 8px; }
  .dates, .nav { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; font-size: 14px; }
  .nav b { min-width: 126px; text-align: center; font-weight: 600; }
  .nav .link { min-height: 38px; }
  .nav .link:disabled { color: #6f716c; text-decoration: none; cursor: default; }
  .strip b.ota:not(.warn) { color: #e9b98a; }
  .strip .main b { font-size: 24px; }
  .asof { margin-top: 8px; }
  .kinds.small button { min-height: 32px; padding: 0 12px; font-size: 13px; }
  .day { display: grid; grid-template-columns: minmax(0, 1fr) 146px minmax(0, 1fr); }
  .side { min-width: 0; padding: 6px 0; border-top: 1px solid #1f2625; }
  .side.masuk { padding-right: 14px; }
  .side.keluar { padding-left: 14px; }
  .spine { display: flex; flex-direction: column; align-items: center; padding: 12px 4px; font-size: 13px; background: #11181a; border-inline: 2px solid #8b7a4e; }
  .spine b { font-size: 14px; font-weight: 600; font-variant-numeric: tabular-nums; }
  .head .side { display: flex; align-items: baseline; justify-content: space-between; gap: 6px 12px; align-self: end; padding-block: 10px; font-size: 14px; border: 0; }
  .head b { font-size: 17px; font-weight: 600; font-variant-numeric: tabular-nums; }
  .head .spine b { font-size: 14px; }
  .in, .entry.masuk b { color: #a9d6a5; }
  .out, .entry.keluar b { color: #f0a58a; }
  .entry { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 1px 12px; width: 100%; padding: 6px 8px; font-size: 14px; text-align: left; color: inherit; border-radius: 8px; }
  :is(.entry, .other):hover { background: rgb(216 174 82 / 0.06); }
  .entry b, .other b { font-weight: 600; text-align: right; white-space: nowrap; font-variant-numeric: tabular-nums; }
  .entry.pindah b { color: #d9c999; }
  .entry > small { font-size: 12px; text-align: right; color: #b5b0a4; }
  .entry > small.warn { color: #ffb499; }
  .path em { display: inline-block; margin-right: 8px; padding: 0 7px; font-size: 12px; font-style: normal; line-height: 18px; color: #ebcd88; border: 1px solid #6b5a2b; border-radius: 99px; }
  .path em.narrow { display: none; }
  .rest { min-height: 36px; padding: 0 8px; }
  .other { display: grid; grid-template-columns: 62px minmax(0, 1.3fr) minmax(0, 1fr) 130px; gap: 14px; align-items: center; width: 100%; min-height: 40px; padding: 5px 2px; font-size: 14px; text-align: left; color: #d4cfc3; border-top: 1px solid #1f2625; }
  .other .warn { color: #ffb499; }
  .others { margin-top: 8px; }
  @media (max-width: 760px) {
    .strip { grid-template-columns: 1fr 1fr; gap: 14px 0; }
    .strip div:nth-child(odd) { padding-left: 0; border: 0; }
    .strip b, .strip .main b { font-size: 18px; }
    .pocket { grid-template-columns: minmax(0, 1fr) auto; padding: 8px 0; }
    .pocket span { display: block; margin: 0; }
    .pocket .acts { grid-column: 1 / -1; }
    .now .acts { margin-left: 0; }
    .kinds { display: flex; width: 100%; }
    .kinds button, .kinds.small button { flex: 1 1 auto; padding: 0 6px; font-size: 13px; }
    .period select { flex: 1 1 100%; max-width: none; margin: 0; }
    .nav { width: 100%; justify-content: space-between; }
    .day { grid-template-columns: minmax(0, 1fr); margin-top: 8px; }
    .spine { flex-direction: row; justify-content: space-between; order: -1; padding: 7px 10px; border: 0; border-left: 2px solid #8b7a4e; }
    .side.masuk, .side.keluar { padding: 2px 0; border: 0; }
    .side.none { display: none; }
    .path em.narrow { display: inline-block; color: #f0a58a; border-color: #6e4a3a; }
    .entry.masuk em.narrow { color: #a9d6a5; border-color: #35513a; }
    .other { grid-template-columns: 52px minmax(0, 1fr) auto; gap: 2px 10px; padding: 8px 0; }
    .other .path { grid-column: 2; }
    .other b { grid-area: 1 / 3 / span 2; }
    .paid p { grid-template-columns: 78px minmax(0, 1fr) 92px; }
    .paid span:nth-child(3) { display: none; }
    .paid small { display: block; margin: 0; }
    .tools input { flex: 1 1 140px; max-width: none; }
    .tools input, .period :is(select, input) { font-size: 16px; }
  }
</style>
