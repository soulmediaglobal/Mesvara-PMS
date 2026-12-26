<script>
  import { untrack } from 'svelte';
  import PhotoPicker from './PhotoPicker.svelte';
  import StageActions from './StageActions.svelte';
  import Absent from './Absent.svelte';
  import { STAGES, absentOf, api, problem, thousands } from './shared.js';

  // renewal: isian perpanjangan PKS di tahap 6, id 0 kalau baru. Kosong berarti PKS tahap 4.
  let { id, villa, renewal = null, dirty = $bindable(false), onSaved, onReload, onClose } = $props();

  const TAGS = ['Penandatangan pemilik property', 'Penandatangan manajemen', 'Foto bersama'];
  const OTHER = '__lain'; // pilihan "Tulis tag lain…"
  const MAX_PHOTOS = 10;

  const comma = (s) => s?.replace('.', ',') ?? null;
  function toForm(a, from = villa) {
    return { signedOn: a.signedOn, signedTime: a.signedTime, validFrom: a.validFrom, validUntil: a.validUntil,
      ownerShare: comma(a.ownerShare), // null: mengikuti tahap 2
      absent: renewal ? [...a.absent] : absentOf(from, 4),
      management: a.management.map((f) => f.id), owner: a.owner.map((f) => f.id), photos: a.photos.map((f) => f.id),
      tags: Object.fromEntries([...a.management, ...a.owner, ...a.photos].map((f) => [f.id, f.tag])) };
  }
  function toData(f) {
    const files = (list) => list.map((file) => ({ id: file, tag: f.tags[file] ?? '' })); // tag: nama dokumen, atau tag foto
    return { signedOn: f.signedOn, signedTime: f.signedTime, validFrom: f.validFrom, validUntil: f.validUntil, ownerShare: f.ownerShare,
      management: files(f.management), owner: files(f.owner), photos: files(f.photos) };
  }
  const fingerprint = (f) => JSON.stringify([toData(f), f.absent]);
  const source = untrack(() => renewal ?? villa.agreement);
  const namesOf = (a) => Object.fromEntries([...a.management, ...a.owner].filter((f) => f.name).map((f) => [f.id, f.name]));

  let form = $state(untrack(() => toForm(source)));
  let saved = $state(untrack(() => fingerprint(form)));
  let names = $state(untrack(() => namesOf(source))); // nama file PDF
  let writing = $state({}); // foto yang tagnya sedang ditulis sendiri
  let busy = $state({ management: false, owner: false, photos: false });
  let errors = $state.raw({});
  let failure = $state('');
  let message = $state('');
  let saving = $state(false);
  let stale = $state(false);
  let element = $state();

  let changed = $derived(fingerprint(form) !== saved);
  $effect(() => {
    dirty = changed;
  });
  $effect(() => () => (dirty = false));

  let uploading = $derived(busy.management || busy.owner || busy.photos);
  let negotiated = $derived(comma(villa.visit.ownerShare));
  let ownerShare = $derived(form.ownerShare ?? negotiated);
  let share = $derived(Number(ownerShare.replace(',', '.')));
  let managementShare = $derived(ownerShare.trim() && share > 0 && share < 100 ? thousands.format(Math.round((100 - share) * 100) / 100) : '');
  let differs = $derived(!!managementShare && !!negotiated && share !== Number(villa.visit.ownerShare));
  let backwards = $derived(!!form.validFrom && !!form.validUntil && form.validUntil <= form.validFrom);
  let tagChoices = $derived([...new Set([...TAGS, ...form.photos.filter((p) => !writing[p]).map((p) => form.tags[p]).filter(Boolean)])]);

  const skip = (key) => villa.form.running && form.absent.includes(key);
  let missing = $derived([
    !skip('documents') && !form.management.length && 'PKS bertanda tangan manajemen',
    !skip('documents') && !form.owner.length && 'PKS bertanda tangan pemilik',
    !skip('signed') && !form.signedOn && 'tanggal penandatanganan',
    !skip('signed') && !form.signedTime && 'jam penandatanganan',
    !form.validFrom && 'tanggal mulai berlaku',
    !form.validUntil && 'tanggal berakhir',
    !ownerShare.trim() && 'bagi hasil',
  ].filter(Boolean));

  function chooseTag(photo, value) {
    if (value === OTHER) {
      writing[photo] = true;
      form.tags[photo] = '';
    } else form.tags[photo] = value;
  }
  function finishTag(photo) {
    form.tags[photo] = form.tags[photo].trim().replace(/\s+/g, ' ');
    writing[photo] = false;
  }

  async function save(advance, finishedOn) {
    if (saving || uploading) return;
    saving = true;
    failure = message = '';
    errors = {};
    const path = renewal ? `renewals${renewal.id ? `/${renewal.id}` : ''}` : 'agreement';
    const { status, data } = await api(renewal && !renewal.id ? 'POST' : 'PUT', `/api/villa/${id}/${path}`,
      { agreement: toData(form), absent: form.absent, version: villa.version, advance, finishedOn });
    saving = false;
    if (status === 200 && renewal) {
      onSaved(data, '');
      onClose(true);
    } else if (status === 200) {
      form = toForm(data.agreement, data); // tanda "Belum ada" yang sudah lengkap dilepas server
      saved = fingerprint(form);
      names = namesOf(data.agreement);
      writing = {};
      stale = false;
      message = 'Tersimpan.';
      onSaved(data, advance ? `Tersimpan. Lanjut ke tahap ${STAGES[data.stage - 1].label}.` : '');
    } else if (status === 422) {
      errors = data.fields;
      failure = `Belum tersimpan. ${errors.form ?? errors.finishedOn ?? 'Periksa isian yang ditandai.'}`;
      requestAnimationFrame(() => element?.querySelector('[aria-invalid="true"]')?.focus());
    } else if (status === 409) {
      stale = true;
      failure = 'Belum tersimpan. Data ini sudah diubah dari tempat lain.';
    } else {
      failure = `Belum tersimpan. ${problem(status)}`;
    }
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}

