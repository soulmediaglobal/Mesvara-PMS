<script>
  import AbsenDulu from './AbsenDulu.svelte';
  import Beranda from './Beranda.svelte';
  import GantiLatar from './GantiLatar.svelte';
  import Jam from './Jam.svelte';
  import logo from './assets/logo-mesvara.webp';
  import logoVilacation from './assets/logo-vilacation.webp';
  import Pendaftaran from './Pendaftaran.svelte';
  import Karyawan from './Karyawan.svelte';
  import Konfigurasi from './Konfigurasi.svelte';
  import LogAktivitas from './LogAktivitas.svelte';
  import ManagementProperty from './ManagementProperty.svelte';
  import Overview from './Overview.svelte';
  import Pengguna from './Pengguna.svelte';
  import { absen, checkPermits, loadAbsen } from './absen.svelte.js';
  import { edits, reads, sees } from './access.svelte.js';
  import { page, canLeave } from './shared.js';

  let { user, onNavigate, onLogout } = $props();

  // Beranda adalah halaman pertama untuk semua akun, jadi tidak punya area.
  // area: bagian di access.go. Menu yang tidak boleh dibuka akun ini tidak tampil, dan server juga menolaknya.
  // Menu yang punya children tidak punya halaman sendiri, hanya membuka dan menutup sub menunya. Halaman utamanya ada di sub menu pertama.
  const ALL = [
    { path: '/', label: 'Beranda', icon: 'M3.5 11 12 4l8.5 7M6 9.5V20h12V9.5M10 20v-5h4v5' },
    { path: '/dashboard', label: 'Dashboard', area: 'dashboard', icon: 'M4 4h7v9H4ZM13 4h7v5h-7ZM13 11h7v9h-7ZM4 15h7v5H4Z' },
    { path: '/pendaftaran-property', label: 'Pendaftaran Property', area: 'pendaftaran', icon: 'M3 10.5 12 4l9 6.5M5.5 9v11h13V9M12 11.5v5M9.5 14h5' },
    { path: '/management-property', label: 'Management Property', area: 'ruangan', icon: 'M4 7h9M17 7h3M4 17h3M11 17h9M13 7a2 2 0 1 0 4 0 2 2 0 1 0-4 0M7 17a2 2 0 1 0 4 0 2 2 0 1 0-4 0' },
    { path: '/karyawan', label: 'Karyawan', area: 'karyawan', icon: 'M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7M2.5 20a6.5 6.5 0 0 1 13 0M16 4.3a3.5 3.5 0 0 1 0 6.4M18.5 14.5a6.5 6.5 0 0 1 3 5.5', children: [{ path: '/karyawan/data', label: 'Data Karyawan', area: 'karyawan', also: /^\/karyawan\/\d/ }, { path: '/karyawan/absen', label: 'Absen', area: 'absen', read: true }, { path: '/karyawan/rekrutmen', label: 'Rekrutmen', area: 'rekrutmen' }, { path: '/karyawan/posisi', label: 'Setting Posisi Karyawan', area: 'karyawan', edit: true }] },
    { path: '/manajemen-pengguna', label: 'Manajemen Pengguna', area: 'pengguna', icon: 'M10 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7M3.5 20a6.5 6.5 0 0 1 9-6M18 13.5l3.5 1.3v2.4c0 2-1.4 3.4-3.5 4.3-2.1-.9-3.5-2.3-3.5-4.3v-2.4Z', children: [{ path: '/manajemen-pengguna/data', label: 'Data Pengguna', area: 'pengguna' }, { path: '/manajemen-pengguna/hak-akses', label: 'Hak Akses', area: 'pengguna' }] },
    { path: '/konfigurasi', label: 'Konfigurasi', area: 'konfigurasi', icon: 'M12 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7M12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M5.3 5.3l2.1 2.1M16.6 16.6l2.1 2.1M5.3 18.7l2.1-2.1M16.6 7.4l2.1-2.1M12 18.5a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13' },
    { path: '/log-aktivitas', label: 'Log Aktivitas', area: 'log', icon: 'M4 12a8 8 0 1 0 2.5-5.8L4 8.5M4 4v4.5h4.5M12 7.5V12l3 2' },
  ];
  const shown = (m) => !m.area || (m.edit ? edits : m.read ? reads : sees)(m.area);
  let MENU = $derived(ALL.filter(shown).map((m) => {
    const children = m.children?.filter(shown);
    return children?.length ? { ...m, children } : { ...m, children: undefined };
  }));

  // Alamat lama pendaftaran dan alamat menu yang sekarang hanya drop down dialihkan, supaya link yang sudah tersimpan tetap jalan.
  function real(to) {
    const now = to.replace(/^\/pendaftaran-villa(?=\/|$)/, '/pendaftaran-property');
    return ALL.find((m) => m.children && m.path === now.replace(/\/+$/, ''))?.children[0].path ?? now;
  }
  function current() {
    const now = real(location.pathname);
    if (now !== location.pathname) history.replaceState(null, '', now);
    return now;
  }
  let path = $state(current());
  let active = $derived(MENU.find((m) => path === m.path || path.startsWith(m.path + '/')));

  const within = (c) => path === c.path || path.startsWith(c.path + '/') || !!c.also?.test(path);
  let child = $derived(active?.children?.find(within));
  // Sub menu yang tidak boleh dibuka tetap ditolak walau alamatnya diketik.
  let barred = $derived(ALL.flatMap((m) => m.children ?? []).some((c) => within(c) && !shown(c)));
  let expanded = $state({});

  // Ikuti halaman yang dibuka, termasuk lewat tautan langsung dan tombol Back.
  $effect(() => {
    if (child || active?.children) expanded[active.path] = true;
  });

  // Karyawan yang belum absen masuk hari ini wajib mengizinkan kamera dan lokasi dulu. Yang sudah absen dari HP tetap bisa memakai laptop.
  absen.data = null;
  absen.error = '';
  let checked = $state(false);
  const recheck = () => Promise.all([loadAbsen(), checkPermits()]);
  recheck().then(() => (checked = true));
  $effect(() => {
    const timer = setInterval(() => { if (!document.hidden) loadAbsen(); }, 600000); // hari bisa berganti selagi halamannya terbuka
    return () => clearInterval(timer);
  });
  let locked = $derived(!!absen.data?.required && absen.data.next === 'masuk' && !absen.allowed);

  // Beranda tidak memakai sidebar, karena semua menunya sudah ada di halamannya.
  let home = $derived(path === '/' || locked || !checked);
  // Halaman konfigurasi property dan profile karyawan memakai banner selebar halaman.
  let wide = $derived(!home && (path.startsWith('/management-property/') || (/^\/karyawan\/\d/.test(path) && reads('karyawan'))));

  function open(event, to) {
    // Buka di tab baru tetap berjalan seperti biasa.
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.button !== 0) return;
    event.preventDefault();
    go(to);
  }

  // Menu di HP: panel yang dibuka dari tombol burger.
  let drawer;

  function go(to, replace = false) {
    drawer.close();
    if (!canLeave()) return;
    to = real(to);
    if (replace) history.replaceState(null, '', to);
    else if (to !== path) history.pushState(null, '', to);
    path = to;
    scrollTo(0, 0);
    onNavigate();
  }

  // Mengganti alamat tanpa pindah halaman, misalnya dari nomor ke nama property.
  function tidy(to) {
    to = real(to);
    history.replaceState(null, '', to);
    path = to;
  }

  // Tombol Back di browser. Kalau batal pergi, alamatnya dikembalikan.
  function onBack() {
    drawer.close();
    if (canLeave()) path = current();
    else history.pushState(null, '', path);
  }

  let leaving = $state(false);
  let failed = $state(false);

  async function logout() {
    if (!canLeave()) return;
    leaving = true;
    failed = false;
    try {
      const res = await fetch('/api/logout', { method: 'POST' });
      if (!res.ok) throw new Error();
      onLogout();
    } catch {
      failed = true;
      leaving = false;
    }
  }
