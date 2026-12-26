<!-- Daftar calon karyawan. -->
<script>
  import { RECRUIT_STAGES, api, day, problem } from './shared.js';

  let { open } = $props();

  const BASE = '/karyawan/rekrutmen';
  const FILTERS = {
    'Sedang berjalan': (c) => !c.outcome && c.stage < 6,
    'Simpan untuk nanti': (c) => c.outcome === 'Simpan untuk nanti',
    'Sudah jadi karyawan': (c) => c.stage === 6,
    'Tidak lanjut': (c) => ['Tidak lolos', 'Mengundurkan diri'].includes(c.outcome),
    Semua: () => true,
  };
  let list = $state.raw(null);
  let error = $state('');
  let filter = $state('Sedang berjalan');
  let search = $state('');
  let words = $derived(search.toLowerCase().split(/\s+/).filter(Boolean));
  let shown = $derived((list ?? []).filter((c) => FILTERS[filter](c) && words.every((w) => `${c.name} ${c.position}`.toLowerCase().includes(w))));

  async function load() {
    error = '';
    const { status, data } = await api('GET', '/api/kandidat');
    if (status === 200) list = data.candidates;
    else error = problem(status);
  }
  load();
</script>

{#if error}
  <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
{:else if list?.length}
  <div class="tools">
    <label><span>Cari</span><input type="search" bind:value={search} placeholder="Nama atau posisi" autocomplete="off" /></label>
    <label><span>Tampilkan</span><select bind:value={filter}>{#each Object.keys(FILTERS) as f (f)}<option value={f}>{f} ({list.filter(FILTERS[f]).length})</option>{/each}</select></label>
  </div>
  <div class="list">
    {#each shown as c (c.id)}
      <a class="person" href="{BASE}/{c.id}" onclick={(event) => open(event, `${BASE}/${c.id}`)}>
        <div><h3>{c.name}</h3><p class="soft">{c.position || 'Posisi belum dipilih'}{c.status ? `, ${c.status}` : ''}</p></div>
        <p class="soft">{c.appliedOn ? `Melamar ${day(c.appliedOn)}` : 'Tanggal melamar belum diisi'}</p>
        {#if c.outcome}<p class="warn">{c.outcome}</p>{:else}<div class="stage"><p class={c.stage === 6 ? 'good' : ''}>{RECRUIT_STAGES[c.stage - 1].label}</p><p class="soft">Tahap {c.stage} dari 6</p></div>{/if}
        <span class="more">Lihat detail</span>
      </a>
    {:else}<p class="notice">Tidak ada calon karyawan di pilihan ini.</p>{/each}
  </div>
{:else if list}
  <p class="notice">Belum ada calon karyawan. Yang sudah bekerja tidak perlu lewat sini, cukup "Tambah yang sudah bekerja" di menu Karyawan.</p>
{/if}

<style>
  .tools { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 16px; }
  .tools label { flex: 0 1 300px; display: grid; gap: 7px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .tools :is(input, select) { width: 100%; height: 44px; padding: 0 13px; font: inherit; font-size: 15px; font-weight: 400; color: #f6f0e5; background: #0c1110; border: 1px solid #766b4c; border-radius: 8px; }
  .tools input { appearance: none; }
  .list { overflow: hidden; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .list .notice { border: 0; }
  .person { display: grid; grid-template-columns: minmax(0, 1.5fr) minmax(0, 1.2fr) minmax(0, 1.1fr) 90px; gap: 8px 18px; align-items: center; padding: 14px 18px; font-size: 14px; overflow-wrap: anywhere; }
  .person + .person { border-top: 1px solid #2f2c1e; }
  .person:hover { background: rgb(216 174 82 / 0.07); }
  .person:focus-visible { outline-offset: -2px; }
  .more { font-weight: 600; text-align: right; white-space: nowrap; color: #ebcd88; }
  @media (max-width: 1000px) {
    .tools label { flex: 1 1 200px; }
    .tools :is(input, select) { font-size: 16px; }
    .person { grid-template-columns: 1fr; }
    .more { text-align: left; }
  }
</style>
