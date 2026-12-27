<!-- Menu Konfigurasi. Tiap bagian satu tab dengan alamat sendiri, gayanya sama dengan detail property (PropertyConfig.svelte). -->
<script>
  import './config.css';
  import './form.css';
  import ManagementData from './ManagementData.svelte';
  import PropertyOptions from './PropertyOptions.svelte';
  import RekeningManajemen from './RekeningManajemen.svelte';
  import SocialMedia from './SocialMedia.svelte';
  import VendorPage from './VendorPage.svelte';
  import { page } from './shared.js';

  let { path, open } = $props();

  // short: nama di bar bawah HP. Kalau tabnya lebih dari lima, sisanya pindah ke lembar "Lainnya" seperti di detail property.
  const BASE = '/konfigurasi';
  const TABS = [
    { label: 'Data Manajemen', short: 'Manajemen', path: BASE, view: ManagementData, icon: 'M5 21V4h9v17M14 10h5v11M3 21h18M8 8h3M8 12h3M8 16h3' },
    { label: 'Rekening Manajemen', short: 'Rekening', path: `${BASE}/rekening`, view: RekeningManajemen, icon: 'M3 6h18v13H3ZM3 10.5h18M6.5 15h4' },
    { label: 'Akun Social Media', short: 'Sosmed', path: `${BASE}/sosmed`, view: SocialMedia, icon: 'M18 8a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5M6 14.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5M18 21a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5M8.2 10.8l7.6-4M8.2 13.2l7.6 4' },
    { label: 'Pengaturan Property', short: 'Property', path: `${BASE}/property`, view: PropertyOptions, icon: 'M3 10.5 12 4l9 6.5M5.5 9v11h13V9M9.5 20v-6h5v6' },
    { label: 'Vendor', short: 'Vendor', path: `${BASE}/vendor`, view: VendorPage, icon: 'M4 8h16v12H4ZM9 8V4.5h6V8M4 13h16M12 11.5v3' },
  ];
  let tab = $derived(TABS.find((t) => t.path === path.replace(/\/+$/, '')));

  let changed = $state(false); // form di tab yang sedang dibuka
  $effect(() => {
    page.unsaved = changed;
    return () => (page.unsaved = false);
  });

  // Tab yang sedang dibuka tidak dimuat ulang, supaya isian yang belum disimpan tidak hilang.
  function choose(event, t) {
    if (t === tab && !event.metaKey && !event.ctrlKey) event.preventDefault();
    else open(event, t.path);
  }
</script>

<div class="cfg">
  <h1>Konfigurasi</h1>
  <nav class="tabs" aria-label="Bagian konfigurasi">
    {#each TABS as t (t.path)}<a href={t.path} aria-current={t === tab ? 'page' : undefined} onclick={(e) => choose(e, t)}>{t.label}</a>{/each}
  </nav>
  <div class="content">
    {#if tab}{#key tab}<tab.view bind:changed />{/key}
    {:else}<p class="notice">Halaman ini tidak ditemukan.</p>{/if}
  </div>
  <nav class="dock" aria-label="Bagian konfigurasi" style:grid-template-columns="repeat({TABS.length}, minmax(0, 1fr))">
    {#each TABS as t (t.path)}
      <a href={t.path} aria-current={t === tab ? 'page' : undefined} onclick={(e) => choose(e, t)}><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={t.icon} /></svg>{t.short}</a>
    {/each}
  </nav>
</div>

<style>
  h1 { margin-bottom: 8px; font-size: 28px; }
  .dock { display: none; }
  /* Sama dengan .tabs dan .dock di PropertyConfig.svelte. */
  .tabs { display: flex; position: sticky; top: 0; z-index: 5; margin: 0 -24px 22px; padding: 0 24px; background: #0f1413; border-bottom: 1px solid #3b4240; }
  .tabs a { display: grid; align-content: center; min-height: 44px; padding: 0 clamp(8px, 1.6vw - 11px, 18px); font-size: 14px; line-height: 1.3; white-space: nowrap; color: #c5c0b4; border-bottom: 2px solid transparent; }
  .tabs a:first-child { padding-left: 0; }
  .tabs a:hover { color: #f6f0e5; }
  .tabs a:focus-visible { outline-offset: -3px; }
  .tabs a[aria-current] { font-weight: 600; color: #ebcd88; border-color: #ebcd88; }

  @media (max-width: 900px) {
    h1 { margin-bottom: 14px; }
    .tabs { display: none; }
    .dock { position: fixed; right: 0; bottom: 0; left: 0; z-index: 6; display: grid; padding: 0 4px env(safe-area-inset-bottom); background: #0f1413; border-top: 1px solid #3f3922; }
    .dock a { display: grid; justify-items: center; align-content: center; gap: 3px; min-height: 60px; font-size: 12px; font-weight: 500; color: #c5c0b4; border-top: 2px solid transparent; }
    .dock a[aria-current] { font-weight: 600; color: #ebcd88; border-color: #ebcd88; }
    .dock a:focus-visible { outline-offset: -3px; }
    /* Selama di dalam form, bar disembunyikan supaya tidak menutupi isian di atas keyboard. Tombol di form ikut dihitung,
       karena kalau bar muncul saat tombolnya disentuh, sentuhannya jatuh ke bar dan form tidak terkirim. */
    .cfg:has(.content :global(:is(form:focus-within, :is(textarea, input:not([type='checkbox'], [type='radio'], [type='file'])):focus))) .dock { display: none; }
  }
</style>
