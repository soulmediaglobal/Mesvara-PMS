<!-- Halaman satu karyawan: header identitas, lalu tab. Susunan dan gayanya sama dengan PropertyConfig.svelte. -->
<script>
  import latar from './assets/latar.webp';
  import './config.css';
  import EmployeeAttendance from './EmployeeAttendance.svelte';
  import EmployeeDocuments from './EmployeeDocuments.svelte';
  import EmployeeForm from './EmployeeForm.svelte';
  import EmployeeHistory from './EmployeeHistory.svelte';
  import EmployeePay from './EmployeePay.svelte';
  import { edits, sees } from './access.svelte.js';
  import { shrink } from './photo.js';
  import { api, day, employeeGaps, explain, problem } from './shared.js';

  let { employee: e, positions, tab, flash, open, onSaved, onReload } = $props();

  // staff: hanya untuk karyawan, bukan Owner Mesvara. area: hak akses yang dibutuhkan (access.go).
  // Di HP tabnya jadi bar bawah: paling banyak lima, sisanya di lembar "Lainnya" seperti di PropertyConfig.svelte.
  const ALL = [
    { label: 'Ringkasan', path: '', area: 'karyawan', icon: 'M4 4h7v9H4ZM13 4h7v5h-7ZM13 11h7v9h-7ZM4 15h7v5H4Z' },
    { label: 'Profile', path: 'profile', area: 'karyawan', icon: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8M4.5 20.5a7.5 7.5 0 0 1 15 0' },
    { label: 'Penugasan', path: 'penugasan', area: 'karyawan', icon: 'M3 11.5 12 5l9 6.5M5.5 10v10h13V10M10 20v-5h4v5' },
    { label: 'Kehadiran', path: 'kehadiran', area: 'absen', icon: 'M4 6h16v14H4ZM8 3v5M16 3v5M4 10.5h16M9 15l2 2 4-4' },
    { label: 'Dokumen', path: 'dokumen', area: 'dokumen', staff: true, icon: 'M14 3H6v18h12V7ZM14 3v4h4M9 12h6M9 16h4' },
    { label: 'Gaji', path: 'gaji', area: 'gaji', staff: true, icon: 'M3 6.5h18v11H3ZM12 14.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5M6.5 12h.01M17.5 12h.01' },
    { label: 'Histori', path: 'histori', area: 'rekrutmen', staff: true, icon: 'M4 12a8 8 0 1 0 2.5-5.8L4 8.5M4 4v4.5h4.5M12 7.5V12l3 2' },
  ];
  let TABS = $derived(ALL.filter((t) => sees(t.area) && !(t.staff && e.owner)));
  let DOCK = $derived(TABS.length > 5 ? TABS.slice(0, 4) : TABS);
  let REST = $derived(TABS.slice(DOCK.length));
  let sheet = $state();
  let known = $derived(TABS.some((t) => t.path === tab));
  let home = $derived(`/karyawan/${e.id}`);
  const link = (path) => (path ? `${home}/${path}` : home);

  let mode = $state(''); // '', 'ubah', atau 'nonaktif'
  let history = $state(false); // sub menu Penugasan
  let failure = $state('');
  let busy = $state(false);
  let now = $derived(e.assignments.filter((a) => !a.endedOn));
  let past = $derived(e.assignments.filter((a) => a.endedOn));
  let held = $derived(new Set(now.map((a) => a.property)).size);
  // Nama di tim pengelola terlihat oleh akun lain, jadi Super Admin tidak bisa ditugaskan.
  let NOWORK = $derived(e.super ? 'Super Admin tidak ditugaskan ke property, karena nama tim terlihat oleh akun lain.' : 'Belum memegang property. Penugasan diatur di tab Tim Pengelola tiap property.');
  let initials = $derived(e.name.split(' ').filter(Boolean).slice(0, 2).map((w) => w[0].toUpperCase()).join(''));

  $effect(() => {
    tab;
    mode = '';
    failure = '';
    history = false;
    sheet?.close();
  });

  let missing = $derived(employeeGaps(e, sees));

  function done(data, message) {
    mode = '';
    onSaved(data, message);
  }
  async function activate() {
    if (busy) return;
    busy = true;
    failure = '';
    const { status, data } = await api('PUT', `/api/karyawan/${e.id}`, { ...e, active: true });
    busy = false;
    if (status === 200) done(data, `${e.name} diaktifkan lagi.`);
    else ({ failure } = explain(status, data));
  }
  const reload = () => { mode = ''; onReload(); };

  let uploading = $state(false);
  let photoError = $state('');
  async function upload(event) {
    const file = event.currentTarget.files[0];
    event.currentTarget.value = '';
    if (!file || uploading) return;
    uploading = true;
    photoError = '';
    try {
      const body = await shrink(file).catch(() => null);
      if (!body) throw 'Foto tidak bisa dibaca. Pakai JPG, PNG, atau WebP.';
      const res = await fetch('/api/berkas/foto', { method: 'POST', body, headers: { 'Content-Type': 'image/jpeg' } }).catch(() => ({ status: 0 }));
      if (!res.ok) throw problem(res.status);
      const { status, data } = await api('PUT', `/api/karyawan/${e.id}/foto`, { photo: (await res.json()).id });
      if (status !== 200) throw explain(status, data).failure;
      onSaved(data, 'Foto profil tersimpan.');
    } catch (message) {
      photoError = typeof message === 'string' ? message : problem(-1);
    }
    uploading = false;
  }
</script>

<svelte:window onresize={() => { if (innerWidth > 900) sheet?.close(); }} />

{#snippet icon(d)}<svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path {d} /></svg>{/snippet}
{#snippet line(label, value)}<p class="line"><span class="soft">{label}</span><b class={!value && 'none'}>{value || 'Belum diisi'}</b></p>{/snippet}
{#snippet place(a)}{#if a.slug}<a class="from" href="/management-property/{a.slug}/tim" onclick={(event) => open(event, `/management-property/${a.slug}/tim`)}>{a.property}</a>{:else}<b>{a.property}</b>{/if}{/snippet}

<div class="cfg">
<!-- Di HP header lengkap hanya tampil di Ringkasan. -->
<header class={['hero', tab !== '' && 'slim']}>
  <img class="banner" src={latar} alt="" />
  <div class="fade"></div>
  <div class="words">
    <a class="back" href="/karyawan/data" onclick={(event) => open(event, '/karyawan/data')}><svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true"><path d="M14 8H2M7 3 2 8l5 5" /></svg>Kembali ke daftar</a>
    <div class="foot">
      <div class="face">{#if e.photo}<img src="/api/karyawan/{e.id}/foto?v={e.photo}" alt="Foto {e.name}" />{:else}<span aria-hidden="true">{initials}</span>{/if}</div>
      <div class="name">
        <div class="title">
          <h1 class={e.name.length > 26 && 'long'}>{e.name}</h1>
          {#if e.super || e.owner || e.status}<span class="kind">{e.super ? 'Super Admin' : e.owner ? 'Owner Mesvara' : e.status}</span>{/if}
        </div>
        <p class="meta">{#if !e.owner}<span>{e.position || 'Posisi belum diisi'}</span>{/if}<span>{e.phone || 'Nomor HP belum diisi'}</span></p>
        <p class="meta"><span>{e.super ? 'Hanya terlihat oleh r00t' : held ? `${held} property` : 'Belum memegang property'}</span>{#if !e.active}<span>{e.leftOn ? `Keluar ${day(e.leftOn)}` : 'Sudah keluar'}</span>{:else if e.joinedOn}<span>Bekerja sejak {day(e.joinedOn)}</span>{/if}</p>
      </div>
      {#if edits('karyawan')}<div class="change">
        <label class={['edge', uploading && 'busy']}><input type="file" accept="image/*" disabled={uploading} onchange={upload} /><span role="status">{uploading ? 'Mengunggah…' : e.photo ? 'Ganti foto' : 'Tambah foto'}</span></label>
        {#if photoError}<p class="warn" role="alert">{photoError}</p>{/if}
      </div>{/if}
      <span class={['state', e.active && 'on']}>{e.active ? 'Aktif' : 'Nonaktif'}</span>
    </div>
  </div>
</header>

<div class="content">
  <nav class="tabs" aria-label="Bagian karyawan">
    {#each TABS as t (t.path)}<a href={link(t.path)} aria-current={t.path === tab ? 'page' : undefined} onclick={(event) => open(event, link(t.path))}>{t.label}</a>{/each}
  </nav>
  {#if flash}<p class="flash" role="status">{flash}</p>{/if}

  {#if !known}
    <p class="notice">{ALL.some((t) => t.path === tab) ? 'Akun ini tidak punya akses ke bagian ini.' : 'Halaman ini tidak ditemukan.'}</p>
  {:else if tab === ''}
    <div class="top"><h2>Ringkasan</h2></div>
    <div class="cols">
      <section>
        <h3>Property yang dipegang</h3>
        {#each now as a (a)}<p class="line">{@render place(a)}<span class="soft">{a.role}</span></p>{:else}<p class="soft gap">{NOWORK}</p>{/each}
      </section>
      <section>
        <h3>Perlu dilengkapi</h3>
        {#each missing as [name, to] (name)}
          <p class="line"><span class="soft">{name}</span>{#if to && to !== tab}<a class="from" href={link(to)} onclick={(event) => open(event, link(to))}>Belum diisi</a>{:else}<span class="warn">Belum ada</span>{/if}</p>
        {:else}<p class="good gap">Semua data sudah lengkap.</p>{/each}
      </section>
    </div>
  {:else if tab === 'profile'}
    {#if mode}{#key mode}<EmployeeForm employee={e} {positions} leaving={mode === 'nonaktif'} onSaved={done} onReload={reload} onCancel={() => (mode = '')} />{/key}
    {:else}
      <div class="top"><h2>Profile</h2>
        {#if edits('karyawan')}<div class="buttons"><button type="button" class="edge" onclick={() => (mode = 'ubah')}>Ubah data</button>
          {#if !e.super}<button type="button" class="edge" disabled={busy} onclick={() => (e.active ? (mode = 'nonaktif') : activate())}>{e.active ? 'Nonaktifkan' : 'Aktifkan lagi'}</button>{/if}</div>{/if}
      </div>
      {#if failure}<p class="warn fail" role="alert">{failure} <button type="button" onclick={reload}>Muat data terbaru</button></p>{/if}
      <div class="cols">
        <section>
          <h3>Pribadi</h3>
          {@render line('Nama', e.name)}
          {@render line('Nomor HP', e.phone)}
          {@render line('Email', e.email)}
          {@render line('Alamat', e.address)}
        </section>
        <section>
          <h3>Pekerjaan</h3>
          {#if !e.owner}
            {@render line('Posisi', e.position)}
            {@render line('Status kerja', e.status)}
            {@render line('Tanggal masuk', e.joinedOn && day(e.joinedOn))}
            {#if e.contractFrom || e.status === 'Kontrak'}{@render line('Kontrak mulai', e.contractFrom && day(e.contractFrom))}{/if}
            {#if e.status === 'Kontrak'}{@render line('Kontrak berakhir', e.contractUntil && day(e.contractUntil))}{/if}
            {#if e.probationUntil}{@render line('Masa percobaan sampai', day(e.probationUntil))}{/if}
          {/if}
          {#if !e.active}{@render line('Tanggal keluar', e.leftOn && day(e.leftOn))}{/if}
          <p class="line"><span class="soft">Akun login</span><b class={!e.username && 'none'}>{e.username || 'Belum punya'}</b></p>
        </section>
        <section>
          <h3>Kontak Darurat</h3>
          {@render line('Nama', e.emergencyName)}
          {@render line('Nomor HP', e.emergencyPhone)}
        </section>
      </div>
    {/if}
  {:else if tab === 'penugasan'}
    <div class="top"><h2>Penugasan</h2>
      <div class="pick" role="group" aria-label="Penugasan yang ditampilkan">
        <button type="button" class={!history && 'on'} aria-pressed={!history} onclick={() => (history = false)}>Sekarang</button>
        <button type="button" class={history && 'on'} aria-pressed={history} onclick={() => (history = true)}>Riwayat</button>
      </div></div>
    {#each history ? past : now as a (a)}
      <div class="item">
        <div class="what">{@render place(a)}<p class="role">{a.role}</p></div>
        <p class="soft">{a.startedOn ? day(a.startedOn) : 'Tanggal mulai belum diisi'}{a.endedOn ? ` sampai ${day(a.endedOn)}` : a.startedOn ? ' sampai sekarang' : ''}</p>
      </div>
    {:else}<p class="notice">{history ? 'Belum ada penugasan yang selesai.' : NOWORK}</p>{/each}
  {:else if tab === 'kehadiran'}
    <EmployeeAttendance employee={e} {open} />
  {:else if tab === 'dokumen'}
    <EmployeeDocuments employee={e} onSaved={done} />
  {:else if tab === 'gaji'}
    <EmployeePay employee={e} onSaved={done} />
  {:else}
    <EmployeeHistory employee={e} {open} />
  {/if}
</div>

<nav class="dock" aria-label="Bagian karyawan" style:grid-template-columns="repeat({DOCK.length + (REST.length ? 1 : 0)}, minmax(0, 1fr))">
  {#each DOCK as t (t.path)}<a href={link(t.path)} aria-current={t.path === tab ? 'page' : undefined} onclick={(event) => open(event, link(t.path))}>{@render icon(t.icon)}{t.label}</a>{/each}
  {#if REST.length}<button type="button" class={[REST.some((t) => t.path === tab) && 'now']} aria-haspopup="dialog" onclick={() => sheet.showModal()}>{@render icon('M5 12h.01M12 12h.01M19 12h.01')}Lainnya</button>{/if}
</nav>
<!-- Klik di area gelap mengenai dialog-nya sendiri, bukan isinya. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog bind:this={sheet} aria-label="Bagian lainnya" onclick={(event) => { if (event.target === sheet) sheet.close(); }}>
  <div class="sheet">
    <p><b>{e.name}</b><button type="button" class="edge" onclick={() => sheet.close()}>Tutup</button></p>
    {#each REST as t (t.path)}<a href={link(t.path)} aria-current={t.path === tab ? 'page' : undefined} onclick={(event) => { if (t.path === tab) sheet.close(); open(event, link(t.path)); }}>{t.label}</a>{/each}
  </div>
</dialog>
</div>

<style>
  /* Sama dengan .hero, .tabs, dan .dock di PropertyConfig.svelte. */
  .hero { --tall: clamp(150px, 25vh, 240px); position: relative; min-height: var(--tall); overflow: hidden; }
  .banner { position: absolute; top: 0; right: 0; width: 76%; height: 100%; object-fit: cover; }
  .fade { position: absolute; inset: 0; background: linear-gradient(transparent 62%, #0b1011 100%), linear-gradient(90deg, #0b1011 24.5%, rgb(11 16 17 / 0.62) 35%, transparent 50%), linear-gradient(200deg, rgb(11 16 17 / 0.6), transparent 26%); }
  .words { position: relative; display: flex; flex-direction: column; justify-content: space-between; gap: 6px; min-height: var(--tall); padding: 10px 28px 18px; }
  .title { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 16px; }
  h1 { max-width: 18em; font-size: clamp(30px, 5vh, 44px); line-height: 1.12; }
  h1.long { max-width: none; font-size: 23px; }
  .meta { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 28px; margin-top: 4px; font-size: 14px; overflow: hidden; }
  .meta span + span { position: relative; }
  .meta span + span::before { content: ''; position: absolute; top: 3px; bottom: 3px; left: -14px; width: 1px; background: #8f8a7d; }
  .kind { padding: 1px 12px; font-size: 13px; font-weight: 600; color: #f3e3bb; background: rgb(44 38 20 / 0.85); border: 1px solid #cfa953; border-radius: 99px; }
  .foot { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 10px 20px; }
  .face { flex: none; display: grid; place-items: center; width: 104px; height: 104px; overflow: hidden; font-family: 'Mesvara Serif', Georgia, serif; font-size: 34px; color: #ebcd88; background: #2c2614; border: 1px solid #cfa953; border-radius: 50%; }
  .face img { width: 100%; height: 100%; object-fit: cover; object-position: center 25%; }
  .name { flex: 1 1 320px; min-width: 0; }
  .state { display: flex; align-items: center; gap: 9px; min-height: 36px; padding: 0 14px; font-size: 14px; font-weight: 600; white-space: nowrap; color: #d8d3c7; background: rgb(11 16 17 / 0.85); border: 1px solid #6b6a62; border-radius: 99px; }
  .state::before { content: ''; width: 9px; height: 9px; background: #a39f94; border-radius: 50%; }
  .state.on { color: #e4f3e6; background: rgb(17 45 32 / 0.9); border-color: #3f7a57; }
  .state.on::before { background: #8fd6a0; }
  .change { display: grid; justify-items: end; gap: 8px; }
  .change p { max-width: 300px; padding: 6px 12px; font-size: 14px; background: rgb(11 16 17 / 0.85); border-radius: 8px; }
  .change label { position: relative; min-height: 36px; padding: 0 12px; font-size: 13px; cursor: pointer; }
  .change label:focus-within { outline: 2px solid #ebcd88; outline-offset: 2px; }
  .change label.busy { cursor: progress; }
  .change input { position: absolute; inset: 0; width: 100%; opacity: 0; cursor: inherit; }
  .change input::file-selector-button { cursor: inherit; }

  .content { padding: 0 28px 8px; }
  .dock, dialog { display: none; }
  .tabs { display: flex; position: sticky; top: 0; z-index: 5; margin-bottom: 22px; background: #0b1011; border-bottom: 1px solid #3b4240; }
  .tabs a { display: grid; align-content: center; min-height: 44px; padding: 0 clamp(8px, 1.6vw - 11px, 18px); font-size: 14px; line-height: 1.3; white-space: nowrap; color: #c5c0b4; border-bottom: 2px solid transparent; }
  .tabs a:first-child { padding-left: 0; }
  .tabs a:hover { color: #f6f0e5; }
  .tabs a:focus-visible { outline-offset: -3px; }
  .tabs a[aria-current] { font-weight: 600; color: #ebcd88; border-color: #ebcd88; }
  .flash { margin: -6px 0 14px; font-size: 14px; color: #ebcd88; }

  .cols { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 28px 40px; }
  h3 { margin-bottom: 6px; }
  .buttons { display: flex; flex-wrap: wrap; gap: 8px; }
  .none { font-weight: 400; color: #9d9a91; }
  .from { font-weight: 600; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .role { font-size: 14px; color: #d4cfc3; }
  .gap { margin-top: 10px; font-size: 14px; }
  .fail { margin-bottom: 16px; font-size: 14px; }
  .fail button { color: #ebcd88; text-decoration: underline; }
  /* Sama dengan .pick di InsightTab.svelte. */
  .pick { display: flex; padding: 3px; background: #11181a; border: 1px solid #3b4240; border-radius: 10px; }
  .pick button { min-height: 34px; padding: 0 16px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .pick button:hover { color: #f6f0e5; }
  .pick .on, .pick .on:hover { color: #211a0b; background: #cfa953; }

  @media (max-width: 900px) {
    .banner { width: 100%; }
    .fade { background: linear-gradient(rgb(11 16 17 / 0.6), transparent 34%, rgb(11 16 17 / 0.66) 62%, #0b1011 98%); }
    .words { padding: 4px 16px 14px; }
    .foot { justify-content: flex-start; gap: 12px 14px; }
    .face { width: 72px; height: 72px; font-size: 24px; }
    .name { flex: 1 1 200px; }
    h1 { font-size: 26px; }
    .state { min-height: 30px; padding: 0 12px; font-size: 13px; }
    .change { position: absolute; top: 8px; right: 16px; }
    .content { padding: 0 16px 8px; }
    .tabs { display: none; }
    .cols { grid-template-columns: 1fr; }

    /* Selain di Ringkasan: cukup kembali, nama, dan status. */
    .hero { margin-bottom: 16px; }
    .slim { --tall: 0px; border-bottom: 1px solid #2b3231; }
    .slim :is(.banner, .fade, .meta, .kind, .change, .face) { display: none; }
    .slim .words { gap: 0; padding: 4px 16px 12px; }
    .slim .foot { flex-wrap: nowrap; align-items: center; justify-content: space-between; gap: 12px; }
    .slim .name { flex: 1 1 0; }
    .slim h1 { font-size: 24px; }
    .slim h1.long { font-size: 19px; }

    .dock { position: fixed; right: 0; bottom: 0; left: 0; z-index: 6; display: grid; padding: 0 4px env(safe-area-inset-bottom); background: #0f1413; border-top: 1px solid #3f3922; }
    .dock :is(a, button) { display: grid; justify-items: center; align-content: center; gap: 3px; min-height: 60px; padding: 0; font: inherit; font-size: 12px; font-weight: 500; color: #c5c0b4; background: none; border: 0; border-top: 2px solid transparent; border-radius: 0; cursor: pointer; }
    .dock button :global(svg) { stroke-width: 3; }
    .dock :is([aria-current], .now) { font-weight: 600; color: #ebcd88; border-color: #ebcd88; }
    .dock :is(a, button):focus-visible { outline-offset: -3px; }
    /* Bar disembunyikan selama mengisi form, sama dengan di PropertyConfig.svelte. */
    .cfg:has(.content :global(:is(form:focus-within, :is(textarea, input:not([type='checkbox'], [type='radio'], [type='file'])):focus))) .dock { display: none; }

    dialog[open] { display: block; }
    dialog { width: 100%; max-width: none; max-height: 85dvh; margin: auto 0 0; padding: 0; color: #f6f0e5; background: #0f1413; border: 0; border-top: 1px solid #6b5a2b; border-radius: 16px 16px 0 0; animation: naik 0.18s ease-out; }
    dialog::backdrop { background: rgb(0 0 0 / 0.62); }
    .sheet { display: grid; gap: 4px; padding: 14px 16px calc(20px + env(safe-area-inset-bottom)); }
    .sheet p { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin: 0 0 8px; padding-left: 12px; font-size: 14px; color: #b5b0a4; }
    .sheet a { display: flex; align-items: center; min-height: 48px; padding: 0 12px; font-size: 15px; font-weight: 500; color: #d4cfc3; border-radius: 8px; }
    .sheet a[aria-current] { font-weight: 600; color: #211a0b; background: #cfa953; }
  }
  @keyframes naik { from { transform: translateY(100%); } }
  @media (prefers-reduced-motion: reduce) { dialog { animation: none; } }
</style>
