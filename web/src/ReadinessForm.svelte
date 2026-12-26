<script>
  import { tick } from 'svelte';
  import StageActions from './StageActions.svelte';
  import Absent from './Absent.svelte';
  import { STAGES, absentOf, api, day, ownerNotes, problem } from './shared.js';

  let { id, villa, people, owners = [], dirty = $bindable(false), onSaved, onReload, onOpen } = $props();

  const OTHER = '__lain'; // pilihan "Tulis nama lain…"
  const BLANK = { name: '', detail: '', readyOn: '', readyTime: '', ready: false, person: '' };

  // Setiap perubahan langsung disimpan, jadi daftarnya selalu dari server. Form hanya untuk satu kegiatan.
  let tasks = $derived(villa.tasks);
  let marks = $derived(absentOf(villa, 5));
  let editing = $state(null); // null: form tertutup. Sama dengan tasks.length: kegiatan baru
  let form = $state({ ...BLANK });
  let original = $state('');
  let writing = $state(false); // nama penanggung jawab sedang ditulis sendiri
  let errors = $state.raw({});
  let failure = $state('');
  let message = $state('');
  let saving = $state(false);
  let stale = $state(false);
  let element = $state();
  let addButton = $state();

  let changed = $derived(editing !== null && JSON.stringify(form) !== original);
  $effect(() => {
    dirty = changed;
  });
  $effect(() => () => (dirty = false));

  let readyCount = $derived(tasks.filter((t) => t.ready).length);
  let notes = $derived(ownerNotes(owners));
  let names = $derived([...new Set([...people, ...tasks.map((t) => t.person), writing ? '' : form.person].filter(Boolean))]);
  let missing = $derived.by(() => {
    if (villa.form.running && marks.length) return [];
    if (!tasks.length) return ['minimal satu kegiatan'];
    const waiting = tasks.length - readyCount;
    return [
      tasks.some((t) => !t.name) && 'nama kegiatan',
      tasks.some((t) => !t.readyOn) && 'tanggal kesiapan',
      tasks.some((t) => !t.readyTime) && 'jam kesiapan',
      waiting && `${waiting} kegiatan yang belum siap`,
    ].filter(Boolean);
  });

  // Barang tahap 3 yang aktualnya belum lengkap. Hanya pengingat, tidak mengunci.
  let unfinished = $derived(villa.proposal.items.filter((i) =>
    !i.actualStatus || (['owner', 'manajemen'].includes(i.actualStatus) && !(i.actualQty && i.actualPrice && i.receipt !== null))).length);

  function open(n) {
    if (changed && !confirm('Isian kegiatan belum disimpan. Tutup form ini?')) return;
    editing = n;
    form = { ...BLANK, ...tasks[n] };
    original = JSON.stringify(form);
    writing = false;
    errors = {};
    failure = message = '';
  }
  const bad = (key) => (errors[`tasks.${editing}.${key}`] ? 'true' : undefined);
  function choosePerson(value) {
    writing = value === OTHER;
    form.person = writing ? '' : value;
  }
  function finishPerson() {
    const name = form.person.trim().replace(/\s+/g, ' ');
    form.person = names.find((p) => p.toLowerCase() === name.toLowerCase()) ?? name;
    writing = false;
  }

  // Mengirim seluruh daftar. true kalau tersimpan.
  async function send(list, { advance = false, finishedOn = '', absent = marks } = {}) {
    if (saving) return false;
    saving = true;
    failure = message = '';
    errors = {};
    const { status, data } = await api('PUT', `/api/villa/${id}/tasks`, { tasks: list, absent, version: villa.version, advance, finishedOn });
    saving = false;
    if (status === 200) {
      stale = false;
      message = 'Tersimpan.';
      onSaved(data, advance ? `Tersimpan. Lanjut ke tahap ${STAGES[data.stage - 1].label}.` : '');
      return true;
    }
    if (status === 422) {
      errors = data.fields;
      failure = `Belum tersimpan. ${errors.form ?? errors.finishedOn ?? (villa.stage > 5 ? 'Setelah LIVE, semua kegiatan harus tetap lengkap dan sudah siap.' : 'Periksa isian kegiatan.')}`;
    } else if (status === 409) {
      stale = true;
      failure = 'Belum tersimpan. Data ini sudah diubah dari tempat lain.';
    } else {
      failure = `Belum tersimpan. ${problem(status)}`;
    }
    return false;
  }

  async function saveTask() {
    if (!form.name.trim()) {
      errors = { [`tasks.${editing}.name`]: 'Isi nama kegiatan dulu.' };
    } else {
      const list = [...tasks];
      list[editing] = $state.snapshot(form);
      if (await send(list)) {
        editing = null;
        await tick();
        addButton?.focus();
        return;
      }
    }
    await tick();
    element?.querySelector('[aria-invalid="true"]')?.focus();
  }
  async function setReady(n, select) {
    const ready = select.value === 'siap';
    if (!(await send(tasks.map((t, i) => (i === n ? { ...t, ready } : t))))) select.value = tasks[n].ready ? 'siap' : 'belum';
  }
  function remove(n) {
    if (confirm(`Hapus kegiatan ${tasks[n].name || 'ini'}?`)) send(tasks.filter((_, i) => i !== n));
  }
