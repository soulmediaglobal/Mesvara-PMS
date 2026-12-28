<!-- Tab Booking: ringkasan, kalender 2 mingguan, kalender tiga bulan, isi tanggal yang dipilih, booking tamu, dan blokir tanggal. -->
<script>
  import { tick, untrack } from 'svelte';
  import { addMonths, between, monthOf, shift, slotsOf } from './bookingStats.js';
  import BookingBoard from './BookingBoard.svelte';
  import BookingCalendar from './BookingCalendar.svelte';
  import BookingSummary from './BookingSummary.svelte';
  import CancelForm from './CancelForm.svelte';
  import DateRange from './DateRange.svelte';
  import SaveBar from './SaveBar.svelte';
  import { edits, reads } from './access.svelte.js';
  import { api, compareBase, day, explain, otaNet, page, percent, priceRows, problem, readNumber, readPercent, rupiah, thousands, today } from './shared.js';

  let { property, home, open } = $props();
  let may = $derived(edits('booking'));
  let whole = $derived(reads('booking')); // tanpa ini hanya jadwal dan nama tamu

  const RATES = { harian: 'Harian', mingguan: 'Mingguan', bulanan: 'Bulanan', tahunan: 'Tahunan', special: 'Special price' };
  // Jenis sewa di form. unfit tampil kalau lamanya tidak pas, jadi harganya tidak bisa dihitung.
  const TYPES = [
    { key: 'harian', unfit: 'Isi tanggal dulu' },
    { key: 'mingguan', unfit: 'Kelipatan 7 malam' },
    { key: 'bulanan', unfit: 'Kelipatan 1 bulan', months: 1 },
    { key: 'tahunan', unfit: 'Kelipatan 1 tahun', months: 12 },
  ];

  let on = $state(today()); // tanggal yang dipilih. Ringkasan dan daftar pembatalan mengikuti tanggal ini
  let center = $state(monthOf(today())); // bulan di tengah kalender
  let from = $state(today()); // hari pertama di kalender 2 mingguan
  let loaded = ['', '']; // rentang booking yang sudah diambil
  let list = $state.raw(null);
  let reasons = $state.raw([]);
  let picked = $state(null);
  let error = $state('');
  let flash = $state('');

  let cancelling = $state(false);
  let form = $state(null);
  let original = $state.raw(null); // booking yang sedang diubah
  let before = $state('');
  let quotes = $state.raw([]);
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let changed = $derived(!!form && JSON.stringify(form) !== before);

  $effect(() => {
    page.unsaved = changed;
    return () => (page.unsaved = false);
  });

  const url = (id) => `/api/property/${property.id}/booking${id ? `/${id}` : ''}?dari=${loaded[0]}&sampai=${loaded[1]}`;
  let asked = 0;
  async function load() {
    const now = ++asked;
    error = '';
    const { status, data } = await api('GET', url());
    if (now !== asked) return;
    if (status === 200) ({ bookings: list, reasons } = data);
    else error = problem(status);
  }
  /** Mengambil booking untuk kedua kalender, 6 bulan di chart, dan satu tahun penuh dari tanggal yang dipilih. */
  function refresh() {
    const months = [addMonths(center, -1), addMonths(center, 2), addMonths(monthOf(on), -4), addMonths(monthOf(on), 2), from, shift(from, 14), `${on.slice(0, 4)}-01-01`, `${Number(on.slice(0, 4)) + 1}-01-01`].sort();
    if (list && loaded[0] <= months[0] && months.at(-1) <= loaded[1]) return;
    loaded = [months[0], months.at(-1)];
    load();
  }
  function pick(date) {
    on = date;
    if (between(addMonths(center, -1), date) < 0 || date >= addMonths(center, 2)) center = monthOf(date);
    if (date < from || date >= shift(from, 14)) from = date;
    const here = active.filter((b) => b.startOn <= date && date < b.endOn);
    picked = here.length === 1 ? here[0].id : null;
    refresh();
  }
  function moveTo(month) {
    center = month;
    pick(month === monthOf(today()) ? today() : month);
  }

  function moveBoard(date) {
    from = date;
    pick(date);
  }
  let detail = $state();
  /** Datanya ada di bawah kedua kalender, jadi halamannya digulir ke sana. */
  async function openBooking(id) {
    cancelling = false;
    picked = id;
    await tick();
    detail?.scrollIntoView({ behavior: 'smooth', block: 'center' });
  }

  let active = $derived((list ?? []).filter((b) => !b.cancelled));
  let cancelled = $derived((list ?? []).filter((b) => b.cancelled && b.startOn < addMonths(monthOf(on), 1) && b.endOn > monthOf(on)));
  let slots = $derived(slotsOf(property));
  refresh();
  const roomName = (id) => (id === null ? 'Utuh' : (property.roomList.find((r) => r.id === id)?.name ?? 'Kamar'));
  // Yang bisa disewa sesuai cara sewa, ditambah yang dipakai booking yang sedang diubah.
  let units = $derived.by(() => {
    const ids = priceRows(property).map((r) => r.roomId);
    if (original && !ids.includes(original.roomId)) ids.push(original.roomId);
    return ids;
  });
  const title = (b) => (b.kind === 'blokir' ? b.reason : b.guestName);
  /** Isi tanggal yang dipilih: yang menginap atau diblokir, yang check-out, dan yang masih kosong. */
  let rows = $derived.by(() => {
    const here = active.filter((b) => b.startOn <= on && on < b.endOn);
    const leaving = active.filter((b) => b.kind === 'tamu' && b.endOn === on);
    const free = priceRows(property).map((r) => r.roomId).filter((id) => !here.some((b) => b.roomId === id || b.roomId === null || id === null));
    const status = (b) => (b.kind === 'blokir' ? 'Diblokir' : b.startOn === on ? 'Check-in' : 'Menginap');
    return [
      ...leaving.map((b) => ({ key: `out${b.id}`, b, status: 'Check-out' })),
      ...here.map((b) => ({ key: b.id, b, status: status(b) })),
      ...free.map((id) => ({ key: `free${id}`, id, status: 'Kosong' })),
    ];
  });
  let sel = $derived((list ?? []).find((b) => b.id === picked));

  let nights = $derived(form?.startOn && form.endOn ? between(form.startOn, form.endOn) : 0);
  // Booking lama memakai harga konfigurasi yang sudah tersimpan selama asal, kamar, dan tanggalnya tidak diubah.
  let sameBasis = $derived(!!original && form?.listingId === original.listingId && form.roomId === original.roomId && form.startOn === original.startOn && form.endOn === original.endOn);
  let prices = $derived(Object.fromEntries(quotes.map((q) => [q.rate, sameBasis && q.rate === original.rate ? original.configTotal : q.total])));
  let config = $derived(prices[form?.rate] ?? null);
  let typed = $state(false); // totalnya diketik sendiri, jadi tidak ditimpa harga konfigurasi
  let counting = $state(false);
  let clash = $state('');

  const roomLabel = (l) => (l.roomId === null ? 'Utuh' : roomName(l.roomId));
  let listings = $derived(property.profile.listings.filter((l) => l.active || l.id === original?.listingId));
  let listing = $derived(property.profile.listings.find((l) => l.id === form?.listingId));
  let direct = $derived(form?.kind === 'tamu' && form.listingId === null && form.source === 'Langsung');
  let commission = $derived(form?.kind === 'tamu' && !direct ? readPercent(form.commission) : null);

  /** Asal booking menentukan yang disewa, harga, dan komisinya. */
  function setOrigin(value) {
    const l = listings.find((x) => String(x.id) === value);
    if (l && l.id === original?.listingId) Object.assign(form, { listingId: l.id, source: original.source, roomId: original.roomId, payOwner: original.payOwner, commission: original.commission === null ? '' : percent(original.commission) });
    else if (l) Object.assign(form, { listingId: l.id, payOwner: l.payOwner, source: l.ota, roomId: l.roomId, commission: l.commission === null ? '' : percent(l.commission) });
    else {
      const old = value !== 'Langsung'; // booking lama yang belum terhubung ke listing
      Object.assign(form, { listingId: null, payOwner: old ? original.payOwner : false, source: value, commission: old && original.commission !== null ? percent(original.commission) : '' });
      if (!units.includes(form.roomId)) form.roomId = units[0] ?? null;
    }
  }
  /** Dari kalender di form. auto: dikosongkan karena menabrak, jadi bukan perubahan dari staf. */
  function setDates(startOn, endOn, auto = false) {
    const clean = !changed;
    form.startOn = startOn;
    if (form.kind === 'blokir') form.lastOn = endOn && shift(endOn, -1);
    else form.endOn = endOn;
    errors = { ...errors, startOn: undefined, endOn: undefined };
    if (auto && clean) before = JSON.stringify(form);
  }
  /** Ganti jenis sewa. Check-out ikut digeser kalau lamanya belum pas. */
  function setRate(type) {
    form.rate = type.key;
    if (!form.startOn || prices[type.key] !== undefined) return;
    if (type.key === 'mingguan') form.endOn = shift(form.startOn, 7);
    else if (type.months) form.endOn = addMonths(form.startOn, type.months);
  }
  function useConfig() {
    typed = false;
    form.total = config;
  }

  let quoting = 0;
  $effect(() => {
    if (!form) return;
    const { id, kind, roomId, listingId, startOn } = form;
    const endOn = kind === 'blokir' ? form.lastOn && shift(form.lastOn, 1) : form.endOn;
    const now = ++quoting;
    if (!startOn || !endOn || endOn <= startOn) {
      quotes = [];
      clash = '';
      counting = false;
      return;
    }
    counting = true;
    const wait = setTimeout(async () => {
      const { status, data } = await api('POST', `/api/property/${property.id}/hitung`, { id, roomId, listingId, startOn, endOn });
      if (now !== quoting) return;
      quotes = status === 200 ? data.quotes : [];
      clash = status === 200 ? data.clash : '';
      counting = false;
    }, 150);
    return () => clearTimeout(wait);
  });
  // Total mengikuti konfigurasi sampai staf mengetik angkanya sendiri.
  $effect(() => {
    if (form?.kind !== 'tamu' || counting || typed) return;
    const next = config;
    untrack(() => {
      if (form.total === next) return;
      const clean = !changed;
      form.total = next;
      if (clean) before = JSON.stringify(form); // total otomatis bukan perubahan dari staf
    });
  });

  function start(values, booking = null) {
    if (changed && !confirm('Isian belum disimpan. Buka yang lain?')) return;
    original = booking;
    quotes = [];
    clash = '';
    typed = values.kind === 'tamu' && !!booking && booking.total !== booking.configTotal;
    form = values;
    before = JSON.stringify(values);
    failure = flash = '';
    errors = {};
    scrollTo({ top: 150, behavior: 'smooth' });
  }
  const add = (roomId = units[0] ?? null, date = on) =>
    start({ id: 0, version: 0, kind: 'tamu', roomId, startOn: date, endOn: shift(date, 1), guestName: '', guestPhone: '', guests: null, listingId: null, source: 'Langsung', otaCode: '', payOwner: false, commission: '', rate: 'harian', total: null, notes: '' });
  const block = () => start({ id: 0, version: 0, kind: 'blokir', roomId: units[0] ?? null, startOn: on, lastOn: on, reason: 'Maintenance', notes: '' });
  function edit(b) {
    const { cancelled: _, configTotal: __, ...values } = b;
    if (b.kind === 'blokir') return start({ ...values, lastOn: shift(b.endOn, -1) }, b);
    // Special price dari versi lama jadi sewa harian dengan total ketikan.
    start({ ...values, source: b.source || 'Langsung', rate: b.rate === 'special' ? 'harian' : b.rate, commission: b.commission === null ? '' : percent(b.commission) }, b);
  }

  async function send(method, body, message) {
    if (saving) return;
    saving = true;
    failure = '';
    const { status, data } = await api(method, url(body.id), body);
    saving = false;
    if (status !== 200) {
      ({ failure, stale, errors } = explain(status, data));
      return;
    }
    asked++;
    list = data.bookings;
    form = null;
    cancelling = false;
    flash = message;
    picked = data.saved;
    if (method !== 'DELETE') {
      pick(body.startOn);
      picked = data.saved;
    }
  }
  function save(event) {
    event.preventDefault();
    if (commission === undefined) {
      errors = { commission: 'Isi 0 sampai 99,99.' };
      failure = 'Belum tersimpan. Periksa isian yang ditandai.';
      stale = false;
      return;
    }
    const body = form.kind === 'blokir' ? { ...form, endOn: form.lastOn ? shift(form.lastOn, 1) : '' } : { ...form, commission };
    send(form.id ? 'PUT' : 'POST', body, form.kind === 'blokir' ? 'Tanggal diblokir.' : 'Booking tersimpan.');
  }
  function cancel(b) {
    if (b.kind === 'tamu') cancelling = true;
    else if (confirm('Buka blokir tanggal ini?')) send('DELETE', { id: b.id, version: b.version }, 'Blokir dibuka.');
  }
  function reload() {
    form = null;
    failure = '';
    load();
  }
  let facts = $derived(!sel ? [] : sel.kind === 'blokir'
    ? [['Yang diblokir', roomName(sel.roomId)], ['Dari', day(sel.startOn)], ['Sampai', day(shift(sel.endOn, -1))]]
    : !whole ? [['Disewa', roomName(sel.roomId)], ['Check-in', day(sel.startOn)], ['Check-out', day(sel.endOn)], ['Lama', `${between(sel.startOn, sel.endOn)} malam`], ['Jumlah tamu', sel.guests ? `${sel.guests} orang` : '-']]
    : [['Disewa', roomName(sel.roomId)], ['Check-in', day(sel.startOn)], ['Check-out', day(sel.endOn)], ['Lama', `${between(sel.startOn, sel.endOn)} malam`], ['Nomor HP', sel.guestPhone || '-'],
       ['Jumlah tamu', sel.guests ? `${sel.guests} orang` : '-'], ['Asal', sel.source || '-'], ...(sel.otaCode ? [['Nomor booking OTA', sel.otaCode]] : []), ['Jenis sewa', RATES[sel.rate]],
       ['Total harga', sel.total ? rupiah.format(sel.total) : '-', sel.configTotal ? compareBase(sel.total, sel.configTotal, 'harga konfigurasi') : ''],
       ...(sel.source && sel.source !== 'Langsung' ? [['Komisi', sel.commission === null ? 'Belum diisi' : `${percent(sel.commission)}%`], ...(sel.commission === null ? [] : [['Uang bersih', rupiah.format(otaNet(sel.total, sel.commission))]])] : [['Sudah dibayar', rupiah.format(sel.paid), sel.cancelled || sel.paid >= sel.total ? '' : `Kurang ${rupiah.format(sel.total - sel.paid)}`]]),
       ...(sel.payOwner ? [['Cair ke', 'Pemilik']] : []), ...(sel.paidOut ? [['Uang OTA', 'Sudah dicairkan']] : []), ...(sel.cancelled ? [['Alasan batal', sel.cancelReason || '-'], ['Yang tetap diterima', sel.kept === null ? '-' : rupiah.format(sel.kept)]] : [])]);
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}
{#snippet clashNote()}{#if clash}<p class="warn gap" role="alert">{clash}</p>{/if}{/snippet}
{#snippet dates()}
  {@const blocking = form.kind === 'blokir'}
  {#key form}<DateRange {property} roomId={form.roomId} self={form.id} start={form.startOn} end={blocking ? form.lastOn && shift(form.lastOn, 1) : form.endOn} inclusive={blocking} seen={failure && clash ? `${failure}${clash}` : ''} {errors} onChange={setDates} />{/key}
{/snippet}
{#snippet unitField(label)}
  <label class="field"><span>{label}</span>
    <select bind:value={form.roomId} aria-invalid={errors.roomId ? 'true' : undefined}>{#each units as id (id)}<option value={id}>{id === null ? 'Utuh, seluruh property' : roomName(id)}</option>{/each}</select>{@render wrong('roomId')}</label>
{/snippet}

<section>
  <div class="top">
    <h2>Booking</h2>
    {#if may && property.rentMode && units.length && !form}<div class="buttons"><button type="button" class="edge" onclick={block}>Blokir tanggal</button><button type="button" class="gold" onclick={() => add()}>Catat booking</button></div>{/if}
  </div>
  {#if !property.rentMode}
    <p class="notice">Cara sewa belum dipilih, jadi kalendernya belum tahu apa saja yang disewakan.{#if edits('harga')}{' '}<a href="{home}/harga" onclick={(e) => open(e, `${home}/harga`)}>Buka Pengaturan Harga Sewa</a>{/if}</p>
  {:else if !units.length}
    <p class="notice">Belum ada kamar tidur. Tambahkan dulu di tab Ruangan dan Fasilitas.</p>
  {:else}
    {#if flash}<p class="flash" role="status">{flash}</p>{/if}
    {#if failure && !form && !cancelling}<p class="warn flash" role="alert">{failure} {#if stale}<button type="button" class="reload" onclick={reload}>Muat data terbaru</button>{/if}</p>{/if}

    {#if form}
      <form class="vf box" novalidate onsubmit={save}>
        <h3>{form.kind === 'blokir' ? (form.id ? 'Ubah blokir' : 'Blokir tanggal') : form.id ? `Ubah booking ${original.guestName}` : 'Booking baru'}</h3>
        {#if form.kind === 'blokir'}
          <div class="grid four">
            {@render unitField('Yang diblokir')}
            <label class="field"><span>Alasan</span><select bind:value={form.reason}>{#each reasons as r (r)}<option>{r}</option>{/each}</select>{@render wrong('reason')}</label>
            {@render dates()}
          </div>
          {@render clashNote()}
        {:else}
          <div class="grid four">
            <label class="field"><span>Asal booking</span>
              <select value={form.listingId === null ? form.source : String(form.listingId)} onchange={(e) => setOrigin(e.currentTarget.value)} aria-invalid={errors.source ? 'true' : undefined}>
                <option value="Langsung">Langsung</option>
                {#if original && original.listingId === null && original.source && original.source !== 'Langsung'}<option value={original.source}>{original.source}, belum terhubung ke listing</option>{/if}
                {#each listings as l (l.id)}<option value={String(l.id)}>{l.ota}, {roomLabel(l)}{l.active ? '' : ' (nonaktif)'}</option>{/each}
              </select>{@render wrong('source')}</label>
            {#if listing}
              <label class="field"><span>Disewa<em>&nbsp;(ikut listing)</em></span><input value={form.roomId === null ? 'Utuh, seluruh property' : roomName(form.roomId)} disabled aria-invalid={errors.roomId ? 'true' : undefined} />{@render wrong('roomId')}</label>
            {:else}{@render unitField('Disewa')}{/if}
            {@render dates()}
          </div>
          {#if !listings.length}<p class="soft gap">Belum ada listing OTA aktif, jadi asalnya baru bisa Langsung.{#if edits('profile')}{' '}<a class="reload" href={home} onclick={(e) => open(e, home)}>Tambahkan di tab Profile</a>{/if}</p>{/if}
          {@render clashNote()}
          <fieldset>
            <legend>Jenis sewa dan harga</legend>
            <div class="rates">
              {#each TYPES as type (type.key)}
                <label class={form.rate === type.key && 'on'}><input type="radio" name="jenis" value={type.key} checked={form.rate === type.key} onchange={() => setRate(type)} /><span>{RATES[type.key]}</span>
                  <b class={!prices[type.key] && 'none'}>{prices[type.key] ? rupiah.format(prices[type.key]) : prices[type.key] === null ? 'Harga belum diisi' : type.unfit}</b></label>
              {/each}
            </div>
            <div class="grid four money">
              <label class="field"><span>Total harga (Rp)</span>
                <input value={form.total ? thousands.format(form.total) : ''} inputmode="numeric" autocomplete="off" aria-invalid={errors.total ? 'true' : undefined} oninput={(e) => { typed = true; form.total = readNumber(e.currentTarget); }} />
                {#if form.total && config}<small class="compare">{compareBase(form.total, config, 'harga konfigurasi')}</small>
                {:else if !counting && !config}<small class="soft">{listing ? (form.rate === 'harian' ? `Harga weekday atau weekend ${form.source} belum diisi. Ketik totalnya.` : `Harga ${RATES[form.rate].toLowerCase()} ${form.source} belum ada di konfigurasi. Ketik totalnya.`) : prices[form.rate] === undefined ? 'Lamanya tidak pas dengan jenis sewa. Ketik totalnya.' : 'Base price-nya belum diisi. Ketik totalnya.'}</small>{/if}
                {@render wrong('total')}</label>
              {#if !direct}
                <label class="field"><span>Komisi {form.source} (%)</span><input bind:value={form.commission} inputmode="decimal" maxlength="6" autocomplete="off" aria-invalid={errors.commission ? 'true' : undefined} />
                  {#if commission === null}<small class="over">Komisi belum diisi</small>{/if}{@render wrong('commission')}</label>
                <label class="field"><span>Cair ke</span><select bind:value={form.payOwner}><option value={false}>Manajemen</option><option value={true}>Pemilik</option></select></label>
                <p class="net"><span class="soft">Uang bersih setelah komisi</span><b>{form.total && commission != null ? rupiah.format(otaNet(form.total, commission)) : '-'}</b></p>
              {/if}
              {#if typed && config && form.total !== config}<button type="button" class="edge use" onclick={useConfig}>Pakai harga konfigurasi {rupiah.format(config)}</button>{/if}
            </div>
            {@render wrong('rate')}
          </fieldset>
          <div class={['grid', 'guest', direct ? 'three' : 'four']}>
            <label class="field"><span>Nama tamu</span><input bind:value={form.guestName} maxlength="120" autocomplete="off" aria-invalid={errors.guestName ? 'true' : undefined} />{@render wrong('guestName')}</label>
            <label class="field"><span>Nomor HP<em>&nbsp;(opsional)</em></span><input bind:value={form.guestPhone} inputmode="tel" maxlength="30" autocomplete="off" aria-invalid={errors.guestPhone ? 'true' : undefined} />{@render wrong('guestPhone')}</label>
            <label class="field"><span>Jumlah tamu<em>&nbsp;(opsional)</em></span><input value={form.guests ?? ''} inputmode="numeric" autocomplete="off" aria-invalid={errors.guests ? 'true' : undefined} oninput={(e) => (form.guests = readNumber(e.currentTarget))} />
              {#if form.guests && property.info.capacity && form.guests > property.info.capacity}<small class="over">Lebih dari kapasitas {property.info.capacity} tamu.</small>{/if}{@render wrong('guests')}</label>
            {#if !direct}<label class="field"><span>Nomor booking OTA<em>&nbsp;(opsional)</em></span><input bind:value={form.otaCode} maxlength="60" autocomplete="off" aria-invalid={errors.otaCode ? 'true' : undefined} />{@render wrong('otaCode')}</label>{/if}
          </div>
        {/if}
        <label class="field last"><span>Catatan<em>&nbsp;(opsional)</em></span><textarea bind:value={form.notes} maxlength="2000"></textarea>{@render wrong('notes')}</label>
        <SaveBar label={form.kind === 'blokir' ? 'Simpan blokir' : 'Simpan booking'} saving={saving || counting} changed={changed || !form.id} {failure} {stale} onReload={reload} onCancel={() => { form = null; failure = ''; }} />
      </form>
    {/if}

    {#if error}
      <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
    {:else if list}
      {#if whole && !form}<BookingSummary bookings={list} {slots} {on} since={property.operationalOn} />{/if}
      <BookingBoard bookings={active} units={priceRows(property).map((r) => r.roomId)} {from} {on} {picked} {roomName} {title} onAdd={may ? add : null} onOpen={openBooking} onMove={moveBoard} />
      <BookingCalendar bookings={list} {slots} {center} {on} since={property.operationalOn} onPick={pick} onMove={moveTo} />

      <div class="detail" aria-live="polite">
        <h3>{new Date(`${on}T00:00:00Z`).toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' })}</h3>
        {#each rows as r (r.key)}
          <div class="item">
            <div class="what"><b>{r.b ? title(r.b) : roomName(r.id)}</b><span class={['tag', !r.b && 'plain']}>{r.status}</span>
              {#if r.b}<p class="soft">{roomName(r.b.roomId)}, {day(r.b.startOn)} sampai {day(r.b.kind === 'blokir' ? shift(r.b.endOn, -1) : r.b.endOn)}{whole && r.b.kind === 'tamu' ? `, dari ${r.b.source || 'Langsung'}` : ''}</p>{/if}</div>
            <div class="do">
              {#if r.b}<button type="button" class="edge" disabled={r.b.id === picked} onclick={() => openBooking(r.b.id)}>Lihat data</button>
              {:else if may}<button type="button" class="edge" onclick={() => add(r.id, on)}>Catat booking</button>{/if}
            </div>
          </div>
        {/each}
      </div>

      {#if sel}
        <div class="detail" bind:this={detail}>
          <div class="top"><h3>{title(sel)}{#if sel.cancelled}<span class="warn">&nbsp;(dibatalkan)</span>{/if}</h3>
            {#if !sel.cancelled && !cancelling}<div class="buttons">{#if edits('arus-kas') && sel.kind === 'tamu' && sel.source === 'Langsung' && sel.paid < sel.total}<a class="edge" href="{home}/arus-kas" onclick={(e) => { page.payFor = sel.id; open(e, `${home}/arus-kas`); }}>Catat pembayaran</a>{/if}{#if may}<button type="button" class="edge" onclick={() => edit(sel)}>{sel.kind === 'blokir' ? 'Ubah blokir' : 'Ubah booking'}</button><button type="button" class="edge" disabled={saving} onclick={() => cancel(sel)}>{sel.kind === 'blokir' ? 'Buka blokir' : 'Batalkan booking'}</button>{/if}</div>{/if}</div>
          {#if cancelling && !sel.cancelled && sel.kind === 'tamu'}{#key sel.id}<CancelForm booking={sel} {property} {saving} {failure} {stale} {errors} onReload={() => { cancelling = false; reload(); }} onCancel={() => { cancelling = false; failure = ''; }} onSubmit={(body) => send('DELETE', { id: sel.id, version: sel.version, ...body }, 'Booking dibatalkan.')} />{/key}{/if}
          <dl>{#each facts as [name, value, note] (name)}<div><dt class="soft">{name}</dt><dd>{value}{#if note}<small class="compare">{note}</small>{/if}</dd></div>{/each}</dl>
          {#if sel.notes}<p class="notes">{sel.notes}</p>{/if}
        </div>
      {/if}
      {#if cancelled.length}
        <div class="detail"><h3>Dibatalkan, {new Date(`${on}T00:00:00Z`).toLocaleDateString('id-ID', { month: 'long', year: 'numeric', timeZone: 'UTC' })}</h3>
          {#each cancelled as b (b.id)}<p class="line"><span>{title(b)}, {roomName(b.roomId)}</span><span class="soft">{day(b.startOn)} sampai {day(b.kind === 'blokir' ? shift(b.endOn, -1) : b.endOn)}</span><button type="button" class="reload" aria-label="Lihat {title(b)}" onclick={() => (picked = b.id)}>Lihat</button></p>{/each}</div>
      {/if}
    {/if}
  {/if}
</section>

<style>
  .buttons { display: flex; flex-wrap: wrap; gap: 10px; }
  .flash { margin-bottom: 18px; font-size: 15px; }
  .flash:not(.warn) { color: #ebcd88; }
  .reload { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .box h3 { margin-bottom: 16px; }
  .over { font-size: 13px; color: #ffb499; }
  .rates { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 10px; }
  .rates label { display: grid; grid-template-columns: 18px 1fr; gap: 2px 10px; align-items: center; padding: 12px 14px; font-size: 14px; border: 1px solid #3b4240; border-radius: 10px; cursor: pointer; }
  .rates label.on { background: #2c2614; border-color: #d8ae52; }
  .rates input { width: 17px; height: 17px; margin: 0; accent-color: #d8ae52; }
  .rates b { grid-column: 2; font-size: 16px; font-weight: 600; font-variant-numeric: tabular-nums; }
  .rates b.none { font-size: 14px; font-weight: 500; color: #b5b0a4; }
  .gap { margin-top: 12px; font-size: 14px; }
  .guest { margin-top: 22px; padding-top: 20px; border-top: 1px solid #2f2c1e; }
  .money { margin-top: 16px; align-items: start; }
  .compare { display: block; font-size: 13px; font-weight: 400; color: #ebcd88; }
  .net b { display: block; margin-top: 12px; font-size: 18px; font-weight: 600; font-variant-numeric: tabular-nums; color: #f0d99f; }
  .use { margin-top: 24px; white-space: normal; }
  .last { margin-top: 18px; }
  .last textarea { min-height: 64px; }

  .detail { margin-top: 18px; padding-top: 16px; border-top: 1px solid #2b3231; }
  .detail h3 { font-size: 18px; }
  dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 12px 24px; margin: 0; }
  dt { font-size: 13px; }
  dd { margin: 0; font-size: 14px; font-weight: 600; overflow-wrap: anywhere; }
  .notes { margin-top: 18px; font-size: 15px; white-space: pre-line; overflow-wrap: anywhere; color: #dcd6c9; }
  .line { flex-wrap: wrap; }
  .line > :first-child { flex: 1 1 200px; }
</style>
