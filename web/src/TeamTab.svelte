<!-- Tab Tim Pengelola. Dua tugas pertama wajib, tapi hanya diingatkan. -->
<script>
  import { TEAM_ROLES, api, day, explain, page, problem, today } from './shared.js';
  import SaveBar from './SaveBar.svelte';

  let { property, open, onSaved, onReload } = $props();

  let employees = $state.raw(null);
  let error = $state('');
  let form = $state(null); // { key, at, role, employeeId, startedOn }, at: urutan di tim, null untuk yang baru. Untuk melepas: { key, card, endedOn }
  let before = '';
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let changed = $derived(!!form && JSON.stringify(form) !== before);

  $effect(() => {
    page.unsaved = changed;
    return () => (page.unsaved = false);
  });

  async function load() {
    error = '';
    const { status, data } = await api('GET', '/api/karyawan');
    if (status === 200) employees = data.employees.filter((e) => !e.super);
    else error = problem(status);
  }
  load();

  const same = (a, b) => a.toLowerCase() === b.toLowerCase();
  const fixed = (role) => TEAM_ROLES.some((r) => same(r, role));
  // Tugas wajib selalu tampil di depan, walau belum ada orangnya.
  let cards = $derived.by(() => {
    const team = property.team.map((m, at) => ({ ...m, at }));
    return [
      ...TEAM_ROLES.flatMap((role) => {
        const list = team.filter((m) => same(m.role, role));
        return list.length ? list : [{ role, at: null }];
      }),
      ...team.filter((m) => !fixed(m.role)),
    ];
  });
  const initials = (name) => name.split(' ').slice(0, 2).map((w) => [...w][0]).join('').toUpperCase();
  let choices = $derived((employees ?? []).filter((e) => e.active || e.id === form?.employeeId));

  function edit(card, key) {
    if (changed && !confirm('Isian belum disimpan. Ganti ke tugas lain?')) return;
    form = { key, at: card?.at ?? null, role: card?.role ?? '', employeeId: card?.employeeId ?? 0, startedOn: card?.name ? card.startedOn : today() };
    before = JSON.stringify(form);
    failure = '';
    errors = {};
  }
  function release(card) {
    if (changed && !confirm('Isian belum disimpan. Lanjut melepas anggota lain?')) return;
    form = { key: card.at, card, endedOn: today() };
    before = JSON.stringify(form);
    failure = '';
    errors = {};
  }
  // Orangnya diganti: yang baru mulai hari ini, dan yang lama selesai di tanggal itu.
  let old = $derived(form && !form.card && form.at !== null ? property.team[form.at] : null);
  let replacing = $derived(!!old && form.employeeId !== old.employeeId);
  function pick(value) {
    form.employeeId = value;
    if (old) form.startedOn = value === old.employeeId ? old.startedOn : today();
  }
  async function send(team, message, endedOn = '') {
    if (saving) return;
    saving = true;
    failure = '';
    const { status, data } = await api('PUT', `/api/property/${property.id}/tim`, { team: team.map(({ role, employeeId, startedOn }) => ({ role, employeeId, startedOn })), endedOn, version: property.version });
    saving = false;
    if (status === 200) {
      form = null;
      onSaved(data.property, message);
      return;
    }
    ({ failure, stale, errors } = explain(status, data));
  }
  function save(event) {
    event.preventDefault();
    const team = [...property.team];
    if (form.at === null) team.push(form);
    else team[form.at] = form;
    send(team, 'Tim tersimpan.', replacing ? form.startedOn : '');
  }
  function remove(event) {
    event.preventDefault();
    const { card, endedOn } = form;
    send(property.team.filter((_, at) => at !== card.at), `${card.name} dilepas dari tim.`, endedOn);
  }
  let message = $derived((key) => errors[`team.${form?.at ?? property.team.length}.${key}`]);
</script>

