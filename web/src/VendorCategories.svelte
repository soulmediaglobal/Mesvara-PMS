<!-- "Kelola kategori" di tab Vendor. Tiap kategori satu sub menu, dan yang masih berisi vendor tidak bisa dihapus. -->
<script>
  import SaveBar from './SaveBar.svelte';
  import { api, explain } from './shared.js';

  // data: jawaban /api/vendor. onSaved(data, pesan) menerima jawaban terbaru, onReload memuat ulang.
  let { data, dirty = $bindable(false), onSaved, onReload, onClose } = $props();

  let form = $state(null); // { id, name }, id 0 untuk kategori baru
  let before = $state('');
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let changed = $derived(!!form && form.name !== before);
  $effect(() => {
    dirty = changed;
    return () => (dirty = false);
  });

  const count = (c) => data.vendors.filter((a) => a.categoryId === c.id).length;
  const mayLeave = () => !changed || confirm('Nama kategori belum disimpan. Lanjut tanpa menyimpan?');
  function reset() {
    form = null;
    failure = '';
    stale = false;
    errors = {};
  }
  function edit(c) {
    if (!mayLeave()) return;
    reset();
    before = c?.name ?? '';
    form = { id: c?.id ?? 0, name: before };
  }
  async function send(method, c, message) {
    if (saving) return;
    saving = true;
    failure = '';
    const res = await api(method, `/api/vendor-kategori${c.id ? `/${c.id}` : ''}`, c);
    saving = false;
    if (res.status === 200) {
      reset();
      onSaved(res.data, message);
    } else ({ failure, stale, errors } = explain(res.status, res.data));
  }
  function save(event) {
    event.preventDefault();
    const c = data.categories.find((x) => x.id === form.id);
    send(c ? 'PUT' : 'POST', { id: form.id, name: form.name, version: c?.version ?? 0 }, c ? 'Nama kategori tersimpan.' : 'Kategori ditambahkan.');
  }
  function remove(c) {
    if (!mayLeave() || !confirm(`Hapus kategori ${c.name}?`)) return;
    reset();
    send('DELETE', { id: c.id, version: c.version }, `Kategori ${c.name} dihapus.`);
  }
  function close() {
    if (mayLeave()) onClose();
  }
</script>

{#snippet editor()}
  <form class="vf" novalidate onsubmit={save}>
    <label class="field"><span>{form.id ? 'Nama kategori' : 'Kategori baru'}</span>
      <input bind:value={form.name} maxlength="40" autocomplete="off" placeholder="Misalnya Laundry" aria-invalid={errors.name ? 'true' : undefined} oninput={() => { errors = {}; failure = ''; }} {@attach (el) => el.focus()} />
      {#if errors.name}<small class="wrong">{errors.name}</small>{/if}</label>
    <SaveBar label="Simpan kategori" {saving} {changed} {failure} {stale} {onReload} onCancel={reset} />
  </form>
{/snippet}

<div class="box" role="group" aria-labelledby="kategori-vendor">
  <div class="top"><div><h3 id="kategori-vendor">Kategori vendor</h3><p class="soft">Tiap kategori jadi satu sub menu. Yang masih berisi vendor tidak bisa dihapus.</p></div>
    <button type="button" class="edge" onclick={close}>Selesai</button></div>
  {#if failure && !form}<p class="notice" role="alert">{failure} {#if stale}<button type="button" onclick={onReload}>Muat data terbaru</button>{/if}</p>{/if}
  {#each data.categories as c (c.id)}
    {#if form?.id === c.id}{@render editor()}
    {:else}
      <div class="item">
        <p class="what"><b>{c.name}</b> <span class="soft">{count(c) ? `${count(c)} vendor` : 'Belum ada vendor'}{c.purpose ? ', dipakai di Profile property' : ''}</span></p>
        <div class="do"><button type="button" class="edge" aria-label="Ubah nama {c.name}" onclick={() => edit(c)}>Ubah nama</button>
          {#if !count(c) && !c.purpose}<button type="button" class="edge" disabled={saving} aria-label="Hapus kategori {c.name}" onclick={() => remove(c)}>Hapus</button>{/if}</div>
      </div>
    {/if}
  {/each}
  {#if form?.id === 0}{@render editor()}
  {:else}<button type="button" class="edge add" onclick={() => edit()}>Tambah kategori</button>{/if}
</div>

<style>
  .what .soft { margin-left: 8px; font-size: 13px; }
  form { padding: 14px 0; }
  .add { margin-top: 14px; }
</style>
