<!-- Tab Dokumen di halaman karyawan: CV, KTP, dan kontrak. -->
<script>
  import { untrack } from 'svelte';
  import './form.css';
  import PhotoPicker from './PhotoPicker.svelte';
  import SaveBar from './SaveBar.svelte';
  import { edits } from './access.svelte.js';
  import { api, explain, page, problem } from './shared.js';

  let { employee, onSaved } = $props();

  // Batasnya sama dengan documentLimits di candidate.go.
  const KINDS = [{ key: 'ktp', label: 'KTP', max: 2 }, { key: 'contract', label: 'Kontrak bertanda tangan', max: 10 }, { key: 'cv', label: 'CV', max: 5 }];
  let docs = $state.raw(null); // dari server
  let form = $state(null);
  let names = $state({}); // nama asli PDF
  let error = $state('');
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let saving = $state(false);
  let busy = $state({ cv: false, ktp: false, contract: false });
  let changed = $derived(!!form && KINDS.some((k) => String(form[k.key]) !== String(docs[k.key])));

  $effect(() => {
    page.unsaved = changed;
    return () => (page.unsaved = false);
  });
  async function load() {
    form = null;
    error = failure = '';
    errors = {};
    const { status, data } = await api('GET', `/api/karyawan/${employee.id}/dokumen`);
    if (status !== 200) return void (error = problem(status));
    docs = data.documents;
    names = { ...docs.fileNames };
  }
  untrack(load);

  async function save(event) {
    event.preventDefault();
    if (saving) return;
    saving = true;
    failure = '';
    const { status, data } = await api('PUT', `/api/karyawan/${employee.id}/dokumen`, { ...form, version: docs.version });
    saving = false;
    if (status !== 200) return void ({ failure, stale, errors } = explain(status, data));
    await load();
    onSaved(data, 'Dokumen tersimpan.');
  }
</script>

{#if error}
  <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
{:else if form}
  <form class="vf box" novalidate onsubmit={save}>
    <h2>Ubah dokumen</h2>
    <div class="grid">
      {#each KINDS as { key, label, max } (key)}
        <div class="field"><span>{label}<em>&nbsp;(opsional)</em></span>
          <PhotoPicker to="/api/berkas" from="/api/berkas" pdf photos={form[key]} {max} {label} text="Unggah PDF atau foto" {names} bind:busy={busy[key]} onNamed={(f, name) => (names[f] = name)} onChange={(list) => (form[key] = list)} />
          {#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}</div>
      {/each}
    </div>
    <SaveBar label="Simpan" {saving} {changed} busy={Object.values(busy).some(Boolean)} {failure} {stale} onReload={load} onCancel={() => { form = null; errors = {}; failure = ''; }} />
  </form>
{:else if docs}
  <div class="top"><h2>Dokumen</h2>{#if edits('dokumen')}<button type="button" class="edge" onclick={() => (form = { cv: [...docs.cv], ktp: [...docs.ktp], contract: [...docs.contract] })}>Ubah dokumen</button>{/if}</div>
  {#each KINDS as { key, label } (key)}
    <div class="line"><span class="soft">{label}</span>
      {#if docs[key].length}<span class="links">{#each docs[key] as f, n (f)}<a href="/api/berkas/{f}" target="_blank" rel="noopener">{names[f] ?? `Buka foto${docs[key].length > 1 ? ` ${n + 1}` : ''}`}</a>{/each}</span>
      {:else}<b class="none">Belum ada</b>{/if}</div>
  {/each}
{/if}

<style>
  .box h2 { margin-bottom: 14px; font-size: 18px; }
  .none { font-weight: 400; color: #9d9a91; }
  .links { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px 18px; }
  .links a { font-weight: 600; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; overflow-wrap: anywhere; }
</style>