</script>

<svelte:head><title>{child?.label ?? active?.label ?? 'Beranda'} · Mesvara</title></svelte:head>
<svelte:document onvisibilitychange={() => { if (!document.hidden) recheck(); }} />
<svelte:window onpopstate={onBack} onbeforeunload={(e) => { if (page.unsaved) e.preventDefault(); }} onresize={() => { if (innerWidth > 900) drawer.close(); }} />

{#snippet icon(d)}
  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path {d} /></svg>
{/snippet}

{#snippet menu()}
  <nav aria-label="Menu utama">
    {#each MENU as item (item.path)}
      <div>
        {#if item.children}
          <button type="button" class={['parent', item === active && 'on']} aria-expanded={!!expanded[item.path]} onclick={() => (expanded[item.path] = !expanded[item.path])}>
            {@render icon(item.icon)}
            <span>{item.label}</span>
            <svg class="arrow" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
              stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="m9 5 7 7-7 7" />
            </svg>
          </button>
        {:else}
          <a href={item.path} aria-current={item === active ? 'page' : undefined} onclick={(e) => open(e, item.path)}>{@render icon(item.icon)}{item.label}</a>
        {/if}
        {#if item.children && expanded[item.path]}
          <div class="submenu">
            {#each item.children as sub (sub.path)}
              <a class="sub" href={sub.path} aria-current={sub === child ? 'page' : undefined} onclick={(e) => open(e, sub.path)}>{sub.label}</a>
            {/each}
          </div>
        {/if}
      </div>
    {/each}
  </nav>
{/snippet}

{#snippet exit()}
  {#if failed}<p role="alert">Belum bisa keluar. Coba lagi.</p>{/if}
  <button type="button" onclick={logout} disabled={leaving}>
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"
      stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <path d="M10 4H5v16h5M15 8l4 4-4 4M19 12H9" />
    </svg>
    Keluar
  </button>
{/snippet}

<div class={['shell', wide && 'wide', home && 'home']}>
  {#if !home}<aside>
    <a class="brand" href="/" onclick={(e) => open(e, '/')}>
      <img src={logo} alt="Mesvara, ke beranda" width="98" height="110" />
    </a>
    {@render menu()}
  </aside>{/if}

  <header>
    {#if home}<Jam /><div class="right"><GantiLatar userId={user.id} />{@render exit()}</div>{:else}{@render exit()}{/if}
  </header>

  <div class="top">
    {#if home}<Jam />{:else}<button type="button" aria-haspopup="dialog" onclick={() => drawer.showModal()}>
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
        <path d="M4 6h16M4 12h16M4 18h16" />
      </svg>
      Menu
    </button>{/if}
    {#if !home}<a href="/" onclick={(e) => open(e, '/')}><img src={logo} alt="Mesvara, ke beranda" width="98" height="110" /></a>{/if}
    {#if home}<div class="right"><GantiLatar userId={user.id} />{@render exit()}</div>{:else}<span>{child?.label ?? active?.label ?? ''}</span>{/if}
  </div>

  <!-- Klik di area gelap mengenai dialog-nya sendiri, bukan isinya. -->
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
  <dialog bind:this={drawer} aria-label="Menu" onclick={(e) => { if (e.target === drawer) drawer.close(); }}>
    <div class="panel">
      <div class="close">
        <img src={logo} alt="" width="98" height="110" />
        <button type="button" onclick={() => drawer.close()}>
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
            <path d="M6 6l12 12M18 6 6 18" />
          </svg>
          Tutup
        </button>
      </div>
      {@render menu()}
      <div class="exit">{@render exit()}</div>
    </div>
  </dialog>

  <main aria-label={child?.label ?? active?.label ?? 'Mesvara'}>
    <div class="body">
    {#if !checked}<!-- menunggu keterangan absen, supaya menunya tidak sempat terlihat -->
    {:else if locked}<AbsenDulu name={user.name || user.username} />
    {:else if !active || barred}
      <p class="barred">Akun ini tidak punya akses ke halaman ini. <a href={MENU[0].path} onclick={(e) => open(e, MENU[0].path)}>Buka {MENU[0].label}</a></p>
    {:else if active.path === '/'}
      <Beranda {user} menu={MENU.slice(1)} {open} />
    {:else if active.path === '/dashboard'}
      <Overview {open} />
    {:else if active?.path === '/pendaftaran-property'}
      <Pendaftaran {path} {open} {go} />
    {:else if active?.path === '/management-property'}
      <ManagementProperty {path} {open} {go} {tidy} />
    {:else if active?.path === '/karyawan'}
      <Karyawan {path} {open} {go} />
    {:else if active?.path === '/manajemen-pengguna'}
      <Pengguna {path} {user} {open} />
    {:else if active?.path === '/konfigurasi'}
      <Konfigurasi {path} {open} />
    {:else if active?.path === '/log-aktivitas'}
      <LogAktivitas />
    {/if}
    </div>
    <footer>Powered by <img src={logoVilacation} alt="Vilacation" width="93" height="22" /></footer>
  </main>
</div>

<style>
  .barred { padding: 20px; font-size: 15px; color: #d4cfc3; background: rgb(15 20 19 / 0.88); border: 1px solid #3f3922; border-radius: 12px; }
  .barred a { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .shell {
    display: grid;
    grid-template-columns: 232px minmax(0, 1fr);
    grid-template-rows: auto 1fr;
    min-height: 100vh;
    min-height: 100dvh;
    color: #f6f0e5;
    letter-spacing: -0.012em;
    background: linear-gradient(rgb(12 16 17 / 0.8), rgb(12 16 17 / 0.8)), #15171a url('./assets/latar.webp') center / cover no-repeat;
  }
  aside { grid-row: 1 / -1; padding: 22px 12px; background: rgb(15 20 19 / 0.93); border-right: 1px solid #3f3922; }
  .brand { display: block; width: fit-content; margin: 0 auto 24px; border-radius: 8px; }
  .brand img { width: 68px; height: auto; filter: drop-shadow(0 0 14px rgb(216 174 82 / 0.28)); }
  main { display: flex; flex-direction: column; min-width: 0; padding: 8px 24px 0; }
  /* Footer selalu di dasar layar kalau isi halamannya pendek. */
  .body { flex: 1 0 auto; width: 100%; min-width: 0; }
  footer { display: flex; align-items: center; justify-content: center; gap: 10px; padding: 32px 0 20px; font-size: 13px; color: #b5b0a4; }
  footer img { display: block; width: auto; height: 20px; opacity: 0.9; }
  nav { display: grid; gap: 6px; }
  nav a { display: flex; align-items: center; gap: 10px; min-height: 42px; padding: 0 10px; white-space: nowrap; font-size: 14px; font-weight: 500; color: #d4cfc3; border: 1px solid transparent; border-radius: 8px; transition: background-color 0.15s, color 0.15s; }
  nav a:hover { color: #f6f0e5; background: rgb(216 174 82 / 0.08); }
  nav a[aria-current] { font-weight: 600; color: #211a0b; background: #cfa953; }
  nav .parent { width: 100%; min-height: 42px; gap: 10px; padding: 0 8px 0 10px; text-align: left; white-space: normal; line-height: 1.3; background: transparent; border-color: transparent; }
  nav .parent:hover { background: rgb(216 174 82 / 0.08); }
  nav .parent.on { color: #ebcd88; font-weight: 600; }
  .parent svg { flex: none; }
  .parent span { flex: 1; min-width: 0; }
  .parent[aria-expanded="true"] .arrow { transform: rotate(90deg); }
  .submenu { display: grid; gap: 2px; margin: 4px 0 4px 21px; padding-left: 22px; position: relative; }
  .submenu::before { content: ''; position: absolute; left: 0; top: 0; bottom: 18px; width: 1px; background: #524b34; }
  nav .sub { position: relative; min-height: 36px; padding: 0 8px; font-size: 13px; letter-spacing: -0.02em; white-space: normal; }
  nav .sub:not([aria-current]) { color: #bdb8ac; font-weight: 400; }
  nav .sub::before { content: ''; position: absolute; left: -26px; top: 50%; transform: translateY(-50%); width: 5px; height: 5px; border-radius: 50%; background: #82795e; }
  nav .sub[aria-current]::before { background: #cfa953; }
  header { display: flex; align-items: center; justify-content: flex-end; gap: 14px; padding: 20px 24px; }
  header p, .exit p { font-size: 14px; color: #f0b9a6; }
  header button { position: relative; z-index: 1; } /* judul Dashboard naik sampai ke baris ini, jangan sampai menutupi tombolnya */
  button { display: flex; align-items: center; gap: 8px; min-height: 44px; padding: 0 16px; font: inherit; font-size: 14px; font-weight: 500; white-space: nowrap; color: #d4cfc3; background: rgb(15 20 19 / 0.7); border: 1px solid #766b4c; border-radius: 8px; cursor: pointer; transition: background-color 0.15s, color 0.15s; }
  button:hover { color: #f6f0e5; background: rgb(216 174 82 / 0.14); }
  button:disabled { opacity: 0.6; cursor: default; }
  .top, dialog { display: none; }
  a:focus-visible, button:focus-visible { outline: 2px solid #ebcd88; outline-offset: 2px; }

  /* Beranda: tanpa sidebar, isinya di tengah. */
  .home { grid-template-columns: minmax(0, 1fr); }
  .home header { justify-content: space-between; padding: 11px max(24px, calc((100vw - 1360px) / 2)); background: rgb(11 16 17 / 0.94); border-bottom: 1px solid #8b7a4e; }
  .home header .right { display: flex; align-items: center; gap: 10px; }
  .home header button { min-height: 40px; }
  .home main { padding: 0; background: #0b1011; }

  .wide main { grid-row: 1 / -1; grid-column: 2; padding: 0; background: #0b1011; }
  .wide header { grid-row: 1; grid-column: 2; z-index: 1; justify-self: end; align-self: start; padding: 10px 28px; }
  .wide header button { min-height: 36px; padding: 0 12px; font-size: 13px; }

  @media (max-width: 900px) {
    /* Satu baris di atas: tombol menu, logo, nama halaman. Menu dan Keluar ada di panel. */
    .shell { grid-template-columns: minmax(0, 1fr); background-image: linear-gradient(rgb(12 16 17 / 0.8), rgb(12 16 17 / 0.8)), url('./assets/latar-hp.webp'); }
    aside, header, .wide header, .home header { display: none; }
    .home main { padding: 0; }
    .home .top { grid-template-columns: minmax(0, 1fr) auto; }
    .top .right { display: flex; align-items: center; gap: 4px; }
    .top div { justify-self: end; text-align: right; }
    .top { grid-row: 1; display: grid; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); align-items: center; gap: 12px; padding: 8px 16px; background: rgb(15 20 19 / 0.93); border-bottom: 1px solid #3f3922; }
    .top button { justify-self: start; padding: 0 14px 0 12px; }
    .top a { border-radius: 8px; }
    .top img, .close img { display: block; width: 40px; height: auto; }
    .top span { font-size: 13px; line-height: 1.3; text-align: right; color: #d4cfc3; }
    main { grid-row: 2; min-width: 0; padding: 16px 16px 0; }
    /* Halaman yang punya bar bawah: footernya naik supaya tidak tertutup. */
    main:has(:global(.dock)) footer { padding-bottom: calc(80px + env(safe-area-inset-bottom)); }
    .wide main { grid-row: 2; grid-column: 1; padding: 0; }

    dialog[open] { display: block; }
    dialog { width: min(300px, 86vw); max-width: none; height: 100vh; height: 100dvh; max-height: none; margin: 0; padding: 0; color: #f6f0e5; letter-spacing: -0.012em; background: #0f1413; border: 0; border-right: 1px solid #3f3922; animation: masuk 0.18s ease-out; }
    dialog::backdrop { background: rgb(0 0 0 / 0.62); }
    .panel { display: flex; flex-direction: column; min-height: 100%; padding: 8px 12px calc(16px + env(safe-area-inset-bottom)); }
    .close { display: flex; align-items: center; justify-content: space-between; margin-bottom: 14px; padding-left: 10px; }
    nav a, nav .sub, nav .parent { min-height: 46px; font-size: 15px; }
    .submenu::before { bottom: 23px; }
    nav .sub { font-size: 14px; }
    .exit { margin-top: auto; padding-top: 20px; }
    .exit p { margin-bottom: 10px; }
    .exit button { width: 100%; justify-content: center; }
    :global(html:has(dialog[open])) { overflow: hidden; }
  }
  @keyframes masuk { from { transform: translateX(-100%); } }
  @media (prefers-reduced-motion: reduce) { dialog { animation: none; } }
</style>
