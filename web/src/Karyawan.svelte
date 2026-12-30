<!-- Menu Karyawan: ringkasan dan daftar di /karyawan/data, halaman tiap orang di /karyawan/{nomor}/{tab}, posisi di /karyawan/posisi, dan rekrutmen di /karyawan/rekrutmen. -->
<script>
  import './config.css';
  import Absen from './Absen.svelte';
  import EmployeeForm from './EmployeeForm.svelte';
  import EmployeePage from './EmployeePage.svelte';
  import PositionPage from './PositionPage.svelte';
  import RecruitPage from './RecruitPage.svelte';
  import Recruits from './Recruits.svelte';
  import { edits, reads } from './access.svelte.js';
  import { EMPLOYEE_STATUSES, api, problem } from './shared.js';

  let { path, open, go } = $props();

  const BASE = '/karyawan';
  const LIST = `${BASE}/data`;
  let parts = $derived(path.slice(BASE.length + 1).split('/'));
  let id = $derived(parts[0] === 'data' ? '' : parts[0]);
  let recruit = $derived(id === 'rekrutmen' ? (parts[1] ?? '') : ''); // nomor calon, atau "baru"
  let data = $state.raw(null); // { employees, gaps, positions }
  let error = $state('');
  let flash = $state('');
  let adding = $state(false);
  let search = $state('');
  let words = $derived(search.toLowerCase().split(/\s+/).filter(Boolean));

  const tasks = (e) => {
    const list = new Map();
    for (const a of e.assignments) if (!a.endedOn) list.set(a.property, [...(list.get(a.property) ?? []), a.role]);
    return [...list];
  };
  let employees = $derived(data?.employees ?? []);
  let shown = $derived(employees.filter((e) => words.every((w) => `${e.name} ${e.position} ${e.status} ${tasks(e).flat(2).join(' ')}`.toLowerCase().includes(w))));
  let supers = $derived(shown.filter((e) => e.super)); // hanya dikirim ke r00t
  let owners = $derived(shown.filter((e) => e.owner));
  let active = $derived(employees.filter((e) => e.active && !e.owner && !e.super));
  let counts = $derived([
    ...EMPLOYEE_STATUSES.map((s) => [s.key, active.filter((e) => e.status === s.key).length]),
    ['Status belum diisi', active.filter((e) => !e.status).length],
  ].filter(([, n]) => n));
  let person = $derived(employees.find((e) => String(e.id) === id));

  async function load() {
    error = '';
    const res = await api('GET', '/api/karyawan');
    if (res.status === 200) data = res.data;
    else error = problem(res.status);
  }
  $effect(() => {
    id;
    adding = false;
    load();
  });
  $effect(() => {
    path;
    flash = '';
  });
  function saved(next, message) {
    data = next;
    adding = false;
    flash = message;
  }
</script>

