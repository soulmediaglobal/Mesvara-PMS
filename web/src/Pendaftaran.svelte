<script>
  import VillaForm from './VillaForm.svelte';
  import { edits } from './access.svelte.js';
  import { STAGES, api, day, placeName, problem } from './shared.js';

  let { path, open, go } = $props();

  const BASE = '/pendaftaran-property';
  let id = $derived(path.slice(BASE.length + 1)); // kosong: daftar, "baru", atau nomor villa

  let options = $state.raw(null);
  let villas = $state.raw(null);
  let error = $state('');

  let search = $state('');
  let stage = $state(0); // 0: semua status
  let words = $derived(search.toLowerCase().split(/\s+/).filter(Boolean));
  let shown = $derived((villas ?? []).filter((v) => (!stage || v.stage === stage) && words.every((w) => `${v.name} ${v.ownerName}`.toLowerCase().includes(w))));


  async function loadOptions() {
    const { status, data } = await api('GET', '/api/pilihan');
    if (status === 200) options = data;
    else error = problem(status);
  }
  async function loadList() {
    const { status, data } = await api('GET', '/api/villa');
    if (status === 200) villas = data.villas;
    else error = problem(status);
  }
  function load() {
    error = '';
    loadOptions(); // daftar peserta bisa bertambah
    if (!id) loadList();
  }
  $effect(() => {
    id;
    load();
  });
</script>