{#snippet date(key, label, type = 'date', attrs = {})}
  <label class="field">
    <span>{label}</span>
    <input {type} bind:value={form[key]} aria-invalid={errors[key] || (key === 'validUntil' && backwards) ? 'true' : undefined} {...attrs} />
    {#if key === 'validUntil' && backwards}<small class="wrong">Harus setelah tanggal mulai.</small>{:else}{@render wrong(key)}{/if}
  </label>
{/snippet}

{#snippet document(key, title)}
  {#snippet rename(file, n)}
    <label class="field">
      <span>Nama dokumen<em>&nbsp;(opsional)</em></span>
      <input bind:value={form.tags[file]} maxlength="120" autocomplete="off" placeholder={names[file] ?? `Foto ${n + 1}`} aria-invalid={errors[`${key}.${n}.tag`] ? 'true' : undefined} />
      {@render wrong(`${key}.${n}.tag`)}
    </label>
  {/snippet}
  <div class="row">
    <h3>{title}</h3>
    <PhotoPicker villaId={id} photos={form[key]} pdf {names} max={50} bind:busy={busy[key]} label="PKS {title.toLowerCase()}" text="+ Unggah PKS" below={rename}
      onNamed={(file, name) => (names[file] = name)} onChange={(list) => (form[key] = list)} />
    {@render wrong(key)}
  </div>
{/snippet}

{#snippet tag(photo, n)}
  <label class="field">
    <span>Tag foto {n + 1}<em>&nbsp;(opsional)</em></span>
    {#if writing[photo]}
      <input bind:value={form.tags[photo]} maxlength="60" autocomplete="off" placeholder="Tulis tag" {@attach (el) => el.focus()}
        aria-invalid={errors[`photos.${n}.tag`] ? 'true' : undefined} onblur={() => finishTag(photo)}
        onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); e.currentTarget.blur(); } }} />
    {:else}
      <select value={form.tags[photo] ?? ''} onchange={(e) => chooseTag(photo, e.currentTarget.value)} aria-invalid={errors[`photos.${n}.tag`] ? 'true' : undefined}>
        <option value="">Tanpa tag</option>
        {#each tagChoices as choice (choice)}<option value={choice}>{choice}</option>{/each}
        <option value={OTHER}>Tulis tag lain…</option>
      </select>
    {/if}
    {@render wrong(`photos.${n}.tag`)}
  </label>
{/snippet}

<form class={renewal ? 'renewal' : 'panel'} novalidate bind:this={element} onsubmit={(e) => { e.preventDefault(); save(false); }}>
  {#if renewal}
    <h2>{renewal.id ? 'Ubah perpanjangan PKS' : 'Perpanjang PKS'}</h2>
    <p class="hint">PKS sebelumnya tetap tersimpan. Semua isian wajib, kecuali yang opsional.</p>
  {:else}
    <h2>{STAGES[3].label}</h2>
    <p class="hint">Boleh disimpan dulu kalau belum lengkap. Semua isian wajib sebelum lanjut, kecuali yang opsional.</p>
  {/if}
  <Absent {villa} stage={4} marks={form.absent} onChange={(marks) => { form.absent = marks; }} />

  <fieldset>
    <legend>Dokumen PKS</legend>
    <p class="about">Unggah perjanjian yang sudah ditandatangani di atas meterai. Bisa PDF (maksimal 20 MB) atau foto beberapa halaman.</p>
    <div class="grid pair">
      {@render document('management', 'Ditandatangani manajemen')}
      {@render document('owner', 'Ditandatangani pemilik property')}
    </div>
  </fieldset>

  <fieldset>
    <legend>Waktu Penandatanganan</legend>
    <div class="grid pair">
      {@render date('signedOn', 'Tanggal')}
      {@render date('signedTime', 'Jam (WIB)', 'time')}
    </div>
  </fieldset>

  <fieldset>
    <legend>Masa Berlaku Perjanjian</legend>
    <div class="grid pair">
      {@render date('validFrom', 'Mulai')}
      {@render date('validUntil', 'Berakhir', 'date', { min: form.validFrom || undefined })}
    </div>
  </fieldset>

  <fieldset>
    <legend>Bagi Hasil Sesuai PKS</legend>
    <div class="grid three tight">
      <label class="field">
        <span>Bagi hasil owner</span>
        <span class="suffix" data-suffix="%"><input value={ownerShare} oninput={(e) => (form.ownerShare = e.currentTarget.value)} inputmode="decimal" autocomplete="off"
          aria-invalid={errors.ownerShare ? 'true' : undefined} /></span>
        {@render wrong('ownerShare')}
      </label>
      <label class="field">
        <span>Bagi hasil manajemen</span>
        <span class="suffix" data-suffix="%"><input value={managementShare} disabled /></span>
      </label>
    </div>
    <p class="about after">
      {#if renewal}Dipakai selama masa berlaku PKS ini. PKS lain tetap memakai angkanya sendiri.
      {:else if !negotiated}Hasil negosiasi di tahap 2 belum ada. Isi sesuai PKS.
      {:else if differs}Berbeda dari hasil negosiasi di tahap 2, yaitu {negotiated}% untuk owner. Yang dipakai adalah angka PKS.
      {:else}Diambil dari hasil negosiasi di tahap 2. Ubah kalau angka di PKS berbeda.{/if}
    </p>
  </fieldset>

  <fieldset>
    <legend>Dokumentasi Penandatanganan <em>(opsional, {form.photos.length} dari {MAX_PHOTOS} foto)</em></legend>
    <PhotoPicker villaId={id} photos={form.photos} max={MAX_PHOTOS} bind:busy={busy.photos} label="foto dokumentasi" text="+ Tambah foto" below={tag}
      onChange={(list) => (form.photos = list)} />
    {@render wrong('photos')}
  </fieldset>

  {#if renewal}
    <div class="actions">
      <div class="note">
        {#if failure}<p class="wrong" role="alert">{failure} {#if stale}<button type="button" class="link" onclick={onReload}>Muat data terbaru</button>{/if}</p>{/if}
        {#if uploading}<p>Tunggu sampai file selesai diunggah.</p>{/if}
        {#if missing.length}<p>Sebelum disimpan, lengkapi: {missing.join(', ')}.</p>{/if}
      </div>
      <button type="button" class="secondary" disabled={saving || uploading} onclick={() => { if (!changed || confirm('Isian PKS belum disimpan. Tutup form ini?')) onClose(false); }}>Batal</button>
      <button class="primary" disabled={saving || uploading || backwards || missing.length > 0 || (!!renewal.id && !changed)}>Simpan PKS</button>
    </div>
  {:else}
  <StageActions number={4} {villa} {changed} {saving} {uploading} {message} {failure} {stale} {missing} {onReload} onAdvance={(on) => save(true, on)}
    touched={!!villa.agreement.signedOn || villa.agreement.management.length + villa.agreement.owner.length > 0}
    wrong={backwards ? 'Tanggal berakhir harus setelah tanggal mulai.' : ''} />
  {/if}
</form>

<style>
  .renewal { padding: 18px; background: rgb(255 255 255 / 0.03); border: 1px solid #6b5a2b; border-radius: 10px; }
  .row { margin-bottom: 0; }
  h3 { margin: 0 0 12px; font-size: 14px; font-weight: 600; }
  .about { margin: 0 0 14px; font-size: 14px; line-height: 1.5; color: #bdb8ab; }
  .about.after { margin: 12px 0 0; }
</style>