{#snippet editor(lockRole)}
  <form class="vf box" novalidate onsubmit={save}>
    <div class="grid pair">
      <label class="field"><span>Tugas</span><input bind:value={form.role} disabled={lockRole} maxlength="60" autocomplete="off" placeholder="Misalnya Tukang kebun" aria-invalid={message('role') ? 'true' : undefined} />
        {#if message('role')}<small class="wrong">{message('role')}</small>{/if}</label>
      <label class="field"><span>Karyawan</span>
        <select value={form.employeeId} onchange={(e) => pick(Number(e.currentTarget.value))} aria-invalid={message('employeeId') ? 'true' : undefined}>
          <option value={0} disabled>Pilih karyawan</option>
          {#each choices as e (e.id)}<option value={e.id}>{e.name}{e.owner ? ', Owner Mesvara' : e.position ? `, ${e.position}` : ''}{e.active ? '' : ' (nonaktif)'}</option>{/each}
        </select>
        {#if message('employeeId')}<small class="wrong">{message('employeeId')}</small>{/if}</label>
      <label class="field"><span>Mulai bertugas<em>&nbsp;(opsional)</em></span><input type="date" bind:value={form.startedOn} aria-invalid={message('startedOn') || errors.endedOn ? 'true' : undefined} />
        {#if message('startedOn') || errors.endedOn}<small class="wrong">{message('startedOn') ?? errors.endedOn}</small>{/if}</label>
    </div>
    {#if replacing}<p class="hint">Penugasan {old.name} selesai {form.startedOn ? day(form.startedOn) : 'hari ini'}, dan tetap tercatat di riwayatnya.</p>{/if}
    <SaveBar label="Simpan tim" {saving} {changed} {failure} {stale} onReload={() => { form = null; failure = ''; onReload(); load(); }} onCancel={() => { form = null; failure = ''; }} />
  </form>
{/snippet}
{#snippet releaser()}
  <form class="vf box" novalidate onsubmit={remove}>
    <h2>Lepas {form.card.name} dari tugas {form.card.role}?</h2>
    <p class="hint">Penugasannya tetap tercatat di riwayat karyawan.</p>
    <div class="grid pair"><label class="field"><span>Selesai bertugas</span><input type="date" bind:value={form.endedOn} aria-invalid={errors.endedOn ? 'true' : undefined} />
      {#if errors.endedOn}<small class="wrong">{errors.endedOn}</small>{/if}</label></div>
    <SaveBar label="Lepas dari tim" {saving} {failure} {stale} onReload={() => { form = null; failure = ''; onReload(); load(); }} onCancel={() => { form = null; failure = ''; }} />
  </form>
{/snippet}

<section>
  <div class="top">
    <div><h2>Tim Pengelola</h2><p class="soft">PIC Utama dan Cleaning Service sebaiknya selalu ada. Nama diambil dari menu Karyawan.</p></div>
    {#if employees?.length}<button type="button" class="edge" onclick={() => edit(null, 'baru')}>Tambah anggota</button>{/if}
  </div>
  {#if error}<p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if employees && !employees.some((e) => e.active)}<p class="notice gap">Belum ada karyawan aktif. <a href="/karyawan/data" onclick={(e) => open(e, '/karyawan/data')}>Tambahkan di menu Karyawan</a></p>{/if}
  {#if failure && !form}<p class="warn gap" role="alert">{failure} {#if stale}<button type="button" class="reload" onclick={() => { failure = ''; onReload(); }}>Muat data terbaru</button>{/if}</p>{/if}
  {#if form?.card}{@render releaser()}{:else if form}{@render editor(form.key !== 'baru' && fixed(form.role))}{/if}
  <div class="cards">
    {#each cards as c (c.at ?? c.role)}
      <article class={[c.at === null && 'empty', form && form.key === (c.at ?? c.role) && 'now']}>
        <div class="head"><span class="face" aria-hidden="true">{c.name ? initials(c.name) : '?'}</span>{#if fixed(c.role)}<span class="soft">Wajib</span>{/if}</div>
        <div><h3>{c.name ?? 'Belum ada orangnya'}</h3><p class="role">{c.role}</p>
          <p class="soft">{c.name ? c.phone || 'Nomor HP belum diisi' : 'Pilih dari daftar karyawan'}</p>{#if c.name}<p class="soft">{c.startedOn ? `Bertugas sejak ${day(c.startedOn)}` : 'Tanggal mulai belum diisi'}</p>{/if}{#if c.name && !c.active}<p class="warn small-text">Sudah nonaktif, perlu diganti</p>{/if}</div>
        {#if employees?.length}
          <div class="do"><button type="button" class="edge" aria-label="{c.name ? 'Ubah' : 'Pilih'} {c.role}" onclick={() => edit(c, c.at ?? c.role)}>{c.name ? 'Ubah' : 'Pilih karyawan'}</button>
            {#if c.name}<button type="button" class="edge" disabled={saving} aria-label="Lepas {c.name}" onclick={() => release(c)}>Lepas</button>{/if}</div>
        {/if}
      </article>
    {/each}
  </div>
</section>

<style>
  .top .soft { margin-top: 4px; }
  .gap { margin-bottom: 18px; }
  .reload { color: #ebcd88; text-decoration: underline; }
  .cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 260px), 1fr)); gap: 14px; }
  article { display: grid; gap: 12px; align-content: space-between; padding: 16px; overflow-wrap: anywhere; background: #11181a; border: 1px solid #3b4240; border-radius: 12px; }
  article.empty { background: none; border-style: dashed; border-color: #6e4a3a; }
  article.now { border-color: #ebcd88; }
  .head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
  .face { display: grid; place-items: center; width: 48px; height: 48px; font-family: 'Mesvara Serif', Georgia, serif; font-size: 18px; color: #211a0b; background: #d9bd7a; border-radius: 50%; }
  .empty .face { color: #ffb499; background: #2a201b; }
  h3 { font-size: 18px; }
  .role { margin-top: 2px; font-size: 14px; color: #ebcd88; }
  .vf .hint + .grid { margin-top: 16px; }
  .small-text { font-size: 13px; }
  .do { display: flex; gap: 8px; }
  .do button:first-child { flex: 1; }
</style>
