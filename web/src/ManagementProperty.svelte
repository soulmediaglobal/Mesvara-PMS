<!-- Daftar property yang siap operasional, satu baris per property. Halaman konfigurasinya ada di PropertyConfig.svelte. -->
<script>
  import PropertyConfig from './PropertyConfig.svelte';
  import { sees } from './access.svelte.js';
  import { agreementNotice, api, operationalStatus, problem, thousands } from './shared.js';

  let { path, open, go, tidy } = $props();

  const BASE = '/management-property';
  // /management-property/{nama property}/ruangan/{nama ruangan atau "baru"}, atau /{nama tab}. Kosong berarti daftar.
  let parts = $derived(path.slice(BASE.length + 1).split('/'));
  let id = $derived(parts[0]);

  let properties = $state.raw(null);
  let error = $state('');

  let search = $state('');
  let words = $derived(search.toLowerCase().split(/\s+/).filter(Boolean));
  let shown = $derived((properties ?? []).filter((p) => words.every((w) => `${p.name} ${p.ownerName}`.toLowerCase().includes(w))));

  const rooms = (p) => (p.rooms ? `${thousands.format(p.rooms)} kamar` : 'belum diisi');

  async function load() {
    error = '';
    const { status, data } = await api('GET', '/api/property');
    if (status === 200) properties = data.properties;
    else error = problem(status);
  }
  $effect(() => {
    if (!id) load();
  });
</script>

{#if id}
  <PropertyConfig {id} tab={parts[1] ?? ''} sub={parts[1] === 'ruangan' ? (parts[2] ?? '') : ''} base={BASE} {open} {go} {tidy} />
{:else}
<h1>Management Property</h1>
{#if error}
  <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
{:else if properties?.length}
  <div class="tools">
    <label><span>Cari</span><input type="search" bind:value={search} placeholder={sees('profile') ? 'Nama property atau pemilik' : 'Nama property'} autocomplete="off" /></label>
  </div>
  {#if shown.length}
    <table>
      <thead><tr><th>Nama Property</th>{#if sees('profile')}<th>Nama Pemilik</th>{/if}<th>Jumlah Kamar</th><th>Status</th><th><span class="hidden">Konfigurasi</span></th></tr></thead>
      <tbody>
        {#each shown as p (p.id)}
          <tr>
            <td class="name"><b>{p.name}</b>{#if p.kind}<small>{p.kind}</small>{/if}</td>
            {#if sees('profile')}<td data-label="Nama Pemilik">{p.ownerName || '-'}</td>{/if}
            <td data-label="Jumlah Kamar">{rooms(p)}</td>
            <td class="status" data-label="Status"><div>{operationalStatus(p.operationalOn)}{#if sees('pendaftaran') && agreementNotice(p.agreementEnds)}<a class="due" href="/pendaftaran-property/{p.villaId}" onclick={(e) => open(e, `/pendaftaran-property/${p.villaId}`)}>{agreementNotice(p.agreementEnds)}</a>{/if}</div></td>
            <td class="action"><a class="button" href="{BASE}/{p.slug}" aria-label="{sees('profile') ? 'Konfigurasi' : 'Buka'} {p.name}" onclick={(e) => open(e, `${BASE}/${p.slug}`)}>{sees('profile') ? 'Konfigurasi' : 'Buka'}</a></td>
          </tr>
        {/each}
      </tbody>
    </table>
  {:else}
    <p class="notice">Tidak ada property yang cocok. <button type="button" onclick={() => (search = '')}>Tampilkan semua</button></p>
  {/if}
{:else if properties}
  <p class="notice">Belum ada property yang siap operasional. Property muncul di sini setelah tanggal mulai operasionalnya diisi di tahap 6 Pendaftaran Property.</p>
{/if}
{/if}

<style>
  h1 { margin: 0 0 20px; font-family: 'Mesvara Serif', Georgia, serif; font-size: 28px; font-weight: 400; line-height: 1.2; }
  .notice { padding: 20px; font-size: 15px; color: #d4cfc3; background: rgb(15 20 19 / 0.88); border: 1px solid #3f3922; border-radius: 12px; }
  .notice button { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .button { display: inline-flex; white-space: nowrap; align-items: center; justify-content: center; min-height: 44px; padding: 0 16px; font-size: 14px; font-weight: 600; color: #ebcd88; border: 1px solid #766b4c; border-radius: 8px; }
  .button:hover { background: rgb(216 174 82 / 0.14); }
  a:focus-visible, button:focus-visible, .tools :focus-visible { outline: 2px solid #ebcd88; outline-offset: 2px; }

  .tools { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 16px; }
  .tools label { flex: 0 1 260px; display: grid; gap: 7px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .tools label:first-child { flex-basis: 340px; }
  .tools input { width: 100%; height: 44px; padding: 0 13px; font: inherit; font-size: 15px; font-weight: 400; color: #f6f0e5; background-color: #0c1110; border: 1px solid #766b4c; border-radius: 8px; appearance: none; }
  .tools input::placeholder { color: #918d82; opacity: 1; }

  table { width: 100%; font-size: 14px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; border-spacing: 0; overflow: hidden; }
  th { padding: 14px 10px; font-size: 13px; font-weight: 600; text-align: left; vertical-align: bottom; color: #aaa599; background: rgb(255 255 255 / 0.02); }
  td { padding: 15px 10px; vertical-align: middle; color: #d4cfc3; border-top: 1px solid #2f2c1e; overflow-wrap: anywhere; }
  tr > :first-child { padding-left: 18px; }
  tr > :last-child { padding-right: 18px; }
  .name { min-width: 130px; }
  .name b { font-size: 15px; font-weight: 600; color: #f6f0e5; }
  small { display: block; margin-top: 3px; font-size: 13px; color: #aaa599; }
  .status { color: #ebcd88; }
  .due { display: block; margin-top: 3px; font-size: 13px; color: #ffb499; text-decoration: underline; text-underline-offset: 3px; }
  .action { width: 1%; }
  .hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }

  @media (max-width: 1000px) {
    table, tbody { display: block; }
    table { background: none; border: 0; border-radius: 0; overflow: visible; }
    thead { display: none; }
    tbody tr { display: flex; flex-direction: column; gap: 9px; margin-bottom: 12px; padding: 16px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
    tr > td, tr > :first-child, tr > :last-child { display: flex; justify-content: space-between; gap: 16px; padding: 0; text-align: right; border: 0; }
    td[data-label]::before { content: attr(data-label); flex: none; font-size: 13px; text-align: left; color: #aaa599; }
    tr > .name { order: -1; display: block; margin-bottom: 3px; text-align: left; }
    .name b { font-size: 16px; text-align: left; }
    tr > .action { width: auto; margin-top: 5px; }
    .action .button { flex: 1; }
    .tools label, .tools label:first-child { flex: 1 1 220px; }
    .tools input { font-size: 16px; }
  }
</style>
