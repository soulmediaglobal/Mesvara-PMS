<!-- Halaman konfigurasi satu property: banner dan ketujuh tabnya. -->
<script>
  import { untrack } from 'svelte';
  import latar from './assets/latar.webp';
  import './form.css';
  import './config.css';
  import ActivityTab from './ActivityTab.svelte';
  import BookingTab from './BookingTab.svelte';
  import CashTab from './CashTab.svelte';
  import DataTab from './DataTab.svelte';
  import InfoTab from './InfoTab.svelte';
  import InsightTab from './InsightTab.svelte';
  import PriceTab from './PriceTab.svelte';
  import RoomsTab from './RoomsTab.svelte';
  import TeamTab from './TeamTab.svelte';
  import { shrink } from './photo.js';
  import { agreementNotice, api, operationalStatus, page, problem, thousands, today } from './shared.js';

  // Nama dan urutan tab dari Ray. path kosong berarti tab yang terbuka pertama.
  const TABS = [
    { label: 'Intisari', path: 'intisari' },
    { label: 'Profile', path: '' },
    { label: 'Ruangan dan Fasilitas', path: 'ruangan' },
    { label: 'Pengaturan Harga Sewa', path: 'harga' },
    { label: 'Tim Pengelola', path: 'tim' },
    { label: 'Kegiatan dan Maintenance', path: 'kegiatan' },
    { label: 'Booking', path: 'booking' },
    { label: 'Pencatatan Arus Kas', path: 'arus-kas' },
    { label: 'Kelengkapan Data', path: 'kelengkapan' },
  ];

  // tab: alamat tab, kosong untuk Profile. sub: nama ruangan, 'baru', atau kosong.
  // id: alamat property, yaitu namanya. Nomornya juga diterima, lalu alamatnya dirapikan.
  let { id, tab, sub, base, open, go, tidy } = $props();

  const link = (t) => (t.path ? `${home}/${t.path}` : home);
  let property = $state.raw(null);
  let home = $derived(`${base}/${property?.slug ?? id}`);
  let missing = $state(false);
  let error = $state('');
  let flash = $state('');

  async function load() {
    error = '';
    const { status, data } = await api('GET', `/api/property/${id}`);
    if (status === 200) {
      property = data.property;
      if (id !== property.slug) tidy(location.pathname.replace(`${base}/${id}`, `${base}/${property.slug}`));
    } else if (status === 404) missing = true;
    else error = problem(status);
  }
  $effect(() => {
    id;
    const shown = untrack(() => property);
    if (shown && (id === shown.slug || id === String(shown.id))) return; // hanya alamatnya yang dirapikan
    property = null;
    missing = false;
    load();
  });
  $effect(() => {
    tab;
    sub;
    flash = page.flash;
    page.flash = '';
  });

  // Di layar sempit, tab yang sedang dibuka digeser supaya terlihat.
  let tabs = $state();
  $effect(() => {
    tab;
    const now = tabs?.querySelector('[aria-current]');
    if (now) tabs.scrollLeft = now.offsetLeft - tabs.offsetLeft - 24;
  });

  const src = (photo) => `/api/foto/${photo}`;
  let roomCovers = $derived((property?.roomList ?? []).filter((r) => r.photos.length).map((r) => r.photos[0]));
  let cover = $derived(property?.banner ?? roomCovers[0] ?? property?.visitPhoto);

  // Lokasi di banner cukup namanya, tanpa "Kabupaten" atau "Kota".
  let place = $derived((property?.location ?? '').replace(/^(Kabupaten|Kota) /, ''));
  let running = $derived(!!property && property.operationalOn <= today());

  let uploading = $state(false);
  let bannerError = $state('');

  async function setBanner(photo) {
    const { status, data } = await api('PUT', `/api/property/${property.id}/banner`, { photo });
    if (status !== 200) throw problem(status);
    property = { ...property, banner: data.property.banner };
  }
  async function changing(work) {
    if (uploading) return;
    uploading = true;
    bannerError = '';
    try {
      await work();
    } catch (message) {
      bannerError = typeof message === 'string' ? message : problem(-1);
    }
    uploading = false;
  }
  function upload(event) {
    const file = event.currentTarget.files[0];
    event.currentTarget.value = '';
    if (!file) return;
    changing(async () => {
      const body = await shrink(file).catch(() => null);
      if (!body) throw 'Foto tidak bisa dibaca. Pakai JPG, PNG, atau WebP.';
      const res = await fetch(`/api/villa/${property.villaId}/foto`, { method: 'POST', body, headers: { 'Content-Type': 'image/jpeg' } }).catch(() => ({ status: 0 }));
      if (!res.ok) throw problem(res.status);
      await setBanner((await res.json()).id);
    });
  }

  // Isi terbaru dari server setelah sebuah tab menyimpan. to: alamat yang dituju, kalau pindah halaman.
  function saved(latest, message, to) {
    property = latest;
    page.unsaved = false;
    if (to) {
      page.flash = message;
      go(to, true);
    } else flash = message;
  }
</script>

