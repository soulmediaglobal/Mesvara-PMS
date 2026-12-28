<script>
  import { onMount } from 'svelte';
  import StatusBar from './StatusBar.svelte';
  import FacilityPicker from './FacilityPicker.svelte';
  import SourcePicker from './SourcePicker.svelte';
  import PlaceFields from './PlaceFields.svelte';
  import VisitForm from './VisitForm.svelte';
  import ProposalForm from './ProposalForm.svelte';
  import AgreementForm from './AgreementForm.svelte';
  import ReadinessForm from './ReadinessForm.svelte';
  import LiveForm from './LiveForm.svelte';
  import { edits } from './access.svelte.js';
  import StageDate from './StageDate.svelte';
  import './form.css';
  import { STAGES, api, activeChoices, minute, page, problem, readNumber, thousands, today as todayWIB } from './shared.js';

  let { id, options, open, go, base } = $props();
  let may = $derived(edits('pendaftaran'));

  const EMPTY = {
    running: false, sourceId: null, source: '', requestedOn: '',
    ownerId: null, ownerName: '', ownerPhone: '', ownerEmail: '', ownerAddress: '',
    managerSame: false, managerName: '', managerPhone: '', managerEmail: '', managerAddress: '',
    units: [],
  };
  const blankUnit = () => ({ id: null, name: '', wilayah: '', address: '', mapUrl: '', kindId: null, rooms: null, facilityIds: [], facilities: [] });
  const isBlank = (u) => !u.name.trim() && !u.wilayah && !u.address.trim() && !u.mapUrl.trim() && !u.kindId && u.rooms === null && !u.facilityIds.length && !u.facilities.length;
  const toForm = (f) => ({ ...f, units: f.units.length ? f.units.map((u) => ({ ...u })) : [blankUnit()] });
  const fingerprint = (f) => JSON.stringify({ ...f, units: f.units.filter((u) => !isBlank(u)) });
  const REQUIRED = {
    requestedOn: 'tanggal permintaan masuk',
    ownerName: 'nama pemilik', ownerPhone: 'nomor HP pemilik', managerName: 'nama pengelola', managerPhone: 'nomor HP pengelola',
  };

  let villa = $state.raw(null); // data terakhir dari server
  let form = $state(toForm(EMPTY));
  let saved = $state(fingerprint(EMPTY));
  let selected = $state(1);
  let errors = $state.raw({});
  let message = $state(page.flash);
  let failure = $state('');
  let loadError = $state('');
  let saving = $state(false);
  let stale = $state(false);
  let newOwner = $state(false); // staf memastikan nomor yang sama ini orang berbeda
  let offers = $state.raw([]);
  let formElement = $state();
  page.flash = '';

  let visitDirty = $state(false);
  let proposalDirty = $state(false);
  let agreementDirty = $state(false);
  let readinessDirty = $state(false);
  let liveDirty = $state(false);
  let otherDirty = $derived(visitDirty || proposalDirty || agreementDirty || readinessDirty || liveDirty);
  let loads = $state(0); // naik setiap data dimuat ulang, supaya form tahap lain ikut dibuat ulang

  let ready = $derived(id === 'baru' || villa !== null);
  let stage = $derived(villa?.stage ?? 1);
  let dirty = $derived(fingerprint(form) !== saved);
  $effect(() => {
    page.unsaved = dirty || otherDirty;
    return () => (page.unsaved = false);
  });

  let units = $derived(form.units.filter((u) => !isBlank(u)));
  let missing = $derived([
    ...(form.sourceId ? [] : ['sumber permintaan']),
    ...Object.keys(REQUIRED).filter((key) => {
      if (form.managerSame && key.startsWith('manager')) return false;
      return !form[key].trim();
    }).map((key) => REQUIRED[key]),
    ...(!units.length || units.some((u) => !u.name.trim()) ? ['nama property'] : []),
    ...(!units.length || units.some((u) => u.wilayah.split('.').length < 4) ? ['lokasi property'] : []),
    ...(!units.length || units.some((u) => !u.address.trim()) ? ['alamat property'] : []),
    ...(!units.length || units.some((u) => !u.mapUrl.trim()) ? ['link map'] : []),
    ...(!units.length || units.some((u) => !u.kindId) ? ['jenis property'] : []),
    ...(!units.length || units.some((u) => !u.rooms) ? ['jumlah kamar'] : []),
  ]);

  function removeUnit(u, n) {
    if (!isBlank(u) && !confirm(`Hapus ${u.name.trim() || `Property ${n}`} dari pendaftaran ini?`)) return;
    form.units = form.units.filter((x) => x !== u);
    errors = {};
  }
  const today = todayWIB();
  let running = $derived(form.running);
  let finishedOn = $derived(running ? '' : today); // tanggal selesai tahap 1 kalau lanjut
  let late = $derived(finishedOn > today);

  const hasPlace = (u) => !!(u.wilayah || u.address.trim() || u.mapUrl.trim());
  function copyPlace(u) {
    const { wilayah, address, mapUrl } = form.units[0];
    if (hasPlace(u) && !confirm('Ganti lokasi, alamat, dan link map yang sudah diisi dengan milik Property 1?')) return;
    Object.assign(u, { wilayah, address, mapUrl });
  }
  // Link yang tersimpan, untuk tombol "Buka peta". Yang sedang diketik belum tentu benar.
  const savedMap = (u) => (u.id && villa?.form.units.find((x) => x.id === u.id && x.mapUrl === u.mapUrl)?.mapUrl) || '';

  const savedUnit = (u) => u.id && villa?.form.units.find((x) => x.id === u.id);

  function show(data) {
    if (data.stage !== villa?.stage) selected = data.stage;
    villa = data;
    form = toForm(data.form);
    saved = fingerprint(form);
    errors = {};
    offers = [];
    newOwner = false;
    stale = false;
    failure = '';
  }

  async function load() {
    loadError = '';
    const { status, data } = await api('GET', `/api/villa/${encodeURIComponent(id)}`);
    if (status === 200) {
      loads += 1;
      show(data);
    } else loadError = status === 404 ? 'Data property tidak ditemukan.' : problem(status);
  }
  onMount(() => {
    if (id !== 'baru') load();
  });

  function reload() {
    if (!(dirty || otherDirty) || confirm('Isian yang belum disimpan akan hilang. Muat ulang?')) load();
  }

  async function findOwner() {
    newOwner = false;
    offers = [];
    const phone = form.ownerPhone;
    if (!phone.trim()) return;
    const { status, data } = await api('POST', '/api/pemilik/cari', { phone });
    if (status === 200 && phone === form.ownerPhone && !newOwner) offers = data.owners.filter((o) => o.id !== form.ownerId);
  }
  function useOwner(owner) {
    Object.assign(form, { ownerId: owner.id, ownerName: owner.name, ownerPhone: owner.phone, ownerEmail: owner.email, ownerAddress: owner.address });
    offers = [];
    linked = owner.villas;
    errors = {};
  }
  let linked = $state.raw(null); // villa lain dari pemilik yang baru dipilih
  let ownerVillas = $derived(form.ownerId === null ? [] : form.ownerId === villa?.form.ownerId ? villa.ownerVillas : (linked ?? []));
  function detachOwner() {
    Object.assign(form, { ownerId: null, ownerName: '', ownerPhone: '', ownerEmail: '', ownerAddress: '' });
  }

  // Tahap 2 sampai 6 tersimpan. Isian tahap 1 yang belum disimpan tidak ikut hilang.
  function stageSaved(data, text) {
    if (dirty) villa = data;
    else show(data);
    message = '';
    if (text) {
      selected = data.stage;
      message = text;
      scrollTo(0, 0);
    }
  }

  function openStage(n) {
    selected = n;
    scrollTo(0, 0);
  }

  async function focusError() {
    await Promise.resolve();
    requestAnimationFrame(() => formElement?.querySelector('[aria-invalid="true"], .offer button')?.focus());
  }

  async function save(advance) {
    if (saving) return;
    saving = true;
    message = failure = '';
    errors = {};
    const creating = id === 'baru';
    const { status, data } = await api(creating ? 'POST' : 'PUT', creating ? '/api/villa' : `/api/villa/${id}`, {
      form: $state.snapshot(form), version: villa?.version ?? 0, newOwner, advance, finishedOn: advance ? finishedOn : '',
    });
    saving = false;
    if (status === 200) {
      const text = advance ? `Tersimpan. Lanjut ke tahap ${STAGES[data.stage - 1].label}.` : 'Tersimpan.';
      show(data);
      if (creating) {
        page.flash = text;
        page.unsaved = false;
        go(`${base}/${data.id}`, true);
      } else {
        message = text;
        if (advance) scrollTo(0, 0);
      }
    } else if (status === 422) {
      errors = data.fields;
      failure = `Belum tersimpan. ${errors.finishedOn ?? 'Periksa isian yang ditandai.'}`;
      focusError();
    } else if (status === 409 && data.owners) {
      offers = data.owners;
      failure = 'Belum tersimpan. Nomor HP pemilik sudah terdaftar, pilih dulu di bagian Data Pemilik.';
      focusError();
    } else if (status === 409) {
      stale = true;
      failure = 'Belum tersimpan. Data ini sudah diubah dari tempat lain.';
    } else {
      failure = `Belum tersimpan. ${problem(status)}`;
    }
  }
