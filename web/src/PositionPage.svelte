<!-- Sub menu "Setting Posisi Karyawan": tambah, ganti nama, dan hapus posisi. -->
<script>
  import './form.css';
  import SaveBar from './SaveBar.svelte';
  import { api, explain, page } from './shared.js';

  let { positions, onSaved, onReload } = $props();

  let form = $state(null); // { id, name }, id kosong untuk posisi baru
  let before = '';
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let changed = $derived(!!form && form.name !== before);

  $effect(() => {
    page.unsaved = changed;
    return () => (page.unsaved = false);
  });

  const used = (p) => [p.active && `${p.active} karyawan aktif`, p.inactive && `${p.inactive} nonaktif`, p.applying && `${p.applying} dari rekrutmen`].filter(Boolean).join(', ') || 'Belum dipakai';

  function edit(p) {
    if (changed && !confirm('Isian belum disimpan. Ganti ke posisi lain?')) return;
    before = p?.name ?? '';
    form = { id: p?.id, name: before };
    failure = '';
    errors = {};
  }
  async function send(method, id, body, message) {
    if (saving) return;
    saving = true;
    failure = '';
    const { status, data } = await api(method, `/api/posisi${id ? `/${id}` : ''}`, body);
    saving = false;
    if (status === 200) {
      form = null;
      onSaved(data, message);
      return;
    }
    ({ failure, stale, errors } = explain(status, data));
  }
  function save(event) {
    event.preventDefault();
    send(form.id ? 'PUT' : 'POST', form.id, { name: form.name }, form.id ? 'Nama posisi tersimpan.' : 'Posisi ditambahkan.');
  }
  function remove(p) {
    if (!confirm(`Hapus posisi ${p.name}?`)) return;
    form = null;
    send('DELETE', p.id, undefined, `Posisi ${p.name} dihapus.`);
  }
  const reload = () => { form = null; failure = ''; onReload(); };
</script>

{#snippet editor()}
  <form class="vf box" novalidate onsubmit={save}>
    <label class="field"><span>{form.id ? 'Nama posisi' : 'Nama posisi baru'}</span>
      <input bind:value={form.name} maxlength="80" autocomplete="off" placeholder="Misalnya Sopir" aria-invalid={errors.name ? 'true' : undefined} {@attach (el) => el.focus()} />
      {#if errors.name}<small class="wrong">{errors.name}</small>{/if}</label>
    <SaveBar label="Simpan posisi" {saving} {changed} {failure} {stale} onReload={reload} onCancel={() => { form = null; failure = ''; }} />
  </form>
{/snippet}

<div class="page">
  <div class="top"><p class="soft">Posisi di sini jadi pilihan saat mengisi data karyawan. Yang masih dipakai tidak bisa dihapus.</p>
    {#if !form || form.id}<button type="button" class="gold" onclick={() => edit()}>Tambah posisi</button>{/if}</div>
  {#if failure && !form}<p class="warn fail" role="alert">{failure} <button type="button" onclick={reload}>Muat data terbaru</button></p>{/if}
  {#if form && !form.id}{@render editor()}{/if}
  <div class="list">
    {#each positions as p (p.id)}
      {#if form?.id === p.id}{@render editor()}
      {:else}
        <div class="item">
          <div class="what"><b>{p.name}</b><p class="soft">{used(p)}</p></div>
          <div class="do"><button type="button" class="edge" aria-label="Ubah nama {p.name}" onclick={() => edit(p)}>Ubah nama</button>
            {#if !p.active && !p.inactive && !p.applying}<button type="button" class="edge" disabled={saving} aria-label="Hapus {p.name}" onclick={() => remove(p)}>Hapus</button>{/if}</div>
        </div>
      {/if}
    {:else}<p class="soft none">Belum ada posisi.</p>{/each}
  </div>
</div>

<style>
  .page { max-width: 760px; }
  .top p { flex: 1 1 260px; }
  .fail { margin-bottom: 16px; font-size: 14px; }
  .fail button { color: #ebcd88; text-decoration: underline; }
  .list { padding: 4px 18px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .list .item:last-child { border-bottom: 0; }
  .list form { margin: 12px 0; }
  .none { padding: 14px 0; }
</style>