{#snippet arrow()}<svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true"><path d="M14 8H2M7 3 2 8l5 5" /></svg>{/snippet}

<div class="cfg">
<header class="hero">
  <img class="banner" src={cover ? src(cover) : latar} alt="" />
  <div class="fade"></div>
  <div class="words">
    <a class="back" href={base} onclick={(e) => open(e, base)}>{@render arrow()}Kembali ke daftar</a>
    <div class="foot">
      <div class="name">
        <div class="title">
          <h1 class={property?.name.length > 26 && 'long'}>{property?.name ?? 'Management Property'}</h1>
          {#if property?.kind}<span class="kind">{property.kind}</span>{/if}
        </div>
        {#if property}
          {#if property.ownerName || place}
            <p class="meta">
              {#if property.ownerName}<span>{property.ownerName}</span>{/if}
              {#if place}<span>{place}</span>{/if}
            </p>
          {/if}
          <p class="meta">
            <span>{property.rooms ? `${thousands.format(property.rooms)} kamar` : 'Jumlah kamar belum diisi'}</span>
            <span>{operationalStatus(property.operationalOn)}</span>
          </p>
        {/if}
      </div>
      {#if property}
        <div class="change">
          <label class={['edge', uploading && 'busy']}><input type="file" accept="image/*" disabled={uploading} onchange={upload} /><span role="status">{uploading ? 'Mengunggah…' : 'Ganti foto banner'}</span></label>
          {#if bannerError}<p class="warn" role="alert">{bannerError}</p>{/if}
        </div>
        <span class={['state', running && 'on']}>{running ? 'Aktif Beroperasi' : 'Belum Beroperasi'}</span>
      {/if}
    </div>
  </div>
</header>

<div class="content">
  {#if error}
    <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if missing}
    <p class="notice">Property ini tidak ditemukan atau belum siap operasional.</p>
  {:else if property}
    <nav class="tabs" bind:this={tabs} aria-label="Bagian konfigurasi">
      {#each TABS as t (t.label)}

        <a href={link(t)} aria-current={t.path === tab ? 'page' : undefined} onclick={(e) => open(e, link(t))}>{t.label}</a>
      {/each}
    </nav>
    {#if agreementNotice(property.agreementEnds)}
      <p class="due">{agreementNotice(property.agreementEnds)}. <a href="/pendaftaran-property/{property.villaId}" onclick={(e) => open(e, `/pendaftaran-property/${property.villaId}`)}>Buka Riwayat PKS</a></p>
    {/if}
    {#if flash}<p class="flash" role="status">{flash}</p>{/if}

    {#if tab === 'ruangan'}
      <RoomsTab {property} {sub} {home} gallery={`${home}/ruangan`} {open} {go} {tidy} onSaved={saved} onReload={load} onStart={() => { flash = ''; scrollTo(0, 0); }} />
    {:else if tab === 'intisari'}
      <InsightTab {property} {home} {open} />
    {:else if tab === ''}
      <InfoTab {property} {home} {open} onSaved={saved} onReload={load} />
    {:else if tab === 'harga'}
      <PriceTab {property} {cover} {home} {open} onSaved={saved} onReload={load} />
    {:else if tab === 'tim'}
      <TeamTab {property} {open} onSaved={saved} onReload={load} />
    {:else if tab === 'kegiatan'}
      <ActivityTab {property} />
    {:else if tab === 'kelengkapan'}
      <DataTab {property} {home} gallery={`${home}/ruangan`} {open} />
    {:else if tab === 'booking'}
      <BookingTab {property} {home} {open} />
    {:else if tab === 'arus-kas'}
      <CashTab {property} {home} {open} />
    {:else}
      <p class="notice">Halaman ini tidak ditemukan.</p>
    {/if}
  {/if}
</div>
</div>

<style>
  /* Banner paling tinggi seperempat layar, supaya isi tab langsung terlihat. */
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

  .foot { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 10px 24px; }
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

  .content { padding: 0 28px 40px; }
  .tabs { display: flex; gap: 0; position: sticky; top: 0; z-index: 5; margin-bottom: 22px; background: #0b1011; border-bottom: 1px solid #3b4240; overflow-x: auto; scrollbar-width: none; }
  .tabs a { flex: none; display: grid; align-content: center; min-height: 44px; padding: 0 clamp(8px, 1.6vw - 11px, 18px); font-size: 14px; line-height: 1.3; white-space: nowrap; color: #c5c0b4; border-bottom: 2px solid transparent; }
  .tabs a:first-child { padding-left: 0; }
  /* Di layar laptop kecil nama tab yang panjang jadi dua baris, supaya semua tab tetap kelihatan. */
  @media (min-width: 901px) and (max-width: 1360px) { .tabs a { flex: 0 1 auto; white-space: normal; } }
  .tabs a:hover { color: #f6f0e5; }
  .tabs a:focus-visible { outline-offset: -3px; }
  .tabs a[aria-current] { font-weight: 600; color: #ebcd88; border-color: #ebcd88; }
  .due { margin: -6px 0 18px; padding: 10px 14px; font-size: 14px; color: #ffb499; background: #221e12; border: 1px solid #6b5a2b; border-radius: 8px; }
  .due a { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .flash { margin: -6px 0 14px; font-size: 14px; color: #ebcd88; }

  @media (max-width: 900px) {
    .banner { width: 100%; }
    .fade { background: linear-gradient(rgb(11 16 17 / 0.6), transparent 34%, rgb(11 16 17 / 0.66) 62%, #0b1011 98%); }
    .words { padding: 4px 16px 14px; }
    .name { flex-basis: 100%; }
    .state { min-height: 30px; padding: 0 12px; font-size: 13px; }
    .change { position: absolute; top: 8px; right: 16px; }
    .content { padding: 0 16px 40px; }
    .tabs { margin: 0 -16px 20px; padding: 0 4px; }
    .tabs a { padding: 0 12px; }
    .tabs a:first-child { padding-left: 12px; }
  }
</style>