{#snippet row(e)}
          {#if !reads('karyawan')}
          <div class={['person', 'brief', !e.active && 'off']}><div><h3>{e.name}</h3><p class="soft">{e.owner ? 'Owner Mesvara' : e.position || 'Posisi belum diisi'}</p></div><p>{e.phone || '-'}</p><p class={e.active ? 'good' : 'warn'}>{e.active ? 'Aktif' : 'Nonaktif'}</p></div>
          {:else}
          <a class={['person', !e.active && 'off']} href="{BASE}/{e.id}" onclick={(event) => open(event, `${BASE}/${e.id}`)}>
            <div><h3>{e.name}</h3><p class="soft">{e.super ? 'Super Admin' : e.owner ? 'Owner Mesvara' : e.position || 'Posisi belum diisi'}</p></div>
            <div><p>{e.phone || '-'}</p>{#if !e.owner}<p class="soft">{e.status || 'Status kerja belum diisi'}</p>{/if}</div>
            <div class="tasks">{#if e.super}<p class="soft">Hanya terlihat oleh r00t</p>{:else}{#each tasks(e) as [property, roles] (property)}<p>{property}<span class="soft">{roles.join(', ')}</span></p>{:else}<p class="soft">Belum memegang property</p>{/each}{/if}</div>
            <p class={e.active ? 'good' : 'warn'}>{e.active ? 'Aktif' : 'Nonaktif'}</p>
            <span class="more">Lihat detail</span>
          </a>
          {/if}
{/snippet}

{#if id === 'absen'}
  {#key parts[1]}<Absen start={parts[1]} />{/key}
{:else if /^\d/.test(id) && reads('karyawan')}
  {#if person}{#key person.id}<EmployeePage employee={person} positions={data.positions} tab={parts[1] ?? ''} {flash} {open} onSaved={saved} onReload={load} />{/key}
  {:else}
    <div class="cfg bare">
      <a class="back" href={LIST} onclick={(e) => open(e, LIST)}><span aria-hidden="true">←</span> Kembali ke daftar</a>
      {#if error}<p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>{:else if data}<p class="notice">Karyawan ini tidak ditemukan.</p>{/if}
    </div>
  {/if}
{:else}
<div class="cfg">
  {#if id === 'rekrutmen'}
    {#if recruit}<a class="back" href="{BASE}/rekrutmen" onclick={(e) => open(e, `${BASE}/rekrutmen`)}><span aria-hidden="true">←</span> Kembali ke daftar calon</a>
    {:else}<div class="top"><h1>Rekrutmen</h1>{#if edits('rekrutmen')}<a class="gold" href="{BASE}/rekrutmen/baru" onclick={(e) => open(e, `${BASE}/rekrutmen/baru`)}>Tambah calon karyawan</a>{/if}</div>{/if}
  {:else if id === 'posisi'}<div class="top"><h1>Setting Posisi Karyawan</h1></div>
  {:else if id}<a class="back" href={LIST} onclick={(e) => open(e, LIST)}><span aria-hidden="true">←</span> Kembali ke daftar</a>
  {:else}<div class="top"><h1>Data Karyawan</h1>{#if !adding && edits('karyawan')}<div class="do"><button type="button" class="edge" onclick={() => { adding = true; flash = ''; }}>Tambah yang sudah bekerja</button><a class="gold" href="{BASE}/rekrutmen/baru" onclick={(e) => open(e, `${BASE}/rekrutmen/baru`)}>Rekrut karyawan baru</a></div>{/if}</div>{/if}
  {#if flash}<p class="flash" role="status">{flash}</p>{/if}

  {#if error}
    <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if id === 'rekrutmen'}
    {#if data && recruit === 'baru' && !edits('rekrutmen')}<p class="notice">Akun ini hanya bisa melihat data rekrutmen.</p>{:else if data && recruit}<RecruitPage id={recruit} positions={data.positions} {employees} {open} {go} />{:else if data}<Recruits {open} />{/if}
  {:else if id === 'posisi'}
    {#if data}<PositionPage positions={data.positions} onSaved={saved} onReload={load} />{/if}
  {:else if id && !reads('karyawan')}
    <p class="notice">Akun ini tidak punya akses ke detail karyawan.</p>
  {:else if id && data}
    <p class="notice">Karyawan ini tidak ditemukan.</p>
  {:else if data}
    {#if adding}<EmployeeForm positions={data.positions} onSaved={saved} onReload={load} onCancel={() => (adding = false)} />{/if}
    {#if employees.length}
      <div class="sum">
        <section><p class="soft">Karyawan aktif</p><p class="big">{active.length}</p>{#if reads('karyawan')}<p class="soft">{counts.map(([name, n]) => `${name} ${n}`).join(' · ')}</p>{/if}</section>
        <section>
          <p class="soft">Property yang timnya belum lengkap</p>
          {#if data.gaps.length}
            <ul>{#each data.gaps as g (g.slug)}<li><a href="/management-property/{g.slug}/tim" onclick={(e) => open(e, `/management-property/${g.slug}/tim`)}>{g.name}</a><span class="warn">Belum ada {g.roles.join(' dan ')}</span></li>{/each}</ul>
          {:else}<p class="good all">Semua property sudah punya PIC Utama dan Cleaning Service.</p>{/if}
        </section>
      </div>
      <label class="find"><span>Cari</span><input type="search" bind:value={search} placeholder={reads('karyawan') ? 'Nama, posisi, atau property' : 'Nama atau posisi'} autocomplete="off" /></label>
      {#if supers.length}
        <h2>Super Admin</h2>
        <div class="list">{#each supers as e (e.id)}{@render row(e)}{/each}</div>
      {/if}
      {#if owners.length}
        <h2>Owner Mesvara</h2>
        <div class="list">{#each owners as e (e.id)}{@render row(e)}{/each}</div>
      {/if}
      {#if supers.length || owners.length}<h2>Karyawan</h2>{/if}
      <div class="list">
        {#each shown.filter((e) => !e.owner && !e.super) as e (e.id)}{@render row(e)}
        {:else}
          <p class="notice">{#if words.length}Tidak ada karyawan yang cocok. <button type="button" onclick={() => (search = '')}>Tampilkan semua</button>{:else}Belum ada karyawan.{/if}</p>
        {/each}
      </div>
    {:else if !adding}
      <p class="notice">Belum ada karyawan. Yang ditambahkan di sini bisa dipilih di tab Tim Pengelola, peserta visit, dan penanggung jawab persiapan.</p>
    {/if}
  {/if}
</div>
{/if}

<style>
  .bare { padding: 10px 28px 8px; }
  h1 { font-size: 28px; }
  h2 { margin: 0 0 10px; font-size: 18px; }
  .list + h2 { margin-top: 24px; }
  .do { display: flex; flex-wrap: wrap; gap: 8px; }
  .flash { margin-bottom: 16px; font-size: 15px; color: #ebcd88; }
  .back { margin-bottom: 8px; }
  .sum { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: 14px; margin-bottom: 20px; }
  .sum section { padding: 16px 18px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .big { margin: 2px 0; font-size: 28px; font-weight: 600; line-height: 1.2; }
  .all { margin-top: 8px; font-size: 14px; }
  ul { max-height: 132px; margin: 6px 0 0; padding: 0; overflow-y: auto; list-style: none; }
  li { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 2px 16px; padding: 6px 0; font-size: 14px; overflow-wrap: anywhere; }
  li a { font-weight: 600; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .find { display: grid; gap: 7px; max-width: 340px; margin-bottom: 16px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .find input { width: 100%; height: 44px; padding: 0 13px; font: inherit; font-size: 15px; font-weight: 400; color: #f6f0e5; background: #0c1110; border: 1px solid #766b4c; border-radius: 8px; appearance: none; }
  .list { overflow: hidden; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .list .notice { border: 0; }
  .person { display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(0, 1.1fr) minmax(0, 1.5fr) 70px 90px; gap: 8px 18px; align-items: center; padding: 14px 18px; font-size: 14px; overflow-wrap: anywhere; }
  .person + .person { border-top: 1px solid #2f2c1e; }
  .person:hover { background: rgb(216 174 82 / 0.07); }
  .person:focus-visible { outline-offset: -2px; }
  .tasks { display: grid; gap: 6px; }
  .tasks span { display: block; }
  .more { font-weight: 600; text-align: right; white-space: nowrap; color: #ebcd88; }
  .off :is(h3, p:not(.warn)) { color: #9d9a91; }
  @media (max-width: 900px) { .bare { padding: 4px 16px 8px; } }
  @media (max-width: 1000px) {
    .sum { grid-template-columns: 1fr; }
    .person { grid-template-columns: 1fr auto; }
    .person > :nth-child(4) { grid-area: 1 / 2; }
    .person > :nth-child(2), .tasks { grid-column: 1 / -1; }
    .more { grid-column: 1 / -1; text-align: left; }
    .find input { font-size: 16px; }
  }
</style>
