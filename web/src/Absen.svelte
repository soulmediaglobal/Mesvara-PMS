<!-- Sub menu "Absen": absen semua karyawan per hari, koreksi, jam kerja, dan lokasi kerja. -->
<script>
  import { untrack } from 'svelte';
  import './config.css';
  import './form.css';
  import SaveBar from './SaveBar.svelte';
  import SelfieAbsen from './SelfieAbsen.svelte';
  import { STATUS, between, duration, flags, letter, map, meters, photo } from './absen.svelte.js';
  import { edits } from './access.svelte.js';
  import { shift } from './bookingStats.js';
  import { shrink } from './photo.js';
  import { api, explain, page, problem, thousands, today } from './shared.js';

  let { start = '' } = $props(); // tanggal dari tab Kehadiran

  let tab = $state('daftar');
  let date = $state(untrack(() => (/^\d{4}-\d\d-\d\d$/.test(start) && start <= today() ? start : today())));
  let data = $state.raw(null); // { date, rows, places, villas, hours }
  let error = $state('');
  let loading = $state(false);

  let form = $state(null); // { mode: 'koreksi' | 'jam' | 'lokasi', ... }
  let before = '';
  let saving = $state(false);
  let failure = $state('');
  let errors = $state.raw({});
  let flash = $state('');
  let locating = $state(false);
  let seen = $state.raw(null); // { row, mark, word } selfie yang dibuka besar
  let changed = $derived(!!form && (JSON.stringify(form) !== before || !!paper));
  $effect(() => {
    page.unsaved = changed;
    return () => (page.unsaved = false);
  });

  async function load() {
    const wanted = date;
    loading = true;
    error = '';
    const res = await api('GET', `/api/absen?tanggal=${wanted}`);
    if (wanted !== date) return; // sudah pindah tanggal
    loading = false;
    if (res.status === 200) data = res.data;
    else error = problem(res.status);
  }
  $effect(() => { date; load(); });

  const limit = shift(today(), 366); // cuti bisa diisi sebelum harinya
  const go = (to) => { if (to && to <= limit && drop()) { date = to; flash = ''; } };
  const title = (on) => new Date(`${on}T00:00:00Z`).toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
  const drop = () => { if (changed && !confirm('Isian belum disimpan. Tinggalkan?')) return false; form = null; failure = ''; return true; };
  let paper = $state.raw(null); // foto surat dokter yang dipilih
  function edit(next) {
    if (!drop()) return;
    paper = null;
    form = next;
    before = JSON.stringify($state.snapshot(form));
    failure = '';
    errors = {};
    flash = '';
  }

  const cancel = () => { form = null; failure = ''; };

  let rows = $derived(data?.rows ?? []);
  let must = $derived(rows.filter((r) => r.required));
  let away = $derived(must.filter((r) => r.status && !r.in).length);
  let came = $derived(must.filter((r) => r.in).length);
  let later = $derived(!!data && data.date > today());
  const late = (r) => (r.in ? Math.floor(between(`${data.date}T${data.hours.start}:00+07:00`, r.in.at)) : 0);
  let odd = $derived(rows.filter((r) => flags(r.in).length || flags(r.out).length).length);

  async function send(method, to, body, message) {
    if (saving) return;
    saving = true;
    failure = '';
    const res = await api(method, to, body);
    saving = false;
    if (res.status !== 200) return void ({ failure, errors } = explain(res.status, res.data));
    form = null;
    flash = message;
    if (res.data.date === date) data = res.data;
    else load();
  }
  // Suratnya dikirim sesudah keterangannya tersimpan, karena menempel ke hari sakitnya.
  async function saveStatus() {
    if (saving) return;
    saving = true;
    failure = '';
    errors = {};
    const { employeeId, name, kind, until, note } = form;
    const file = kind === 'sakit' ? paper : null;
    let res = await api('PUT', '/api/absen/keterangan', { employeeId, date, until, kind, note });
    if (res.status === 200 && file) {
      const body = await shrink(file).catch(() => null);
      const sent = body && (await fetch('/api/absen/surat', { method: 'PUT', body, headers: { 'Content-Type': 'image/jpeg', 'X-Surat': JSON.stringify({ employeeId, date, until }) } }).catch(() => null));
      if (!sent?.ok) {
        saving = false;
        before = JSON.stringify($state.snapshot(form));
        failure = body ? 'Keterangannya tersimpan, tapi suratnya gagal terkirim. Coba simpan lagi.' : 'Keterangannya tersimpan, tapi fotonya tidak bisa dibaca. Pakai JPG, PNG, atau WebP.';
        return;
      }
      res = { status: 200, data: await sent.json() };
    }
    saving = false;
    if (res.status !== 200) return void ({ failure, errors } = explain(res.status, res.data));
    form = null;
    flash = `${STATUS[kind]} ${name} tersimpan.`;
    data = res.data;
  }
  function save(event) {
    event.preventDefault();
    if (form.mode === 'keterangan') return void saveStatus();
    if (form.mode === 'koreksi') send('PUT', '/api/absen', { employeeId: form.employeeId, date, kind: form.kind, time: form.time, reason: form.reason }, `Absen ${form.kind} ${form.name} tersimpan.`);
    else if (form.mode === 'jam') send('PUT', '/api/absen/jam-kerja', { start: form.start, end: form.end }, 'Jam kerja tersimpan.');
    else send(form.id ? 'PUT' : 'POST', `/api/absen/lokasi${form.id ? `/${form.id}` : ''}`, { name: form.name, point: form.point, radius: Number(form.radius) || 0 }, 'Lokasi kerja tersimpan.');
  }
  function here() {
    locating = true;
    errors = {};
    const fail = () => { locating = false; errors = { point: 'Lokasi perangkat ini belum terbaca. Izinkan lokasi, atau tempel link Google Maps.' }; };
    if (!navigator.geolocation) return fail();
    navigator.geolocation.getCurrentPosition(({ coords: c }) => {
      locating = false;
      form.point = `${c.latitude.toFixed(6)}, ${c.longitude.toFixed(6)}`;
      form.near = Math.round(c.accuracy);
    }, fail, { enableHighAccuracy: true, timeout: 20000, maximumAge: 0 });
  }
