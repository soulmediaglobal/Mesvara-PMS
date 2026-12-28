<!-- Tab Kegiatan dan Maintenance. Dicatat setelah dikerjakan, tanpa jadwal rutin. -->
<script>
  import PhotoPicker from './PhotoPicker.svelte';
  import SaveBar from './SaveBar.svelte';
  import { edits, reads } from './access.svelte.js';
  import { activeChoices, api, explain, page, problem, readNumber, rupiah, thousands, today } from './shared.js';

  let { property } = $props();

  let list = $state.raw(null);
  let book = $state.raw(null); // pocket dan kategori dari Pencatatan Arus Kas
  let vendors = $state.raw([]); // dari Konfigurasi
  let error = $state('');
  let flash = $state('');
  let month = $state(today().slice(0, 7)); // kosong berarti semua bulan

  let form = $state(null);
  let before = '';
  let names = $state({});
  let uploading = $state(false);
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let changed = $derived(!!form && JSON.stringify(form) !== before);

  $effect(() => {
    page.unsaved = changed || uploading;
    return () => (page.unsaved = false);
  });

  const url = () => `/api/property/${property.id}/kegiatan`;
  async function load() {
    error = '';
    const { status, data } = await api('GET', url());
    if (status !== 200) {
      error = problem(status);
      return;
    }
    // Pertama kali dibuka: kalau bulan ini kosong, tampilkan bulan terakhir yang ada isinya.
    if (!list && data.activities.length && !data.activities.some((a) => a.doneOn.startsWith(month))) month = data.activities[0].doneOn.slice(0, 7);
    list = data.activities;
    vendors = data.vendors;
  }
  load();
  if (edits('kegiatan')) api('GET', `/api/property/${property.id}/arus-kas`).then(({ status, data }) => { if (status === 200) book = data.cash; });
  let pockets = $derived((book?.pockets ?? []).filter((p) => p.kind !== 'ota' && (p.active || p.id === form?.pocketId)));

  const monthName = (m) => new Date(`${m}-01T00:00:00Z`).toLocaleDateString('id-ID', { month: 'long', year: 'numeric', timeZone: 'UTC' });
  const part = (on, options) => new Date(`${on}T00:00:00Z`).toLocaleDateString('id-ID', { ...options, timeZone: 'UTC' });
  let months = $derived([...new Set([today().slice(0, 7), ...(list ?? []).map((a) => a.doneOn.slice(0, 7))])].sort().reverse());
  let shown = $derived((list ?? []).filter((a) => a.doneOn.startsWith(month)));
  const spent = (a) => (a.cost ?? 0) + (a.feeAdded ? a.fee : 0);
  const sum = (items) => items.reduce((n, a) => n + spent(a), 0);
  let total = $derived(sum(shown));
  let owner = $derived(sum(shown.filter((a) => a.payer === 'Pemilik')));
  let cash = $derived(sum(shown.filter((a) => a.payer === 'Kas Operasional Property')));
  let unproven = $derived(shown.filter((a) => a.cost && !a.proof).length);

  function edit(a) {
    if (changed && !confirm('Isian belum disimpan. Ganti ke catatan lain?')) return;
    form = a ? { ...a } : { id: 0, version: 0, doneOn: today(), description: '', vendorId: null, cost: null, payer: 'Kas Operasional Property', category: 'Maintenance', pocketId: null, ownerSide: false, fee: 0, feeAdded: true, proof: null };
    if (a && !a.payer) Object.assign(form, { payer: 'Kas Operasional Property', category: 'Maintenance' });
    form.hasFee = form.fee > 0;
    if (!form.fee) Object.assign(form, { fee: null, feeAdded: true });
    names = a?.proofName ? { [a.proof]: a.proofName } : {};
    before = JSON.stringify(form);
    failure = flash = '';
    errors = {};
  }
  // Dikelompokkan per kategori. Yang tersimpan di catatan ini tetap ada walau sudah nonaktif.
  let choices = $derived.by(() => {
    const saved = list?.find((a) => a.id === form?.id)?.vendorId;
    const shownVendors = vendors.filter((v) => v.active || v.id === saved);
    return [...new Set(shownVendors.map((v) => v.category))].map((name) => ({ name, vendors: activeChoices(shownVendors.filter((v) => v.category === name), saved) }));
  });
  function save(event) {
    event.preventDefault();
    const fee = form.cost && form.hasFee ? (form.fee ?? 0) : 0;
    if (form.cost && form.hasFee && !fee) {
      errors = { fee: 'Isi biayanya, atau pilih Tidak.' };
      failure = 'Belum tersimpan. Periksa isian yang ditandai.';
      stale = false;
      return;
    }
    send(form.id ? 'PUT' : 'POST', { ...form, fee }, 'Kegiatan tersimpan.');
  }
  // Yang keluar dari dompet, dan yang diterima tukang atau toko.
  let paid = $derived((form?.cost ?? 0) + (form?.hasFee && form.feeAdded ? (form.fee ?? 0) : 0));
  let got = $derived(paid - (form?.hasFee ? (form.fee ?? 0) : 0));
  async function send(method, body, message) {
    if (saving || uploading) return;
    saving = true;
    failure = '';
    const { status, data } = await api(method, `${url()}${body.id ? `/${body.id}` : ''}`, body);
    saving = false;
    if (status === 200) {
      list = data.activities;
      vendors = data.vendors;
      if (method !== 'DELETE' && month && !body.doneOn.startsWith(month)) month = body.doneOn.slice(0, 7);
      form = null;
      flash = message;
      return;
    }
    ({ failure, stale, errors } = explain(status, data));
    if (errors.proof) failure = errors.proof;
  }
  function remove(a) {
    if (confirm(`Hapus catatan "${a.description}"?`)) send('DELETE', { id: a.id, version: a.version }, 'Catatan dihapus.');
  }
  function reload() {
    form = null;
    failure = '';
    load();
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}

