<!-- Halaman satu karyawan: data, penugasan sekarang, dan riwayatnya. -->
<script>
  import EmployeeForm from './EmployeeForm.svelte';
  import { edits, reads, sees } from './access.svelte.js';
  import { api, day, explain } from './shared.js';

  let { employee: e, positions, open, onSaved, onReload } = $props();

  let mode = $state(''); // '', 'ubah', atau 'nonaktif'
  let failure = $state('');
  let busy = $state(false);
  let now = $derived(e.assignments.filter((a) => !a.endedOn));
  let past = $derived(e.assignments.filter((a) => a.endedOn));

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
</script>

{#snippet line(label, value)}<p class="line"><span class="soft">{label}</span><b class={!value && 'none'}>{value || 'Belum diisi'}</b></p>{/snippet}
{#snippet task(a)}
  <div class="item">
    <div class="what">
      {#if a.slug}<a href="/management-property/{a.slug}/tim" onclick={(event) => open(event, `/management-property/${a.slug}/tim`)}>{a.property}</a>{:else}<b>{a.property}</b>{/if}
      <p class="role">{a.role}</p>
    </div>
    <p class="soft">{a.startedOn ? day(a.startedOn) : 'Tanggal mulai belum diisi'}{a.endedOn ? ` sampai ${day(a.endedOn)}` : a.startedOn ? ' sampai sekarang' : ''}</p>
  </div>
{/snippet}

<div class="top">
  <div><h1>{e.name}</h1><p class="sub">{e.owner ? 'Owner Mesvara' : e.position || 'Posisi belum diisi'} <span class={['tag', !e.active && 'plain']}>{e.active ? 'Aktif' : 'Nonaktif'}</span></p></div>
  {#if !mode && edits('karyawan')}
    <div class="do"><button type="button" class="edge" onclick={() => (mode = 'ubah')}>Ubah data</button>
      <button type="button" class="edge" disabled={busy} onclick={() => (e.active ? (mode = 'nonaktif') : activate())}>{e.active ? 'Nonaktifkan' : 'Aktifkan lagi'}</button></div>
  {/if}
</div>
{#if failure}<p class="warn fail" role="alert">{failure} <button type="button" onclick={reload}>Muat data terbaru</button></p>{/if}
{#if mode}{#key mode}<EmployeeForm employee={e} {positions} leaving={mode === 'nonaktif'} onSaved={done} onReload={reload} onCancel={() => (mode = '')} />{/key}{/if}

<div class="panels">
  <section>
    <h2>Data</h2>
    {@render line('Nomor HP', e.phone)}
    {@render line('Email', e.email)}
    {#if e.username}{@render line('Akun login', e.username)}{/if}
    {#if !e.owner}{@render line('Status kerja', e.status)}
    {@render line('Tanggal masuk', e.joinedOn && day(e.joinedOn))}{/if}
    {#if e.candidateId && sees('rekrutmen')}<p class="line"><span class="soft">Rekrutmen</span><a class="from" href="/karyawan/rekrutmen/{e.candidateId}" onclick={(event) => open(event, `/karyawan/rekrutmen/${e.candidateId}`)}>{reads('rekrutmen') ? 'CV, KTP, dan kontrak' : 'Gaji dan data kontrak'}</a></p>{/if}
    {#if !e.active}{@render line('Tanggal keluar', e.leftOn && day(e.leftOn))}{/if}
  </section>
  <section>
    <h2>Penugasan sekarang</h2>
    {#each now as a (a)}{@render task(a)}{:else}<p class="soft gap">Belum memegang property. Penugasan diatur di tab Tim Pengelola tiap property.</p>{/each}
    {#if past.length}
      <h2 class="next">Riwayat penugasan</h2>
      {#each past as a (a)}{@render task(a)}{/each}
    {/if}
  </section>
</div>

<style>
  h1 { font-size: 28px; }
  .sub { margin-top: 6px; font-size: 15px; color: #ebcd88; }
  .do { display: flex; flex-wrap: wrap; gap: 8px; }
  .fail { margin-bottom: 16px; font-size: 14px; }
  .fail button { color: #ebcd88; text-decoration: underline; }
  .panels { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: 16px; align-items: start; }
  section { padding: 20px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  h2 { margin-bottom: 8px; }
  .next { margin-top: 28px; }
  .none { font-weight: 400; color: #9d9a91; }
  :is(.item a, .from) { font-weight: 600; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .role { font-size: 14px; color: #d4cfc3; }
  .gap { margin-top: 10px; }
  @media (max-width: 1000px) { .panels { grid-template-columns: 1fr; } }
</style>