</script>

{#snippet field(key, label, attrs = {}, optional = false)}
  <label class="field">
    <span>{label}{#if optional}<em>&nbsp;(opsional)</em>{/if}</span>
    <input bind:value={form[key]} aria-invalid={errors[key] ? 'true' : undefined} aria-describedby={errors[key] ? `salah-${key}` : undefined} {...attrs} />
    {#if errors[key]}<small class="wrong" id="salah-{key}">{errors[key]}</small>{/if}
  </label>
{/snippet}

<div class="vf">
<a class="back" href={base} onclick={(e) => open(e, base)}>← Semua property</a>

{#if loadError}
  <p class="panel" role="alert">{loadError} <button type="button" class="link" onclick={load}>Coba lagi</button></p>
{:else if ready}
  <h1>{villa ? villa.form.units.map((u) => u.name).filter(Boolean).join(', ') || 'Belum ada nama property' : 'Daftarkan Property'}</h1>
  <StatusBar current={stage} history={villa?.stages} {selected} onSelect={stage > 1 ? (n) => (selected = n) : undefined} />

  {#if message && selected > 1 && selected === stage}<p class="message" role="status">{message}</p>{/if}

  {#if !may}<p class="message">Akun ini hanya bisa melihat, tidak bisa mengubah.</p>{/if}
  <fieldset class="whole" disabled={!may}>
  {#if selected < stage}
    {#key selected}<StageDate {id} {villa} stage={selected} onSaved={(data) => stageSaved(data, '')} onReload={reload} />{/key}
  {/if}

  {#if stage > 1}
    <!-- Tetap ada saat tahap lain dibuka, supaya isian yang belum disimpan tidak hilang. -->
    {#key loads}
      <div hidden={selected !== 2}>
        <VisitForm {id} {villa} people={options.people} owners={options.owners} bind:dirty={visitDirty} onSaved={stageSaved} onReload={reload} />
      </div>
      {#if stage > 2}
        <div hidden={selected !== 3}>
          <ProposalForm {id} {villa} {options} bind:dirty={proposalDirty} onSaved={stageSaved} onReload={reload} />
        </div>
      {/if}
      {#if stage > 3}
        <div hidden={selected !== 4}>
          <AgreementForm {id} {villa} bind:dirty={agreementDirty} onSaved={stageSaved} onReload={reload} />
        </div>
      {/if}
      {#if stage > 4}
        <div hidden={selected !== 5}>
          <ReadinessForm {id} {villa} people={options.people} owners={options.owners} bind:dirty={readinessDirty} onSaved={stageSaved} onReload={reload} onOpen={openStage} />
        </div>
      {/if}
      {#if stage > 5}
        <div hidden={selected !== 6}>
          <LiveForm {id} {villa} wilayah={options.wilayah} sources={options.sources} bind:dirty={liveDirty} onSaved={stageSaved} onReload={reload} onOpen={openStage} />
        </div>
      {/if}
    {/key}
  {/if}

  {#if selected === 1}
    <form class="panel" novalidate bind:this={formElement} onsubmit={(e) => { e.preventDefault(); save(false); }}>
      <h2>Permintaan pengelolaan</h2>
      <p class="hint">Boleh disimpan dulu kalau belum lengkap. Semua isian wajib sebelum lanjut, kecuali yang opsional.</p>

      <fieldset>
        <legend>Kondisi Property</legend>
        <div class="modes">
          <label><input type="radio" name="kondisi" checked={!form.running} onchange={() => (form.running = false)} /> <span><b>Property baru</b>Semua tahap diisi lengkap.</span></label>
          <label><input type="radio" name="kondisi" checked={form.running} onchange={() => (form.running = true)} /> <span><b>Property sudah berjalan</b>Dikelola sebelum memakai sistem ini. Data lama yang belum ada bisa ditandai dan dilengkapi nanti.</span></label>
        </div>
        {#if errors.running}<small class="wrong">{errors.running}</small>{/if}
      </fieldset>

      <fieldset>
        <legend>Permintaan</legend>
        {#key `${loads}-${villa?.version}`}<SourcePicker sources={options.sources} bind:value={form.sourceId} old={form.source} error={errors.sourceId} />{/key}
        <div class="grid" style:max-width="440px">
          {@render field('requestedOn', 'Tanggal permintaan masuk', { type: 'date', max: today })}
        </div>
      </fieldset>

      <fieldset>
        <legend>Data Pemilik</legend>
        <div class="grid three">
          {@render field('ownerName', 'Nama lengkap', { autocomplete: 'off' })}
          {@render field('ownerPhone', 'Nomor HP', { type: 'tel', autocomplete: 'off', placeholder: '0812 3456 7890', onchange: findOwner })}
          {@render field('ownerEmail', 'Email', { type: 'email', autocomplete: 'off' }, true)}
        </div>
        <div class="grid two">{@render field('ownerAddress', 'Alamat pemilik', { autocomplete: 'off', maxlength: 500 }, true)}</div>
        {#if offers.length}
          <div class="offer" role="status">
            {#each offers as owner (owner.id)}
              <p>
                Nomor ini sudah terdaftar atas nama <strong>{owner.name || 'tanpa nama'}</strong>{owner.villas.length ? `, pemilik ${owner.villas.join(', ')}` : ''}.
                <button type="button" class="link" onclick={() => useOwner(owner)}>Pakai data ini</button>
              </p>
            {/each}
            <button type="button" class="link" onclick={() => { newOwner = true; offers = []; failure = ''; }}>Bukan, ini orang yang berbeda</button>
          </div>
        {:else if ownerVillas.length}
          <p class="offer">
            Data pemilik ini juga dipakai di {ownerVillas.join(', ')}. Perubahan di sini berlaku untuk semuanya.
            <button type="button" class="link" onclick={detachOwner}>Ganti dengan pemilik lain</button>
          </p>
        {/if}
      </fieldset>

      <fieldset>
        <legend>Data Pengelola</legend>
        <label class="same"><input type="checkbox" bind:checked={form.managerSame} /> Samakan data dengan pemilik</label>
        <div class="grid three">
          {#if form.managerSame}
            <label class="field"><span>Nama lengkap</span><input value={form.ownerName} disabled /></label>
            <label class="field"><span>Nomor HP</span><input value={form.ownerPhone} disabled /></label>
            <label class="field"><span>Email<em>&nbsp;(opsional)</em></span><input value={form.ownerEmail} disabled /></label>
          {:else}
            {@render field('managerName', 'Nama lengkap', { autocomplete: 'off' })}
            {@render field('managerPhone', 'Nomor HP', { type: 'tel', autocomplete: 'off', placeholder: '0812 3456 7890' })}
            {@render field('managerEmail', 'Email', { type: 'email', autocomplete: 'off' }, true)}
          {/if}
        </div>
        <div class="grid two">
          {#if form.managerSame}<label class="field"><span>Alamat pengelola<em>&nbsp;(opsional)</em></span><input value={form.ownerAddress} disabled /></label>
          {:else}{@render field('managerAddress', 'Alamat pengelola', { autocomplete: 'off', maxlength: 500 }, true)}{/if}
        </div>
      </fieldset>

      <fieldset>
        <legend>Data Property</legend>
        <div class="units">
          {#each form.units as u, n (u)}
            <div class="row">
              <div class="title"><h3>Property {n + 1}</h3>{#if form.units.length > 1}<button type="button" class="link" onclick={() => removeUnit(u, n + 1)}>Hapus property</button>{/if}</div>
              <label class="field"><span>Nama property</span>
                <input bind:value={u.name} autocomplete="off" aria-invalid={errors[`units.${n}.name`] ? 'true' : undefined} />
                {#if errors[`units.${n}.name`]}<small class="wrong">{errors[`units.${n}.name`]}</small>{/if}</label>

              <div class="place">
                <p class="label">Lokasi property</p>
                {#if n}<button type="button" class="small" disabled={!hasPlace(form.units[0])} onclick={() => copyPlace(u)}>Samakan lokasi dengan Property 1</button>{/if}
              </div>
              <PlaceFields wilayah={options.wilayah} code={u.wilayah} error={errors[`units.${n}.wilayah`]} onChange={(code) => (u.wilayah = code)} />
              <div class="grid two">
                <label class="field"><span>Alamat property</span>
                  <input bind:value={u.address} maxlength="500" autocomplete="off" placeholder="Jalan, nomor, RT/RW, atau patokan" aria-invalid={errors[`units.${n}.address`] ? 'true' : undefined} />
                  {#if errors[`units.${n}.address`]}<small class="wrong">{errors[`units.${n}.address`]}</small>{/if}</label>
                <label class="field"><span>Link Google Maps</span>
                  <input bind:value={u.mapUrl} type="url" inputmode="url" autocomplete="off" placeholder="https://maps.app.goo.gl/…" aria-invalid={errors[`units.${n}.mapUrl`] ? 'true' : undefined} />
                  {#if errors[`units.${n}.mapUrl`]}<small class="wrong">{errors[`units.${n}.mapUrl`]}</small>{/if}</label>
              </div>
              {#if savedMap(u)}<a class="link" href={savedMap(u)} target="_blank" rel="noopener noreferrer">Buka peta</a>{/if}

              <div class="grid unit">
                <label class="field"><span>Jenis property</span>
                  <select bind:value={u.kindId} aria-invalid={errors[`units.${n}.kind`] ? 'true' : undefined}>
                    <option value={null}>Pilih jenis</option>
                    {#each activeChoices(options.kinds, savedUnit(u)?.kindId) as k (k.id)}<option value={k.id}>{k.label}</option>{/each}
                  </select>
                  {#if errors[`units.${n}.kind`]}<small class="wrong">{errors[`units.${n}.kind`]}</small>{/if}</label>
                <label class="field"><span>Jumlah kamar</span>
                  <input value={u.rooms === null ? '' : thousands.format(u.rooms)} inputmode="numeric" autocomplete="off" aria-invalid={errors[`units.${n}.rooms`] ? 'true' : undefined}
                    oninput={(e) => (u.rooms = readNumber(e.currentTarget))} />
                  {#if errors[`units.${n}.rooms`]}<small class="wrong">{errors[`units.${n}.rooms`]}</small>{/if}</label>
              </div>
              <FacilityPicker choices={options.facilities} saved={savedUnit(u) || null} bind:ids={u.facilityIds} bind:old={u.facilities} />
              {#if errors[`units.${n}.facilities`]}<small class="wrong">{errors[`units.${n}.facilities`]}</small>{/if}
            </div>
          {/each}
          {#if errors.units}<small class="wrong">{errors.units}</small>{/if}
          <button type="button" class="small" onclick={() => form.units.push(blankUnit())}>+ Tambah Property</button>
        </div>
      </fieldset>

      <div class="actions">
        <div class="note">
          {#if failure}
            <p class="wrong" role="alert">{failure} {#if stale}<button type="button" class="link" onclick={reload}>Muat data terbaru</button>{/if}</p>
          {:else if message && !dirty}
            <p class="ok" role="status">{message}</p>
          {:else if villa && !dirty}
            <p>Terakhir disimpan {minute(villa.updatedAt)} oleh {villa.updatedBy}.</p>
          {/if}
          {#if !failure && stage === 1 && missing.length}
            <p id="kurang">Sebelum lanjut, lengkapi: {missing.join(', ')}.</p>
          {/if}
          {#if stage === 1 && late}<p class="wrong">Tanggal selesai tahap tidak boleh setelah hari ini.</p>{/if}
        </div>
        <button class="secondary" disabled={saving || !dirty}>Simpan</button>
        {#if stage === 1}
          <label class="field when"><span>Tanggal selesai tahap{#if running}<em>&nbsp;(opsional)</em>{/if}</span><input type="date" bind:value={finishedOn} max={today} aria-invalid={late ? 'true' : undefined} /></label>
          <button type="button" class="primary" disabled={saving || late || missing.length > 0} aria-describedby={missing.length ? 'kurang' : undefined}
            onclick={() => save(true)}>Lanjut ke {STAGES[1].label}</button>
        {/if}
      </div>
    </form>
  {/if}
  </fieldset>
{/if}
</div>

<style>
  .modes { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 280px), 1fr)); gap: 12px; }
  .modes label { display: flex; gap: 12px; padding: 14px 16px; font-size: 14px; line-height: 1.45; color: #bdb8ab; border: 1px solid #3f3922; border-radius: 8px; cursor: pointer; }
  .modes label:has(:checked) { background: #221e12; border-color: #d8ae52; }
  .modes b { display: block; font-size: 15px; font-weight: 600; color: #f6f0e5; }
  .modes input { flex: none; width: 18px; height: 18px; margin: 2px 0 0; accent-color: #d8ae52; }
  .units { margin-top: 20px; }
  .title { display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px; }
  .title h3 { margin: 0; font-size: 15px; font-weight: 600; }
  .place { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; margin: 16px 0 12px; }
  .place .label { margin: 0; }
  .unit { grid-template-columns: repeat(auto-fit, minmax(210px, 1fr)); margin-top: 16px; }
  .label { margin: 16px 0 10px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .label em { font-weight: 400; font-style: normal; color: #aaa599; }
</style>