</script>

{#snippet wrong(key)}{#if errors[`tasks.${editing}.${key}`]}<small class="wrong">{errors[`tasks.${editing}.${key}`]}</small>{/if}{/snippet}

{#snippet editor()}
  <form class="editor" novalidate bind:this={element} onsubmit={(e) => { e.preventDefault(); saveTask(); }}>
    <h3>{editing < tasks.length ? 'Ubah kegiatan' : 'Kegiatan baru'}</h3>
    <div class="grid pair">
      <label class="field">
        <span>Nama kegiatan</span>
        <input bind:value={form.name} maxlength="200" autocomplete="off" placeholder="Misalnya Training staf" aria-invalid={bad('name')} {@attach (el) => el.focus()} />
        {@render wrong('name')}
      </label>
      <label class="field">
        <span>Penanggung jawab<em>&nbsp;(opsional)</em></span>
        {#if writing}
          <input bind:value={form.person} maxlength="80" autocomplete="off" placeholder="Tulis nama" {@attach (el) => el.focus()} onblur={finishPerson}
            onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); e.currentTarget.blur(); } }} />
        {:else}
          <select value={form.person} onchange={(e) => choosePerson(e.currentTarget.value)} aria-invalid={bad('person')}>
            <option value="">Belum ditentukan</option>
            {#each names as name (name)}<option value={name}>{name}{notes[name] ? `, ${notes[name]}` : ''}</option>{/each}
            <option value={OTHER}>Tulis nama lain…</option>
          </select>
        {/if}
        {@render wrong('person')}
      </label>
    </div>
    <label class="field detail">
      <span>Detail kegiatan<em>&nbsp;(opsional)</em></span>
      <textarea bind:value={form.detail} maxlength="2000" aria-invalid={bad('detail')}></textarea>
      {@render wrong('detail')}
    </label>
    <div class="grid three">
      <label class="field">
        <span>Tanggal kesiapan</span>
        <input type="date" bind:value={form.readyOn} aria-invalid={bad('readyOn')} />
        {@render wrong('readyOn')}
      </label>
      <label class="field">
        <span>Jam kesiapan (WIB)</span>
        <input type="time" bind:value={form.readyTime} aria-invalid={bad('readyTime')} />
        {@render wrong('readyTime')}
      </label>
      <label class="field">
        <span>Status</span>
        <select bind:value={form.ready} aria-invalid={bad('ready')}>
          <option value={false}>Belum siap</option>
          <option value={true}>Sudah siap</option>
        </select>
        {@render wrong('ready')}
      </label>
    </div>
    <div class="buttons">
      {#if failure}<p class="wrong" role="alert">{failure} {#if stale}<button type="button" class="link" onclick={onReload}>Muat data terbaru</button>{/if}</p>{/if}
      <button type="button" class="secondary" disabled={saving} onclick={() => { editing = null; failure = ''; errors = {}; }}>Batal</button>
      <button class="primary" disabled={saving}>Simpan kegiatan</button>
    </div>
  </form>
{/snippet}

<section class="panel">
  <h2>{STAGES[4].label}</h2>
  <p class="hint">Semua kegiatan harus sudah siap sebelum lanjut.</p>
  <Absent {villa} stage={5} {marks} disabled={saving} onChange={(absent) => send(tasks, { absent })} />

  {#if unfinished}
    <p class="offer">{unfinished} barang di {STAGES[2].label} belum lengkap aktualnya. Ini hanya pengingat, tetap bisa lanjut.
      <button type="button" class="link" onclick={() => onOpen(3)}>Buka {STAGES[2].label}</button></p>
  {/if}

  <div class="top">
    <h3>Checklist Kegiatan {#if tasks.length}<em>({readyCount} dari {tasks.length} siap)</em>{/if}</h3>
    {#if editing !== tasks.length}
      <button type="button" class="small" bind:this={addButton} disabled={saving} onclick={() => open(tasks.length)}>+ Tambah kegiatan</button>
    {/if}
  </div>

  {#if editing === tasks.length}{@render editor()}{/if}

  {#if tasks.length}
    <table>
      <thead><tr><th>Kegiatan</th><th>Penanggung jawab</th><th>Kesiapan</th><th>Status</th><th><span class="hide">Tindakan</span></th></tr></thead>
      <tbody>
        {#each tasks as t, n (n)}
          {#if editing === n}
            <tr class="open"><td colspan="5">{@render editor()}</td></tr>
          {:else}
            <tr>
              <td class="name"><strong>{t.name || 'Belum ada nama'}</strong>{#if t.detail}<small title={t.detail}>{t.detail}</small>{/if}</td>
              <td data-label="Penanggung jawab" class={{ none: !t.person }}>{t.person || 'Belum ditentukan'}</td>
              <td data-label="Kesiapan" class={{ none: !t.readyOn }}>{t.readyOn ? day(t.readyOn) : 'Belum ada tanggal'}{t.readyTime ? `, ${t.readyTime.replace(':', '.')}` : ''}</td>
              <td data-label="Status">
                <select class={['status', t.ready && 'on']} value={t.ready ? 'siap' : 'belum'} disabled={saving} aria-label="Status {t.name}" onchange={(e) => setReady(n, e.currentTarget)}>
                  <option value="belum">Belum siap</option>
                  <option value="siap">Sudah siap</option>
                </select>
              </td>
              <td class="do">
                <button type="button" class="link" disabled={saving} aria-label="Ubah {t.name}" onclick={() => open(n)}>Ubah</button>
                <button type="button" class="link" disabled={saving || editing !== null} aria-label="Hapus {t.name}" onclick={() => remove(n)}>Hapus</button>
              </td>
            </tr>
          {/if}
        {/each}
      </tbody>
    </table>
  {/if}

  <StageActions number={5} {villa} {changed} {saving} uploading={false} {message} failure={editing === null ? failure : ''} {stale} {missing} {onReload}
    saveButton={false} wrong={changed ? 'Simpan atau batalkan dulu kegiatan yang sedang diisi.' : ''} onAdvance={(on) => send(tasks, { advance: true, finishedOn: on })} touched={tasks.length > 0} />
</section>

<style>
  h3 { margin: 0; font-size: 15px; font-weight: 600; }
  .top { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; margin-top: 24px; padding-top: 20px; border-top: 1px solid #2f2c1e; }
  .top h3 { color: #ebcd88; }
  .top em { font-weight: 400; font-style: normal; color: #aaa599; }

  .editor { padding: 18px; background: rgb(255 255 255 / 0.03); border: 1px solid #6b5a2b; border-radius: 10px; }
  .top + .editor { margin-top: 16px; }
  .editor h3 { margin-bottom: 14px; }
  .detail { margin: 16px 0; }
  .detail textarea { min-height: 64px; }
  .buttons { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 12px; margin-top: 18px; }
  .buttons p { flex: 1 1 260px; font-size: 14px; }

  table { width: 100%; margin-top: 16px; border-collapse: collapse; font-size: 14px; }
  th { padding: 0 14px 10px 0; font-size: 13px; font-weight: 600; text-align: left; color: #aaa599; }
  td { padding: 12px 14px 12px 0; vertical-align: middle; border-top: 1px solid #2f2c1e; overflow-wrap: anywhere; }
  tr > :last-child { padding-right: 0; }
  .open td { padding: 14px 0; }
  .name { width: 38%; }
  .name strong { display: block; font-size: 15px; font-weight: 600; }
  .name small { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; margin-top: 3px; font-size: 13px; line-height: 1.4; color: #aaa599; overflow: hidden; }
  .none { color: #aaa599; }
  .do { text-align: right; white-space: nowrap; }
  .do .link { min-height: 36px; margin-left: 14px; }
  .do .link:disabled { color: #8f8a7d; cursor: not-allowed; }
  .hide { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .status { height: 38px; padding: 0 30px 0 12px; font: inherit; font-weight: 600; color: #d4cfc3; background: #0c1110 url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='8' fill='none' stroke='%23aaa599' stroke-width='1.6'%3E%3Cpath d='m1 1.5 5 5 5-5'/%3E%3C/svg%3E") no-repeat right 10px center; border: 1px solid #766b4c; border-radius: 8px; appearance: none; cursor: pointer; }
  .status.on { color: #ebcd88; background-color: #2c2614; border-color: #d8ae52; }

  @media (max-width: 760px) {
    table, tbody { display: block; }
    thead { display: none; }
    tr { display: grid; gap: 8px; margin-bottom: 12px; padding: 14px; border: 1px solid #2f2c1e; border-radius: 10px; }
    tr.open { display: block; padding: 0; border: 0; }
    td, .open td, .name { display: block; width: auto; padding: 0; border: 0; }
    td[data-label] { display: flex; align-items: center; justify-content: space-between; gap: 14px; text-align: right; }
    td[data-label]::before { content: attr(data-label); font-size: 13px; color: #aaa599; }
    .do .link { min-height: 40px; }
    .status { font-size: 16px; }
    .editor { padding: 16px 14px; }
  }
</style>