</script>

{#snippet cell(row, mark, kind)}
  <div class="mark">
    <span class="kind">{kind === 'masuk' ? 'Masuk' : 'Pulang'}</span>
    {#if mark}
      {#if mark.photo}<button type="button" class="pic" aria-label="Lihat selfie absen {kind} {row.name}" onclick={() => (seen = { row, mark, kind })}><img src={photo(mark)} alt="" loading="lazy" /></button>{/if}
      <div>
        <p><b>{mark.clock}</b>{#if mark.nextDay}<span class="soft after">hari berikutnya</span>{/if}</p>
        {#if kind === 'masuk' && late(row) > 0}<p class="soft">Lewat {duration(late(row))} dari jam {data.hours.start}</p>{/if}
        {#if mark.place && !mark.outside}<p class="soft">{mark.place}</p>{/if}
        {#each flags(mark) as text (text)}<p class="warn">{text}</p>{/each}
        {#if mark.reason}<p class="soft">{mark.photo ? 'Dikoreksi' : 'Diisi'} {mark.by}{mark.original ? ` dari ${mark.original}` : ''}: {mark.reason}</p>{/if}
      </div>
    {:else}<p class={kind === 'pulang' && row.in && data.date < today() ? 'warn' : 'soft'}>{kind === 'masuk' ? (row.required && !row.status && !later ? 'Belum absen' : '-') : row.in ? (data.date < today() ? 'Tidak absen pulang' : 'Belum pulang') : '-'}</p>{/if}
    {#if edits('absen') && !later && (kind === 'masuk' || row.in)}<button type="button" class="fix" aria-label="{mark ? 'Koreksi' : 'Isi'} absen {kind} {row.name}" onclick={() => edit({ mode: 'koreksi', employeeId: row.employeeId, name: row.name, kind, time: mark?.clock ?? '', reason: '', manual: !!mark && !mark.photo })}>{mark ? 'Koreksi' : 'Isi'}</button>{/if}
  </div>
{/snippet}

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}

<div class="cfg">
  <div class="top"><h1>Absen</h1>
    <div class="tabs" role="group" aria-label="Bagian">{#each [['daftar', 'Daftar absen'], ['atur', 'Jam dan lokasi']] as [key, label] (key)}<button type="button" class={tab === key ? 'on' : ''} aria-pressed={tab === key} onclick={() => { if (drop()) { tab = key; flash = ''; } }}>{label}</button>{/each}</div>
  </div>
  {#if flash}<p class="flash" role="status">{flash}</p>{/if}
  {#if failure && !form}<p class="warn fail" role="alert">{failure}</p>{/if}
  {#if error}<p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if !data}<p class="soft">Memuat…</p>
  {:else if tab === 'daftar'}
    <div class="days">
      <button type="button" class="edge" aria-label="Hari sebelumnya" onclick={() => go(shift(date, -1))}>←</button>
      <input type="date" aria-label="Tanggal" value={date} max={limit} onchange={(e) => { go(e.currentTarget.value); e.currentTarget.value = date; }} />
      <button type="button" class="edge" aria-label="Hari berikutnya" disabled={date >= limit} onclick={() => go(shift(date, 1))}>→</button>
      {#if date !== today()}<button type="button" class="edge" onclick={() => go(today())}>Hari ini</button>{/if}
    </div>
    <h2>{title(data.date)}</h2>
    <p class="sum">{#if later}Belum tiba. {away} karyawan sudah ada keterangannya.{:else}{came} dari {must.length} karyawan sudah absen masuk{away ? `, ${away} sakit, izin, cuti, atau libur` : ''}{odd ? `, ${odd} perlu dicek` : ''}.{/if}</p>
    {#if !data.places.length && edits('absen')}<p class="notice gap">Lokasi kerja belum diatur, jadi absen di luar lokasi belum bisa ditandai. <button type="button" onclick={() => (tab = 'atur')}>Atur lokasi</button></p>{/if}
    <div class={['list', loading && 'dim']}>
      <div class="row heads" aria-hidden="true"><span>Karyawan</span><span>Masuk</span><span>Pulang</span></div>
      {#each rows as row (row.employeeId)}
        <div class="row">
          <div><b>{row.name}</b><p class="soft">{row.position || 'Posisi belum diisi'}</p>{#if !row.account}<p class="warn">Belum punya akun, jadi belum bisa absen sendiri</p>{/if}
            {#if row.status}<p class="status"><b>{STATUS[row.status.kind]}</b>{#if row.status.note}<span class="soft">{row.status.note}</span>{/if}{#if row.status.letter}<a href={letter(row.status)} target="_blank" rel="noopener noreferrer">Surat dokter</a>{/if}</p>{/if}
            {#if edits('absen')}<button type="button" class="fix" aria-label="{row.status ? 'Ubah keterangan' : 'Isi keterangan'} {row.name}" onclick={() => edit({ mode: 'keterangan', employeeId: row.employeeId, name: row.name, kind: row.status?.kind ?? '', until: date, note: row.status?.note ?? '', had: !!row.status })}>{row.status ? 'Ubah keterangan' : 'Sakit, izin, cuti, libur'}</button>{/if}</div>
          {@render cell(row, row.in, 'masuk')}{@render cell(row, row.out, 'pulang')}
          {#if form?.mode === 'keterangan' && form.employeeId === row.employeeId}
            <form class="vf box" novalidate onsubmit={save}>
              <h3>Keterangan {form.name}</h3>
              <div class="chips" role="group" aria-label="Keterangan">{#each Object.entries(STATUS) as [key, label] (key)}<button type="button" class={form.kind === key ? 'on' : ''} aria-pressed={form.kind === key} onclick={() => (form.kind = key)}>{label}</button>{/each}</div>
              {@render wrong('kind')}
              <div class="grid stating">
                <label class="field"><span>Sampai tanggal</span><input type="date" bind:value={form.until} min={date} aria-invalid={errors.until ? 'true' : undefined} />{@render wrong('until')}</label>
                <label class="field"><span>Catatan</span><input bind:value={form.note} maxlength="200" autocomplete="off" placeholder="Boleh kosong" aria-invalid={errors.note ? 'true' : undefined} />{@render wrong('note')}</label>
                {#if form.kind === 'sakit'}<label class="field"><span>Foto surat dokter</span><input type="file" accept="image/*" onchange={(e) => (paper = e.currentTarget.files[0] ?? null)} /></label>{/if}
              </div>
              <p class="soft about">Mulai {title(date)}. Keterangan yang sudah ada di tanggal-tanggal itu diganti.</p>
              <SaveBar label={saving ? 'Menyimpan…' : 'Simpan'} {saving} changed={changed && !!form.kind} {failure} onCancel={cancel}>
                {#if form.had}<button type="button" class="secondary" disabled={saving} onclick={() => { if (confirm(`Hapus keterangan ${form.name} di hari ini saja?`)) send('PUT', '/api/absen/keterangan', { employeeId: form.employeeId, date, until: date, kind: '', note: '' }, 'Keterangannya dihapus.'); }}>Hapus</button>{/if}
              </SaveBar>
            </form>
          {:else if form?.mode === 'koreksi' && form.employeeId === row.employeeId}
            <form class="vf box" novalidate onsubmit={save}>
              <h3>{form.manual || !row[form.kind === 'masuk' ? 'in' : 'out'] ? 'Isi' : 'Koreksi'} absen {form.kind} {form.name}</h3>
              <div class="grid fixing">
                <label class="field"><span>Jam {form.kind}</span><input type="time" bind:value={form.time} aria-invalid={errors.time ? 'true' : undefined} {@attach (el) => el.focus()} />{@render wrong('time')}</label>
                <label class="field"><span>Alasan</span><input bind:value={form.reason} maxlength="200" autocomplete="off" placeholder="Misalnya HP mati" aria-invalid={errors.reason ? 'true' : undefined} />{@render wrong('reason')}</label>
              </div>
              <SaveBar label="Simpan" {saving} {changed} {failure} onCancel={cancel}>
                {#if form.manual}<button type="button" class="secondary" disabled={saving} onclick={() => { if (confirm(`Hapus absen ${form.kind} ${form.name}?`)) send('PUT', '/api/absen', { employeeId: form.employeeId, date, kind: form.kind, time: '', reason: '' }, 'Absennya dihapus.'); }}>Hapus</button>{/if}
              </SaveBar>
            </form>
          {/if}
        </div>
      {:else}<p class="soft none">Belum ada karyawan yang wajib absen.</p>{/each}
    </div>
    <p class="soft foot">Jamnya jam server, bukan jam HP. Owner, Vendor, dan r00t tidak wajib absen.</p>
  {:else}
    <section>
      <h2>Jam kerja</h2>
      {#if form?.mode === 'jam'}
        <form class="vf box" novalidate onsubmit={save}>
          <div class="grid pairs">
            <label class="field"><span>Jam masuk</span><input type="time" bind:value={form.start} aria-invalid={errors.start ? 'true' : undefined} />{@render wrong('start')}</label>
            <label class="field"><span>Jam pulang</span><input type="time" bind:value={form.end} aria-invalid={errors.end ? 'true' : undefined} />{@render wrong('end')}</label>
          </div>
          <SaveBar label="Simpan jam kerja" {saving} {changed} {failure} onCancel={cancel} />
        </form>
      {:else}
        <div class="item"><div class="what"><b>{data.hours.start} sampai {data.hours.end}</b><p class="soft">Berlaku untuk semua karyawan. Dipakai untuk pengingat pulang dan keterangan lewat jam masuk. Absen tidak pernah ditolak karena jam.</p></div>
          {#if edits('absen')}<button type="button" class="edge" onclick={() => edit({ mode: 'jam', ...data.hours })}>Ubah jam</button>{/if}</div>
      {/if}
    </section>
    <section>
      <div class="top"><h2>Lokasi kerja</h2>{#if edits('absen') && !(form?.mode === 'lokasi' && !form.id)}<button type="button" class="gold" onclick={() => edit({ mode: 'lokasi', name: '', point: '', radius: '150' })}>Tambah lokasi</button>{/if}</div>
      <p class="soft about">Absen di luar semua lokasi ini tetap diterima, tapi diberi tanda. Mengubah lokasi tidak mengubah absen yang sudah tercatat.</p>
      {#if form?.mode === 'lokasi' && !form.id}{@render placeForm()}{/if}
      {#each data.places as p (p.id)}
        {#if form?.id === p.id}{@render placeForm()}
        {:else}
          <div class="item"><div class="what"><b>{p.name}</b><p class="soft">Jangkauan {thousands.format(p.radius)} m, <a href={map(p.lat, p.lng)} target="_blank" rel="noopener noreferrer">lihat di Google Maps</a></p></div>
            {#if edits('absen')}<div class="do"><button type="button" class="edge" onclick={() => edit({ mode: 'lokasi', id: p.id, name: p.name, point: `${p.lat}, ${p.lng}`, radius: String(p.radius) })}>Ubah</button><button type="button" class="edge" disabled={saving} onclick={() => { if (drop() && confirm(`Hapus lokasi ${p.name}?`)) send('DELETE', `/api/absen/lokasi/${p.id}`, undefined, `Lokasi ${p.name} dihapus.`); }}>Hapus</button></div>{/if}</div>
        {/if}
      {:else}{#if form?.mode !== 'lokasi'}<p class="soft">Belum ada lokasi.</p>{/if}{/each}
      {#if data.villas.length && edits('absen')}
        <h3>Ambil dari property</h3>
        <p class="soft">Titiknya dibaca dari link Google Maps yang sudah diisi di Profile property.</p>
        {#each data.villas as v (v.id)}
          <div class="item"><div class="what"><b>{v.name}</b></div><button type="button" class="edge" disabled={saving} onclick={() => { if (drop()) send('POST', '/api/absen/lokasi', { name: v.name, point: v.point, radius: v.radius }, `Lokasi ${v.name} ditambahkan.`); }}>Tambahkan</button></div>
        {/each}
      {/if}
    </section>
  {/if}
</div>

{#snippet placeForm()}
  <form class="vf box" novalidate onsubmit={save}>
    <div class="grid placing">
      <label class="field"><span>Nama lokasi</span><input bind:value={form.name} maxlength="80" autocomplete="off" placeholder="Misalnya Kantor" aria-invalid={errors.name ? 'true' : undefined} />{@render wrong('name')}</label>
      <label class="field"><span>Titik</span><input bind:value={form.point} maxlength="1000" autocomplete="off" placeholder="Link Google Maps, atau -7.7600, 110.3700" aria-invalid={errors.point ? 'true' : undefined} />{@render wrong('point')}</label>
      <label class="field"><span>Jangkauan (meter)</span><input bind:value={form.radius} inputmode="numeric" maxlength="4" aria-invalid={errors.radius ? 'true' : undefined} />{@render wrong('radius')}</label>
    </div>
    <p class="hint"><button type="button" class="link" disabled={locating} onclick={here}>{locating ? 'Membaca lokasi…' : 'Pakai lokasi perangkat ini sekarang'}</button>{form.near ? ` Bisa meleset ${meters(form.near)}.` : ''}</p>
    <SaveBar label="Simpan lokasi" {saving} {changed} {failure} onCancel={cancel} />
  </form>
{/snippet}

{#if seen}<SelfieAbsen name={seen.row.name} mark={seen.mark} kind={seen.kind} onClose={() => (seen = null)} />{/if}

<style>
  h1 { font-size: 28px; }
  h3 { margin: 26px 0 4px; }
  a { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .tabs { display: flex; padding: 3px; background: #0c1110; border: 1px solid #3b4240; border-radius: 10px; }
  .tabs button { min-height: 38px; padding: 0 16px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .tabs .on { color: #211a0b; background: #cfa953; }
  .flash { margin-bottom: 16px; font-size: 15px; color: #ebcd88; }
  .fail { margin-bottom: 14px; font-size: 14px; }
  .days { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 20px; }
  .days input { min-height: 40px; padding: 0 12px; font: inherit; font-size: 15px; color: #f6f0e5; background: #0c1110; border: 1px solid #766b4c; border-radius: 8px; }
  .sum { margin: 4px 0 16px; font-size: 14px; color: #dcd6c8; }
  .gap { margin-bottom: 16px; }
  .list { padding: 0 18px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .dim { opacity: 0.6; }
  .row { display: grid; grid-template-columns: minmax(0, 0.8fr) minmax(0, 1fr) minmax(0, 1fr); gap: 8px 24px; align-items: start; padding: 14px 0; font-size: 14px; overflow-wrap: anywhere; }
  .row + .row { border-top: 1px solid #2f2c1e; }
  .row b { font-size: 15px; font-weight: 600; font-variant-numeric: tabular-nums; }
  .row form { grid-column: 1 / -1; margin: 6px 0 4px; }
  .row form h3 { margin: 0 0 14px; }
  .heads { padding: 12px 0; font-size: 13px; color: #b5b0a4; }
  .row .warn { font-size: 13px; }
  .mark { display: flex; gap: 12px; }
  .mark > div { flex: 1; min-width: 0; }
  .mark > p { flex: 1; font-size: 14px; }
  .pic { flex: none; width: 48px; height: 48px; overflow: hidden; border: 1px solid #6b5a2b; border-radius: 10px; }
  .pic:hover { border-color: #ebcd88; }
  .pic img { width: 100%; height: 100%; object-fit: cover; }
  .fix { flex: none; align-self: start; min-height: 32px; padding: 0 4px; font-size: 13px; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .kind { display: none; }
  .none { padding: 14px 0; }
  .foot { margin-top: 12px; }
  .after { margin-left: 6px; }
  .stating input[type='file'] { padding-top: 10px; }
  .status { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 12px; margin-top: 6px; }
  .status b { font-size: 14px; color: #ebcd88; }
  .status a { font-size: 13px; }
  .row > div > .fix { margin-top: 2px; padding: 0; }
  .chips { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 14px; }
  .chips button { min-height: 42px; padding: 0 18px; font-size: 14px; font-weight: 600; color: #d4cfc3; border: 1px solid #766b4c; border-radius: 99px; }
  .chips button:hover { border-color: #cfa953; }
  .chips .on { color: #211a0b; background: #cfa953; border-color: #cfa953; }
  .stating { grid-template-columns: 170px minmax(0, 1fr) minmax(0, 1fr); }
  .fixing { grid-template-columns: 150px minmax(0, 1fr); }
  .pairs { grid-template-columns: repeat(2, 150px); }
  .placing { grid-template-columns: minmax(0, 1fr) minmax(0, 1.6fr) 150px; }
  section { max-width: 860px; margin-bottom: 36px; }
  .about { margin-bottom: 8px; }
  section form { margin-top: 14px; }
  @media (max-width: 760px) {
    .heads { display: none; }
    .kind { display: block; flex: none; width: 48px; padding: 0; text-align: left; font-size: 13px; color: #b5b0a4; }
    .row { grid-template-columns: minmax(0, 1fr); gap: 12px; padding: 16px 0; }
    .mark::before { content: ''; order: -1; }
    .fixing, .placing, .stating { grid-template-columns: minmax(0, 1fr); }
    .pairs { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .days input { flex: 1; min-width: 0; font-size: 16px; }
    .tabs { width: 100%; }
    .tabs button { flex: 1; }
  }
</style>