<div class="two">
  <section class="left">
    <div class="top"><h2>Kegiatan dan Maintenance</h2>{#if !form}<button type="button" class="gold" onclick={() => edit()}>Catat kegiatan</button>{/if}</div>
    {#if flash}<p class="flash" role="status">{flash}</p>{/if}
    {#if failure && !form}<p class="warn gap" role="alert">{failure} {#if stale}<button type="button" class="reload" onclick={reload}>Muat data terbaru</button>{/if}</p>{/if}

    {#if form}
      <form class="vf box" novalidate onsubmit={save}>
        <label class="field"><span>Deskripsi</span><input bind:value={form.description} maxlength="500" autocomplete="off" placeholder="Misalnya Servis kolam renang" aria-invalid={errors.description ? 'true' : undefined} />{@render wrong('description')}</label>
        <div class="grid four">
          <label class="field"><span>Tanggal</span><input type="date" bind:value={form.doneOn} aria-invalid={errors.doneOn ? 'true' : undefined} />{@render wrong('doneOn')}</label>
          <label class="field"><span>Vendor<em>&nbsp;(opsional)</em></span><select bind:value={form.vendorId} aria-invalid={errors.vendorId ? 'true' : undefined}><option value={null}>Tanpa vendor</option>{#each choices as g (g.name)}<optgroup label={g.name}>{#each g.vendors as v (v.id)}<option value={v.id}>{v.label}</option>{/each}</optgroup>{/each}</select>{@render wrong('vendorId')}</label>
          <label class="field"><span>Nominal (Rp)<em>&nbsp;(kalau ada)</em></span><input value={form.cost ? thousands.format(form.cost) : ''} inputmode="numeric" autocomplete="off" aria-invalid={errors.cost ? 'true' : undefined} oninput={(e) => (form.cost = readNumber(e.currentTarget))} />{@render wrong('cost')}</label>
          <label class="field"><span>Penanggung biaya</span><select bind:value={form.payer} disabled={!form.cost}><option>Pemilik</option><option>Manajemen</option><option>Kas Operasional Property</option></select>{@render wrong('payer')}</label>
          <label class="field"><span>Dibayar dari</span><select value={form.ownerSide && form.payer !== 'Pemilik' ? 'pemilik' : form.pocketId} onchange={(e) => { const n = e.currentTarget.selectedIndex; form.pocketId = pockets[n - 1]?.id ?? null; form.ownerSide = n > pockets.length; }} disabled={!form.cost} aria-invalid={errors.pocketId ? 'true' : undefined}><option value={null}>{form.payer === 'Kas Operasional Property' ? 'Belum dipilih' : `Langsung oleh ${form.payer.toLowerCase()}`}</option>{#each pockets as p (p.id)}<option value={p.id}>{p.name}</option>{/each}{#if form.payer !== 'Pemilik'}<option value="pemilik">Dibayar langsung oleh pemilik</option>{/if}</select>{@render wrong('pocketId')}</label>
          <label class="field"><span>Kategori biaya</span><select bind:value={form.category} disabled={!form.cost} aria-invalid={errors.category ? 'true' : undefined}>{#each book?.categories ?? ['Maintenance'] as c (c)}<option>{c}</option>{/each}</select>{@render wrong('category')}</label>
          {#if form.cost}
            <div class="field"><span>Ada biaya transfer?</span><div class="yesno" role="group" aria-label="Ada biaya transfer?">{#each [[false, 'Tidak'], [true, 'Ya']] as [value, label] (label)}<button type="button" class={form.hasFee === value ? 'on' : ''} aria-pressed={form.hasFee === value} onclick={() => (form.hasFee = value)}>{label}</button>{/each}</div></div>
            {#if form.hasFee}
              <label class="field"><span>Biaya transfer (Rp)</span><input value={form.fee ? thousands.format(form.fee) : ''} inputmode="numeric" autocomplete="off" aria-invalid={errors.fee ? 'true' : undefined} oninput={(e) => { form.fee = readNumber(e.currentTarget); errors = { ...errors, fee: undefined }; }} />{@render wrong('fee')}</label>
              <label class="field"><span>Cara potong</span><select value={form.feeAdded} onchange={(e) => (form.feeAdded = e.currentTarget.selectedIndex === 0)}><option value={true}>Ditambahkan</option><option value={false}>Dipotong</option></select></label>
            {/if}
          {/if}
        </div>
        {#if form.cost && form.hasFee && form.fee && got > 0}<p class="hint result" role="status">Keluar {rupiah.format(paid)}, diterima {rupiah.format(got)}.{form.feeAdded && form.payer === 'Kas Operasional Property' ? ' Biaya transfernya dicatat sebagai Biaya Transfer di OPEX.' : ''}</p>{/if}
        <div class="proof">
          <p>Bukti transaksi <em>(opsional, foto atau PDF)</em></p>
          <PhotoPicker villaId={property.villaId} photos={form.proof ? [form.proof] : []} max={1} pdf {names} bind:busy={uploading} label="bukti" text="Unggah bukti"
            onNamed={(id, name) => (names[id] = name)} onChange={(files) => (form.proof = files[0] ?? null)} />
        </div>
        <SaveBar label="Simpan kegiatan" {saving} {changed} busy={uploading} {failure} {stale} onReload={reload} onCancel={() => { form = null; failure = ''; }} />
      </form>
    {/if}

    {#if error}
      <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
    {:else if list?.length}
      <label class="month vf"><span class="field"><span>Bulan</span><select bind:value={month}>
        {#each months as m (m)}<option value={m}>{monthName(m)}</option>{/each}
        <option value="">Semua bulan</option>
      </select></span></label>
      {#each shown as a (a.id)}
        <article>
          <p class="date"><b>{part(a.doneOn, { day: 'numeric' })}</b><span class="soft">{part(a.doneOn, { month: 'short', year: 'numeric' })}</span></p>
          <div class="what"><h3>{a.description}</h3>{#if a.vendorName}<p class="soft">{a.vendorName}</p>{/if}
            {#if a.proof}<a href="/api/foto/{a.proof}" target="_blank" rel="noopener">Lihat bukti</a>{:else if a.cost}<p class="warn">Bukti belum ada</p>{/if}</div>
          {#if reads('kegiatan')}<div class="cost"><b>{a.cost ? rupiah.format(spent(a)) : 'Tanpa biaya'}</b>{#if a.fee}<span class="soft">{a.feeAdded ? 'Termasuk' : 'Dipotong'} biaya transfer {rupiah.format(a.fee)}</span>{/if}{#if a.cost}<span class="soft">Ditanggung {a.payer === 'Kas Operasional Property' ? a.payer : a.payer.toLowerCase()}</span>{/if}</div>{/if}
          <div class="do"><button type="button" class="edge" aria-label="Ubah {a.description}" onclick={() => { edit(a); scrollTo({ top: 150, behavior: 'smooth' }); }}>Ubah</button><button type="button" class="edge" disabled={saving} aria-label="Hapus {a.description}" onclick={() => remove(a)}>Hapus</button></div>
        </article>
      {:else}
        <p class="notice">Belum ada catatan di bulan ini.</p>
      {/each}
    {:else if list && !form}
      <p class="notice">Belum ada kegiatan. Catat setelah dikerjakan, misalnya ganti sprei, servis kolam, atau isi voucher listrik.</p>
    {/if}
  </section>
  {#if list?.length && reads('kegiatan')}
    <section class="right">
      <h2>Biaya tercatat</h2>
      <p class="soft">{month ? monthName(month) : 'Semua bulan'}</p>
      <p class="total">{rupiah.format(total)}</p>
      {#if total}<svg class="bar" viewBox="0 0 100 4" preserveAspectRatio="none" aria-hidden="true"><rect width="100" height="4" fill="#5d7f86" /><rect width={((owner + cash) / total) * 100} height="4" fill="#a8b59a" /><rect width={(owner / total) * 100} height="4" fill="#cfa953" /></svg>{/if}
      <p class="line"><span class="key own">Pemilik</span><b>{rupiah.format(owner)}</b></p>
      <p class="line"><span class="key">Manajemen</span><b>{rupiah.format(total - owner - cash)}</b></p>
      <p class="line"><span class="key cash">Kas Operasional Property</span><b>{rupiah.format(cash)}</b></p>
      <p class="line"><span>Belum ada bukti</span><b class={unproven && 'warn'}>{unproven} kegiatan</b></p>
    </section>
  {/if}
</div>

<style>
  .flash, .gap { margin-bottom: 18px; font-size: 15px; }
  .flash { color: #ebcd88; }
  .reload { color: #ebcd88; text-decoration: underline; }
  .month { display: block; max-width: 240px; margin-bottom: 8px; }
  .proof { margin-top: 16px; }
  .proof p { margin-bottom: 8px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .proof em { font-weight: 400; font-style: normal; color: #aaa599; }
  article { display: grid; grid-template-columns: 66px minmax(0, 1fr) auto; gap: 8px 18px; align-items: center; padding: 11px 0; border-bottom: 1px solid #2b3231; }
  .date { text-align: center; }
  .date b { display: block; font-family: 'Mesvara Serif', Georgia, serif; font-size: 24px; font-weight: 400; line-height: 1; }
  .date span { font-size: 13px; }
  .what { font-size: 14px; }
  .what a { display: inline-block; padding: 4px 0; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .cost { text-align: right; }
  .cost b { display: block; font-size: 15px; font-weight: 600; font-variant-numeric: tabular-nums; }
  .cost span { display: block; font-size: 13px; }
  .yesno { display: flex; height: 46px; padding: 3px; background: #0c1110; border: 1px solid #766b4c; border-radius: 8px; }
  .yesno button { flex: 1; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 6px; }
  .yesno .on { color: #211a0b; background: #cfa953; }
  .result { margin-top: 14px; }
  .do { grid-column: 2 / -1; display: flex; gap: 8px; }
  .do .edge { min-height: 34px; padding: 0 12px; font-size: 13px; }
  .total { margin: 8px 0 12px; font-family: 'Mesvara Serif', Georgia, serif; font-size: 26px; line-height: 1.2; overflow-wrap: anywhere; color: #ebcd88; }
  .bar { display: block; width: 100%; height: 9px; margin-bottom: 4px; border-radius: 4px; }
  .line b { flex: none; white-space: nowrap; }
  .key::before { content: ''; display: inline-block; width: 12px; height: 12px; margin-right: 9px; background: #5d7f86; border-radius: 3px; }
  .key.cash::before { background: #a8b59a; }
  .key.own::before { background: #cfa953; }
  @media (max-width: 560px) {
    article { grid-template-columns: 58px minmax(0, 1fr); gap: 8px 12px; }
    .cost { grid-column: 2; text-align: left; }
  }
</style>
