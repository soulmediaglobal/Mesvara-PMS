<!-- Menu Manajemen Pengguna: Data Pengguna berisi akun login dari pegawai atau pengguna baru, dan sub menu Hak Akses (isinya dari access.go). -->
<script>
  import './config.css';
  import './form.css';
  import SaveBar from './SaveBar.svelte';
  import { api, explain, minute, page, problem } from './shared.js';

  let { path, user, open } = $props();

  let access = $derived(path === '/manajemen-pengguna/hak-akses');
  let data = $state.raw(null); // { accounts, staff, types }
  let error = $state('');
  let flash = $state('');
  let search = $state('');
  let form = $state(null); // mode: 'baru', 'ubah', atau 'password'
  let before = $state('');
  let show = $state(false);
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
    const res = await api('GET', '/api/pengguna');
    if (res.status === 200) data = res.data;
    else error = problem(res.status);
  }
  load();

  const LEVELS = { ubah: 'Ubah', lihat: 'Lihat', sebagian: 'Lihat sebagian' };
  const typeName = (role) => (role === 'super_admin' ? 'Super Admin' : role);
  let words = $derived(search.toLowerCase().split(/\s+/).filter(Boolean));
  let shown = $derived((data?.accounts ?? []).filter((a) => words.every((w) => `${a.name} ${a.username} ${a.email} ${typeName(a.role)}`.toLowerCase().includes(w))));
  let staff = $derived(form?.mode === 'baru' && form.kind === 'pegawai' ? data.staff.find((s) => s.id === form.employeeId) : null);
  // Yang sudah terisi di data pegawai tidak bisa diubah dari sini.
  let fixed = $derived(form?.kind !== 'pegawai' ? {} : form.mode === 'ubah' ? form.own : { name: true, phone: !staff || !!staff.phone, email: !staff || !!staff.email });

  function start(next) {
    if (changed && !confirm('Isian belum disimpan. Ganti?')) return;
    form = next;
    before = JSON.stringify(next);
    show = false;
    failure = flash = '';
    stale = false;
    errors = {};
    scrollTo({ top: 0, behavior: 'smooth' });
  }
  const add = () => start({ mode: 'baru', kind: data.staff.length ? 'pegawai' : 'baru', role: '', employeeId: null, name: '', phone: '', email: '', username: '', password: '' });
  const edit = (a) => start({ mode: 'ubah', kind: a.employeeId ? 'pegawai' : 'baru', own: { name: true, phone: !!a.phone, email: !!a.email }, id: a.id, version: a.version, role: a.role, employeeId: a.employeeId, name: a.name, phone: a.phone, email: a.email, username: a.username });
  const reset = (a) => start({ mode: 'password', id: a.id, version: a.version, name: a.name || a.username, password: '' });
  function close() {
    form = null;
    failure = '';
    errors = {};
  }
  function reload() {
    close();
    load();
  }
  function setKind(kind) {
    Object.assign(form, { kind, employeeId: null, name: '', phone: '', email: '' });
    errors = {};
  }
  function pick(id) {
    const s = data.staff.find((x) => x.id === id);
    Object.assign(form, { employeeId: id, name: s?.name ?? '', phone: s?.phone ?? '', email: s?.email ?? '' });
  }

  async function send(method, to, body, message) {
    if (saving) return;
    saving = true;
    failure = flash = '';
    const res = await api(method, `/api/pengguna${to}`, body);
    saving = false;
    if (res.status === 200) {
      data = res.data;
      form = null;
      errors = {};
      flash = message;
      return;
    }
    ({ failure, stale, errors } = explain(res.status, res.data));
  }
  function save(event) {
    event.preventDefault();
    const { mode, kind, own, ...body } = form;
    if (mode === 'password') return send('PUT', `/${form.id}/password`, { password: form.password, version: form.version }, `Password ${form.name} di-reset. Berikan password awalnya, nanti wajib diganti saat masuk.`);
    if (mode === 'baru' && kind === 'pegawai' && !form.employeeId) {
      errors = { employeeId: 'Pilih pegawai.' };
      failure = 'Belum tersimpan. Periksa isian yang ditandai.';
      return;
    }
    send(mode === 'baru' ? 'POST' : 'PUT', mode === 'baru' ? '' : `/${form.id}`, body, mode === 'baru' ? `Akun ${form.username} dibuat. Berikan username dan password awalnya, nanti wajib diganti saat masuk.` : 'Akun tersimpan.');
  }
  function toggle(a) {
    if (a.active && !confirm(`Nonaktifkan akun ${a.username}? Dia langsung keluar dari semua perangkat.`)) return;
    if (changed && !confirm('Isian belum disimpan. Lanjut?')) return;
    form = null;
    send('PUT', `/${a.id}/aktif`, { active: !a.active, version: a.version }, a.active ? `Akun ${a.username} dinonaktifkan.` : `Akun ${a.username} diaktifkan lagi.`);
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}
{#snippet text(key, label, optional, attrs = {})}
  <label class="field"><span>{label}{#if optional}<em>&nbsp;(opsional)</em>{/if}</span><input bind:value={form[key]} autocomplete="off" disabled={!!fixed[key]} aria-invalid={errors[key] ? 'true' : undefined} {...attrs} />{@render wrong(key)}</label>
{/snippet}
{#snippet secret(label)}
  <label class="field"><span>{label}</span><input bind:value={form.password} type={show ? 'text' : 'password'} maxlength="128" autocomplete="new-password" placeholder="Minimal 10 karakter" aria-invalid={errors.password ? 'true' : undefined} />{@render wrong('password')}</label>
{/snippet}
{#snippet reveal()}<label class="same see"><input type="checkbox" bind:checked={show} />Lihat password</label>{/snippet}

<div class="cfg">
  <div class="top"><h1>{access ? 'Hak Akses' : 'Data Pengguna'}</h1>{#if data && !access && !form}<button type="button" class="gold" onclick={add}>Tambah pengguna</button>{/if}</div>
  {#if flash}<p class="flash" role="status">{flash}</p>{/if}
  {#if failure && !form}<p class="warn fail" role="alert">{failure} <button type="button" onclick={reload}>Muat data terbaru</button></p>{/if}

  {#if error}
    <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if data && access}
    <p class="soft about">Yang bisa dibuka tiap jenis akun. Server menolak semua yang tidak tertulis di sini, termasuk lewat alamat langsung. Pembagiannya diubah lewat kode, belum dari halaman ini.</p>
    <div class="scroll">
      <table>
        <thead><tr><th>Bagian</th>{#each data.types as t (t)}<th>{t}<small>{data.accounts.filter((a) => a.role === t && a.active).length} pengguna aktif</small></th>{/each}</tr></thead>
        <tbody>
          {#each data.areas as area (area.key)}
            <tr><th>{area.name}</th>
              {#each data.types as t (t)}{@const level = data.access[t][area.key]}
                <td class={level ?? 'none'}>{LEVELS[level] ?? '-'}{#if area.notes?.[t]}<small>{area.notes[t]}</small>{/if}</td>{/each}</tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="soft about after">r00t bisa membuka semuanya. "Staf Lain" sengaja belum bisa membuka apa pun sampai isinya ditentukan. Absen sendiri tidak butuh hak akses, cukup akunnya tersambung ke data karyawan.</p>
  {:else if data}
    {#if form}
      <form class="vf box" novalidate onsubmit={save}>
        {#if form.mode === 'password'}
          <h2>Reset password {form.name}</h2>
          <p class="hint">Dia langsung keluar dari semua perangkat, dan wajib mengganti password ini saat masuk.</p>
          <div class="grid three">{@render secret('Password awal baru')}</div>
          {@render reveal()}
        {:else}
          <h2>{form.mode === 'baru' ? 'Tambah pengguna' : 'Ubah pengguna'}</h2>
          {#if form.mode === 'baru'}
            <div class="kinds" role="group" aria-label="Tipe pengguna">{#each [['pegawai', 'Dari pegawai'], ['baru', 'Pengguna baru']] as [key, label] (key)}<button type="button" class={form.kind === key ? 'on' : ''} aria-pressed={form.kind === key} onclick={() => setKind(key)}>{label}</button>{/each}</div>
          {/if}
          <div class="grid three">
            <label class="field"><span>Jenis akses</span><select bind:value={form.role} disabled={form.id === user.id} aria-invalid={errors.role ? 'true' : undefined}><option value="" disabled>Pilih jenis akses</option>{#each data.types as t (t)}<option value={t}>{t}</option>{/each}</select>{@render wrong('role')}</label>
            {#if form.mode === 'baru' && form.kind === 'pegawai'}
              <label class="field"><span>Pegawai</span><select value={form.employeeId} onchange={(e) => pick(data.staff[e.currentTarget.selectedIndex - 1]?.id ?? null)} aria-invalid={errors.employeeId ? 'true' : undefined}><option value={null}>{data.staff.length ? 'Pilih pegawai' : 'Semua pegawai sudah punya akun'}</option>{#each data.staff as s (s.id)}<option value={s.id}>{s.name}{s.about ? `, ${s.about}` : ''}</option>{/each}</select>{@render wrong('employeeId')}</label>
            {:else}{@render text('name', 'Nama lengkap', false, { maxlength: 80 })}{/if}
            {@render text('phone', 'Nomor HP', true, { inputmode: 'tel', maxlength: 30, placeholder: fixed.phone ? '' : '0812 3456 7890' })}
            {@render text('email', 'Email', true, { type: 'email', maxlength: 200 })}
            {@render text('username', 'Username', false, { maxlength: 30, autocapitalize: 'none', spellcheck: false, placeholder: 'Misalnya agastya' })}
            {#if form.mode === 'baru'}{@render secret('Password awal')}{/if}
          </div>
          {#if form.mode === 'baru'}{@render reveal()}{/if}
          {#if form.kind === 'pegawai' && form.employeeId}<p class="hint">Nama, nomor HP, dan email mengikuti data pegawai, dan diubah di menu Karyawan. Yang masih kosong bisa dilengkapi di sini.</p>{/if}
        {/if}
        <SaveBar label={form.mode === 'password' ? 'Reset password' : 'Simpan'} {saving} {changed} {failure} {stale} onReload={reload} onCancel={close} />
      </form>
    {/if}
    <label class="find"><span>Cari</span><input type="search" bind:value={search} placeholder="Nama, username, atau jenis akses" autocomplete="off" /></label>
    <div class="list">
      {#each shown as a (a.id)}
        <div class={['person', !a.active && 'off']}>
          <div><h3>{a.name || a.username}{#if a.id === user.id}<span class="tag plain">Akun ini</span>{/if}</h3><p class="soft">{a.username}</p></div>
          <div><p>{typeName(a.role)}</p><p class="soft">{a.role === 'super_admin' ? 'Diatur lewat Terminal' : a.employeeId ? 'Dari pegawai' : 'Pengguna baru'}</p></div>
          <div><p class={a.active ? 'good' : 'warn'}>{a.active ? 'Aktif' : 'Nonaktif'}</p><p class="soft">{a.lastLogin ? `Terakhir masuk ${minute(a.lastLogin)}` : 'Belum pernah masuk'}{a.mustChange ? ', password awal belum diganti' : ''}</p></div>
          {#if a.role !== 'super_admin'}
            <div class="do">
              <button type="button" class="edge" disabled={saving} aria-label="Ubah {a.username}" onclick={() => edit(a)}>Ubah</button>
              {#if a.active}<button type="button" class="edge" disabled={saving} aria-label="Reset password {a.username}" onclick={() => reset(a)}>Reset password</button>{/if}
              {#if a.id !== user.id}<button type="button" class="edge" disabled={saving} aria-label="{a.active ? 'Nonaktifkan' : 'Aktifkan lagi'} {a.username}" onclick={() => toggle(a)}>{a.active ? 'Nonaktifkan' : 'Aktifkan lagi'}</button>{/if}
            </div>
          {/if}
        </div>
      {:else}<p class="notice">Tidak ada pengguna yang cocok. <button type="button" onclick={() => (search = '')}>Tampilkan semua</button></p>{/each}
    </div>
  {/if}
</div>

<style>
  h1 { font-size: 28px; }
  form h2 { margin-bottom: 14px; }
  .about { max-width: 760px; margin-bottom: 16px; font-size: 14px; }
  .flash { margin-bottom: 16px; font-size: 15px; color: #ebcd88; }
  .fail { margin-bottom: 16px; font-size: 14px; }
  .fail button { color: #ebcd88; text-decoration: underline; }
  .hint { margin: 10px 0; }
  .see { margin: 12px 0 0; }
  .kinds { display: inline-flex; margin-bottom: 16px; padding: 3px; background: #0b1011; border: 1px solid #3b4240; border-radius: 10px; }
  .kinds button { min-height: 38px; padding: 0 18px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .kinds .on { color: #211a0b; background: #cfa953; }
  .find { display: grid; gap: 7px; max-width: 340px; margin-bottom: 16px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .find input { width: 100%; height: 44px; padding: 0 13px; font: inherit; font-size: 15px; font-weight: 400; color: #f6f0e5; background: #0c1110; border: 1px solid #766b4c; border-radius: 8px; appearance: none; }
  .list { overflow: hidden; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .list .notice { border: 0; }
  .person { display: grid; grid-template-columns: minmax(0, 1.2fr) minmax(0, 0.9fr) minmax(0, 1.3fr) minmax(0, 340px); gap: 8px 18px; align-items: center; padding: 14px 18px; font-size: 14px; overflow-wrap: anywhere; }
  .person + .person { border-top: 1px solid #2f2c1e; }
  .do { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; }
  .do .edge { padding: 0 11px; font-size: 13px; }
  .off :is(h3, p:not(.warn)) { color: #9d9a91; }
  .scroll { overflow-x: auto; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  table { width: 100%; min-width: 860px; border-collapse: collapse; font-size: 14px; }
  :is(th, td) { padding: 12px 14px; text-align: left; vertical-align: top; }
  thead th { font-size: 13px; font-weight: 600; color: #ebcd88; }
  tbody th { position: sticky; left: 0; font-weight: 600; background: #0f1413; }
  tbody tr { border-top: 1px solid #2f2c1e; }
  :is(th, td) small { display: block; margin-top: 2px; font-size: 12px; font-weight: 400; color: #aaa599; }
  .ubah { font-weight: 600; color: #f0d99f; }
  .none { color: #77766f; }
  .after { margin-top: 14px; }
  @media (max-width: 1000px) {
    .person { grid-template-columns: minmax(0, 1fr); }
    .do { justify-content: flex-start; }
    .find input { font-size: 16px; }
  }
</style>
