<script>
  import { untrack } from 'svelte';
  import ChipPicker from './ChipPicker.svelte';
  import PhotoPicker from './PhotoPicker.svelte';
  import StageActions from './StageActions.svelte';
  import Absent from './Absent.svelte';
  import { STAGES, absentOf, api, day, ownerNotes, problem, readNumber, rupiah, thousands } from './shared.js';

  let { id, villa, people, owners = [], dirty = $bindable(false), onSaved, onReload } = $props();


  let nextKey = 0;
  const room = (r = { name: '', photos: [] }) => ({ key: nextKey++, name: r.name, photos: [...r.photos], busy: false });
  const cost = (c = { name: '', amount: null, receipt: null }) => ({ key: nextKey++, ...c, busy: false });
  function toForm(v, from = villa) {
    return { heldOn: v.heldOn, ownerShare: v.ownerShare.replace('.', ','), notes: v.notes, people: [...v.people],
      rooms: v.rooms.length ? v.rooms.map(room) : [room()], costs: v.costs.map(cost), absent: absentOf(from, 2) };
  }
  // Bentuk yang dikirim ke server. Baris dibiarkan urut supaya pesan salahnya kembali ke baris yang benar.
  function toData(f) {
    return { heldOn: f.heldOn, ownerShare: f.ownerShare, notes: f.notes, people: [...f.people],
      rooms: f.rooms.map((r) => ({ name: r.name, photos: [...r.photos] })),
      costs: f.costs.map((c) => ({ name: c.name, amount: c.amount, receipt: c.receipt })) };
  }
  function fingerprint(f) {
    const d = toData(f);
    d.rooms = d.rooms.filter((r) => r.name.trim() || r.photos.length);
    d.costs = d.costs.filter((c) => c.name.trim() || c.amount !== null || c.receipt !== null);
    return JSON.stringify([d, f.absent]);
  }

  let form = $state(untrack(() => toForm(villa.visit)));
  let saved = $state(untrack(() => fingerprint(form)));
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

  let uploading = $derived([...form.rooms, ...form.costs].some((x) => x.busy));
  let total = $derived(form.costs.reduce((sum, c) => sum + (c.amount ?? 0), 0));
  let share = $derived(Number(form.ownerShare.replace(',', '.')));
  let managementShare = $derived(form.ownerShare.trim() && share > 0 && share < 100 ? thousands.format(Math.round((100 - share) * 100) / 100) : '');

  let requestedOn = $derived(villa.form.requestedOn);
  let early = $derived(!!form.heldOn && form.heldOn < requestedOn);
  const skip = (key) => villa.form.running && form.absent.includes(key);
  let missing = $derived.by(() => {
    const list = [];
    const rooms = form.rooms.filter((r) => r.name.trim() || r.photos.length);
    if (!form.heldOn && !skip('visit')) list.push('tanggal negosiasi');
    if (skip('photos')) { /* boleh menyusul */ }
    else if (!rooms.length) list.push('minimal satu ruangan dengan foto');
    else {
      if (rooms.some((r) => !r.name.trim())) list.push('nama ruangan');
      if (rooms.some((r) => !r.photos.length)) list.push('foto di setiap ruangan');
    }
    if (!form.people.length && !skip('visit')) list.push('peserta visit');
    if (!form.ownerShare.trim() && !skip('share')) list.push('bagi hasil');
    if (form.costs.some((c) => (c.name.trim() || c.amount !== null || c.receipt !== null) && !(c.name.trim() && c.amount))) list.push('nama dan nominal biaya');
    return list;
  });

  function removeRoom(r) {
    if (r.photos.length && !confirm(`Hapus ruangan ${r.name.trim() || 'ini'} beserta ${r.photos.length} fotonya?`)) return;
    form.rooms = form.rooms.filter((x) => x.key !== r.key);
    errors = {};
  }
  function removeCost(c) {
    form.costs = form.costs.filter((x) => x.key !== c.key);
    errors = {};
  }

  async function save(advance, finishedOn) {
    if (saving || uploading) return;
    saving = true;
    failure = message = '';
    errors = {};
    const { status, data } = await api('PUT', `/api/villa/${id}/visit`, { visit: toData(form), absent: form.absent, version: villa.version, advance, finishedOn });
    saving = false;
    if (status === 200) {
      form = toForm(data.visit, data); // tanda "Belum ada" yang sudah lengkap dilepas server
      saved = fingerprint(form);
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

<form class="panel" novalidate bind:this={element} onsubmit={(e) => { e.preventDefault(); save(false); }}>
  <h2>{STAGES[1].label}</h2>
  <p class="hint">Boleh disimpan dulu kalau belum lengkap. Semua isian wajib sebelum lanjut, kecuali yang opsional.</p>
  <Absent {villa} stage={2} marks={form.absent} onChange={(marks) => { form.absent = marks; }} />

  <fieldset>
    <legend>Pertemuan</legend>
    <div class="grid pair">
      <label class="field">
        <span>Tanggal negosiasi</span>
        <input type="date" bind:value={form.heldOn} min={requestedOn || undefined} aria-invalid={errors.heldOn || early ? 'true' : undefined} />
        {#if early}<small class="wrong">Tidak boleh sebelum tanggal permintaan masuk, {day(requestedOn)}.</small>{:else}{@render wrong('heldOn')}{/if}
      </label>
    </div>
  </fieldset>

  <fieldset>
    <legend>Bukti Visit</legend>
    {#each form.rooms as r, i (r.key)}
      <div class="row">
        <div class="head">
          <label class="field">
            <span>Nama ruangan {i + 1}</span>
            <input bind:value={r.name} autocomplete="off" placeholder="Misalnya Kamar utama" aria-invalid={errors[`rooms.${i}.name`] ? 'true' : undefined} />
            {@render wrong(`rooms.${i}.name`)}
          </label>
          <button type="button" class="link" disabled={r.busy} onclick={() => removeRoom(r)}>Hapus ruangan</button>
        </div>
        <div class="pick">
          <PhotoPicker villaId={id} photos={r.photos} bind:busy={r.busy} label="foto {r.name || `ruangan ${i + 1}`}" text="+ Tambah foto" onChange={(list) => (r.photos = list)} />
        </div>
        {@render wrong(`rooms.${i}.photos`)}
      </div>
    {/each}
    {@render wrong('rooms')}
    <button type="button" class="small" onclick={() => form.rooms.push(room())}>+ Tambah ruangan</button>
  </fieldset>

  <fieldset>
    <legend>Peserta Visit</legend>
    <ChipPicker notes={ownerNotes(owners)} choices={people} selected={form.people} addLabel="Tambah orang di luar karyawan" placeholder="Nama" max={80} onChange={(list) => (form.people = list)} />
    {@render wrong('people')}
  </fieldset>

  <fieldset>
    <legend>Hasil Negosiasi</legend>
    <div class="grid three tight">
      <label class="field">
        <span>Bagi hasil owner</span>
        <span class="suffix" data-suffix="%"><input bind:value={form.ownerShare} inputmode="decimal" autocomplete="off" aria-invalid={errors.ownerShare ? 'true' : undefined} /></span>
        {@render wrong('ownerShare')}
      </label>
      <label class="field">
        <span>Bagi hasil manajemen</span>
        <span class="suffix" data-suffix="%"><input value={managementShare} disabled /></span>
      </label>
    </div>
    <label class="field notes">
      <span>Catatan<em>&nbsp;(opsional)</em></span>
      <textarea bind:value={form.notes} maxlength="2000" aria-invalid={errors.notes ? 'true' : undefined}></textarea>
      {@render wrong('notes')}
    </label>
  </fieldset>

  <fieldset>
    <legend>Biaya yang Keluar <em>(opsional)</em></legend>
    {#each form.costs as c, i (c.key)}
      <div class="row cost">
        <label class="field">
          <span>Nama biaya {i + 1}</span>
          <input bind:value={c.name} autocomplete="off" placeholder="Misalnya Bensin" aria-invalid={errors[`costs.${i}.name`] ? 'true' : undefined} />
          {@render wrong(`costs.${i}.name`)}
        </label>
        <label class="field">
          <span>Nominal (Rp)</span>
          <input value={c.amount === null ? '' : thousands.format(c.amount)} inputmode="numeric" autocomplete="off" placeholder="150.000"
            aria-invalid={errors[`costs.${i}.amount`] ? 'true' : undefined} oninput={(e) => (c.amount = readNumber(e.currentTarget))} />
          {@render wrong(`costs.${i}.amount`)}
        </label>
        <div>
          <PhotoPicker villaId={id} photos={c.receipt === null ? [] : [c.receipt]} max={1} bind:busy={c.busy} label="nota {c.name || `biaya ${i + 1}`}" text="+ Foto nota"
            onChange={(list) => (c.receipt = list[0] ?? null)} />
        </div>
        <button type="button" class="link" disabled={c.busy} onclick={() => removeCost(c)}>Hapus biaya</button>
      </div>
    {/each}
    <div class="total">
      <button type="button" class="small" onclick={() => form.costs.push(cost())}>+ Tambah biaya</button>
      {#if total}<p>Total <strong>{rupiah.format(total)}</strong></p>{/if}
    </div>
  </fieldset>

  <StageActions number={2} {villa} {changed} {saving} {uploading} {message} {failure} {stale} {missing} {onReload} onAdvance={(on) => save(true, on)}
    touched={!!villa.visit.heldOn} wrong={early ? `Tanggal negosiasi tidak boleh sebelum permintaan masuk, ${day(requestedOn)}.` : ''} />
</form>

<style>
  .notes { margin-top: 16px; }

  .head { display: flex; flex-wrap: wrap; align-items: end; justify-content: space-between; gap: 10px 20px; }
  .head .field { flex: 0 1 420px; }
  .pick { margin-top: 14px; }
  .head ~ .wrong { display: block; margin-top: 10px; }

  .cost { display: grid; grid-template-columns: minmax(180px, 1fr) minmax(140px, 200px) auto auto; align-items: start; gap: 14px; }
  .cost .link { align-self: center; }
  .total { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; }
  .total strong { font-size: 17px; color: #ebcd88; }
  @media (max-width: 760px) {
    .cost { grid-template-columns: 1fr; }
    .cost .link { justify-self: start; }
  }
</style>
