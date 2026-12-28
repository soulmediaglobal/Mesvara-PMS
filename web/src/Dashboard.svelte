<script>
  import logo from './assets/logo-mesvara.webp';
  import logoVilacation from './assets/logo-vilacation.webp';
  import Pendaftaran from './Pendaftaran.svelte';
  import Karyawan from './Karyawan.svelte';
  import Konfigurasi from './Konfigurasi.svelte';
  import LogAktivitas from './LogAktivitas.svelte';
  import ManagementProperty from './ManagementProperty.svelte';
  import Overview from './Overview.svelte';
  import Pengguna from './Pengguna.svelte';
  import { edits, reads, sees } from './access.svelte.js';
  import { page, canLeave } from './shared.js';

  let { user, onNavigate, onLogout } = $props();

  // area: bagian di access.go. Menu yang tidak boleh dibuka akun ini tidak tampil, dan server juga menolaknya.
  const ALL = [
    { path: '/', label: 'Dashboard', area: 'dashboard', icon: 'M4 4h7v9H4ZM13 4h7v5h-7ZM13 11h7v9h-7ZM4 15h7v5H4Z' },
    { path: '/pendaftaran-property', label: 'Pendaftaran Property', area: 'pendaftaran', icon: 'M3 10.5 12 4l9 6.5M5.5 9v11h13V9M12 11.5v5M9.5 14h5' },
    { path: '/management-property', label: 'Management Property', area: 'ruangan', icon: 'M4 7h9M17 7h3M4 17h3M11 17h9M13 7a2 2 0 1 0 4 0 2 2 0 1 0-4 0M7 17a2 2 0 1 0 4 0 2 2 0 1 0-4 0' },
    { path: '/karyawan', label: 'Karyawan', area: 'karyawan', icon: 'M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7M2.5 20a6.5 6.5 0 0 1 13 0M16 4.3a3.5 3.5 0 0 1 0 6.4M18.5 14.5a6.5 6.5 0 0 1 3 5.5', children: [{ path: '/karyawan/rekrutmen', label: 'Rekrutmen', area: 'rekrutmen' }, { path: '/karyawan/posisi', label: 'Setting Posisi Karyawan', area: 'karyawan', edit: true }] },
    { path: '/manajemen-pengguna', label: 'Manajemen Pengguna', area: 'pengguna', icon: 'M10 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7M3.5 20a6.5 6.5 0 0 1 9-6M18 13.5l3.5 1.3v2.4c0 2-1.4 3.4-3.5 4.3-2.1-.9-3.5-2.3-3.5-4.3v-2.4Z', children: [{ path: '/manajemen-pengguna/hak-akses', label: 'Hak Akses', area: 'pengguna' }] },
    { path: '/konfigurasi', label: 'Konfigurasi', area: 'konfigurasi', icon: 'M12 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7M12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M5.3 5.3l2.1 2.1M16.6 16.6l2.1 2.1M5.3 18.7l2.1-2.1M16.6 7.4l2.1-2.1M12 18.5a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13' },
    { path: '/log-aktivitas', label: 'Log Aktivitas', area: 'log', icon: 'M4 12a8 8 0 1 0 2.5-5.8L4 8.5M4 4v4.5h4.5M12 7.5V12l3 2' },
  ];
  const shown = (m) => (m.edit ? edits(m.area) : sees(m.area));
  let MENU = $derived(ALL.filter(shown).map((m) => {
    const children = m.children?.filter(shown);
    return children?.length ? { ...m, children } : { ...m, children: undefined };
  }));

  // Alamat lama pendaftaran dialihkan, supaya link yang sudah tersimpan tetap jalan.
  function current() {
    const now = location.pathname.replace(/^\/pendaftaran-villa(?=\/|$)/, '/pendaftaran-property');
    if (now !== location.pathname) history.replaceState(null, '', now);
    return now;
  }
  let path = $state(current());
  let active = $derived(MENU.find((m) => path === m.path || path.startsWith(m.path + '/')));

  let child = $derived(active?.children?.find((c) => path === c.path || path.startsWith(c.path + '/')));
  // Sub menu yang tidak boleh dibuka tetap ditolak walau alamatnya diketik.
  let barred = $derived(ALL.flatMap((m) => m.children ?? []).some((c) => (path === c.path || path.startsWith(c.path + '/')) && !shown(c)));
  // Yang tidak punya Dashboard langsung dibawa ke menu pertamanya.
  $effect.pre(() => {
    if (path === '/' && !active && MENU.length) tidy(MENU[0].path);
  });
  let expanded = $state({});

  // Ikuti halaman yang dibuka, termasuk lewat tautan langsung dan tombol Back.
  $effect(() => {
    if (child || active?.children) expanded[active.path] = true;
  });

  // Halaman konfigurasi property dan profile karyawan memakai banner selebar halaman.
  let wide = $derived(path.startsWith('/management-property/') || (/^\/karyawan\/\d/.test(path) && reads('karyawan')));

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
    if (replace) history.replaceState(null, '', to);
    else if (to !== path) history.pushState(null, '', to);
    path = to;
    scrollTo(0, 0);
    onNavigate();
  }

  // Mengganti alamat tanpa pindah halaman, misalnya dari nomor ke nama property.
  function tidy(to) {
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

<svelte:head><title>{child?.label ?? active?.label ?? 'Dashboard'} · Mesvara</title></svelte:head>
<svelte:window onpopstate={onBack} onbeforeunload={(e) => { if (page.unsaved) e.preventDefault(); }} onresize={() => { if (innerWidth > 900) drawer.close(); }} />

{#snippet menu()}
  <nav aria-label="Menu utama">
    {#each MENU as item (item.path)}
      <div>
        <div class="menu-row" class:parent={item === active && child}>
          <a href={item.path} aria-current={item === active && !child ? 'page' : undefined} onclick={(e) => open(e, item.path)}>
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"
              stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d={item.icon} />
            </svg>
            {item.label}
          </a>
          {#if item.children}
            <button type="button" aria-label={`Submenu ${item.label}`} aria-expanded={!!expanded[item.path]}
              onclick={() => expanded[item.path] = !expanded[item.path]}>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
                stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <path d="m9 5 7 7-7 7" />
              </svg>
            </button>
          {/if}
        </div>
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

<div class={['shell', wide && 'wide']}>
  <aside>
    <a class="brand" href="/" onclick={(e) => open(e, '/')}>
      <img src={logo} alt="Mesvara, ke dashboard" width="98" height="110" />
    </a>
    {@render menu()}
  </aside>

  <header>{@render exit()}</header>

  <div class="top">
    <button type="button" aria-haspopup="dialog" onclick={() => drawer.showModal()}>
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
        <path d="M4 6h16M4 12h16M4 18h16" />
      </svg>
      Menu
    </button>
    <a href="/" onclick={(e) => open(e, '/')}><img src={logo} alt="Mesvara, ke dashboard" width="98" height="110" /></a>
    <span>{child?.label ?? active?.label ?? ''}</span>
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

  <main aria-label={child?.label ?? active?.label ?? 'Dashboard'}>
    <div class="body">
    {#if !MENU.length}
      <p class="barred">Hak akses akun ini belum diatur. Hubungi Admin.</p>
    {:else if !active || barred}
      <p class="barred">Akun ini tidak punya akses ke halaman ini. <a href={MENU[0].path} onclick={(e) => open(e, MENU[0].path)}>Buka {MENU[0].label}</a></p>
    {:else if active.path === '/'}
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
  .menu-row { display: flex; align-items: stretch; border-radius: 8px; }
  .menu-row a { flex: 1; }
  .menu-row:has(button) a { min-width: 0; gap: 8px; padding-right: 0; white-space: normal; line-height: 1.3; }
  .menu-row.parent { background: rgb(216 174 82 / 0.08); }
  .menu-row.parent a, .menu-row.parent button { color: #ebcd88; font-weight: 600; }
  .menu-row button { flex: none; justify-content: center; min-height: 42px; width: 32px; padding: 0; border: 0; background: transparent; }
  .menu-row button:hover { background: rgb(216 174 82 / 0.14); }
  .menu-row button[aria-expanded="true"] svg { transform: rotate(90deg); }
  .menu-row:has(a[aria-current]) { background: #cfa953; }
  .menu-row:has(a[aria-current]) button { color: #211a0b; }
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

  .wide main { grid-row: 1 / -1; grid-column: 2; padding: 0; background: #0b1011; }
  .wide header { grid-row: 1; grid-column: 2; z-index: 1; justify-self: end; align-self: start; padding: 10px 28px; }
  .wide header button { min-height: 36px; padding: 0 12px; font-size: 13px; }

  @media (max-width: 900px) {
    /* Satu baris di atas: tombol menu, logo, nama halaman. Menu dan Keluar ada di panel. */
    .shell { grid-template-columns: minmax(0, 1fr); background-image: linear-gradient(rgb(12 16 17 / 0.8), rgb(12 16 17 / 0.8)), url('./assets/latar-hp.webp'); }
    aside, header, .wide header { display: none; }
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
    nav a, nav .sub { min-height: 46px; font-size: 15px; }
    .menu-row button { width: 44px; }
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