{#if error}
  <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
{:else if id === 'baru' && !edits('pendaftaran')}
  <p class="notice">Akun ini hanya bisa melihat Pendaftaran Property.</p>
{:else if id && options}
  {#key id}<VillaForm {id} {options} {open} {go} base={BASE} />{/key}
{:else if !id && villas && options}
  <div class="top">
    <h1>Pendaftaran Property</h1>
    {#if edits('pendaftaran')}<a class="primary" href="{BASE}/baru" onclick={(e) => open(e, `${BASE}/baru`)}>Daftarkan Property</a>{/if}
  </div>
  {#if villas.length}
    <div class="tools">
      <label><span>Cari</span><input type="search" bind:value={search} placeholder="Nama property atau pemilik" autocomplete="off" /></label>
      <label><span>Status</span>
        <select bind:value={stage}>
          <option value={0}>Semua status</option>
          {#each STAGES as s, i (i)}<option value={i + 1}>{i + 1}. {s.label}</option>{/each}
        </select>
      </label>
    </div>
    {#if shown.length}
      <table>
        <thead><tr><th>Tanggal</th><th>Nama Property</th><th>Nama Pemilik</th><th>Lokasi</th><th>Jumlah Property</th><th>Status</th><th>Mulai Operasional</th></tr></thead>
        <tbody>
          {#each shown as v (v.id)}
            <!-- Nama property adalah link yang sebenarnya, klik di bagian lain hanya mempermudah. -->
            <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
            <tr onclick={(e) => { if (!e.target.closest('a') && !getSelection().toString()) go(`${BASE}/${v.id}`); }}>
              <td class="date" data-label="Tanggal">{v.requestedOn ? day(v.requestedOn) : '-'}</td>
              <td class="name"><a href="{BASE}/{v.id}" onclick={(e) => open(e, `${BASE}/${v.id}`)}>{v.name || 'Belum ada nama property'}</a>{#if v.kinds}<small>{v.kinds}</small>{/if}</td>
              <td data-label="Nama Pemilik">{v.ownerName || '-'}</td>
              <td data-label="Lokasi">{v.regencies.map((code) => placeName(options.wilayah, code)).join(', ') || '-'}</td>
              <td data-label="Jumlah Property"><div>{#if v.units}{v.units} property<small>{v.rooms ? `${v.rooms} kamar` : 'kamar belum diisi'}</small>{:else}-{/if}</div></td>
              <td class="status" data-label="Status"><div>
                <span class="dots" aria-hidden="true">{#each STAGES as _, i (i)}<i class={{ on: i < v.stage }}></i>{/each}</span>
                {v.stage}. {STAGES[v.stage - 1].label}
              </div></td>
              <td class="date" data-label="Mulai Operasional">{v.operationalOn ? day(v.operationalOn) : '-'}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {:else}
      <p class="notice">Tidak ada property yang cocok. <button type="button" onclick={() => { search = ''; stage = 0; }}>Tampilkan semua</button></p>
    {/if}
  {:else}
    <p class="notice">Belum ada property yang didaftarkan.</p>
  {/if}
{/if}

<style>
  .top { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 20px; }
  h1 { margin: 0; font-family: 'Mesvara Serif', Georgia, serif; font-size: 28px; font-weight: 400; line-height: 1.2; }
  .primary { display: inline-flex; align-items: center; min-height: 44px; padding: 0 18px; font-size: 15px; font-weight: 600; color: #211a0b; background: #d8ae52; border-radius: 8px; }
  .primary:hover { background: #e7c26d; }
  .notice { padding: 20px; font-size: 15px; color: #d4cfc3; background: rgb(15 20 19 / 0.88); border: 1px solid #3f3922; border-radius: 12px; }
  .notice button { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  a:focus-visible, button:focus-visible, .tools :focus-visible { outline: 2px solid #ebcd88; outline-offset: 2px; }

  .tools { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 16px; }
  .tools label { flex: 0 1 260px; display: grid; gap: 7px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .tools label:first-child { flex-basis: 340px; }
  .tools :is(input, select) { width: 100%; height: 44px; padding: 0 13px; font: inherit; font-size: 15px; font-weight: 400; color: #f6f0e5; background-color: #0c1110; border: 1px solid #766b4c; border-radius: 8px; appearance: none; }
  .tools input::placeholder { color: #918d82; opacity: 1; }
  .tools select { padding-right: 34px; text-overflow: ellipsis; background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='8' fill='none' stroke='%23ebcd88' stroke-width='1.6'%3E%3Cpath d='m1 1.5 5 5 5-5'/%3E%3C/svg%3E"); background-repeat: no-repeat; background-position: right 13px center; }

  table { width: 100%; font-size: 14px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; border-spacing: 0; overflow: hidden; }
  th { padding: 14px 10px; font-size: 13px; font-weight: 600; text-align: left; vertical-align: bottom; color: #aaa599; background: rgb(255 255 255 / 0.02); }
  td { padding: 15px 10px; vertical-align: middle; color: #d4cfc3; border-top: 1px solid #2f2c1e; overflow-wrap: anywhere; }
  tr > :first-child { padding-left: 18px; }
  tr > :last-child { padding-right: 18px; }
  tbody tr { cursor: pointer; }
  tbody tr:hover { background: rgb(216 174 82 / 0.07); }
  .date { white-space: nowrap; }
  .name { min-width: 130px; }
  .name a { font-size: 15px; font-weight: 600; color: #f6f0e5; }
  tr:hover .name a { text-decoration: underline; text-underline-offset: 3px; }
  small { display: block; margin-top: 3px; font-size: 13px; color: #aaa599; }
  .status { color: #ebcd88; }
  .dots { display: flex; gap: 4px; margin-bottom: 7px; }
  .dots i { width: 18px; height: 4px; background: #3f3f38; border-radius: 2px; }
  .dots i.on { background: #d8ae52; }

  @media (max-width: 1000px) {
    table, tbody { display: block; }
    table { background: none; border: 0; border-radius: 0; overflow: visible; }
    thead { display: none; }
    tbody tr { display: flex; flex-direction: column; gap: 9px; margin-bottom: 12px; padding: 16px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
    tr > td, tr > :first-child, tr > :last-child { display: flex; justify-content: space-between; gap: 16px; padding: 0; text-align: right; border: 0; }
    td[data-label]::before { content: attr(data-label); flex: none; font-size: 13px; text-align: left; color: #aaa599; }
    tr > .name { order: -1; display: block; margin-bottom: 3px; text-align: left; }
    .name a { font-size: 16px; text-align: left; }
    .dots { justify-content: flex-end; }
    .tools label, .tools label:first-child { flex: 1 1 220px; }
    .tools :is(input, select) { font-size: 16px; }
  }
</style>
