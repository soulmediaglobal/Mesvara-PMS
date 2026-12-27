<!-- Bagian "Pengaturan Property" di menu Konfigurasi: daftar pilihan untuk form property. Yang sudah tersambung ke formnya ditandai linked dari server. -->
<script>
  import SaveBar from './SaveBar.svelte';
  import SocialIcon from './SocialIcon.svelte';
  import SourceForm from './SourceForm.svelte';
  import { api, explain, problem } from './shared.js';

  let { changed = $bindable(false) } = $props();

  const PATH = '/api/pengaturan-property';
  let data = $state.raw(null); // { options, lists }
  // Nama pendek di tombol, supaya semuanya muat satu baris. Nama lengkapnya dari server, tampil di judul daftar.
  const SHORT = { sumber: 'Sumber', jenis: 'Jenis', ruangan: 'Ruangan', fasilitas: 'Fasilitas & Barang', ota: 'OTA' };
  // Daftar "Fasilitas & Barang" berisi dua jenis, tersimpan di list masing-masing.
  const KINDS = [
    { key: 'fasilitas', label: 'Fasilitas', about: 'Cukup ada atau tidak' },
    { key: 'barang', label: 'Barang', about: 'Punya jumlah, merek, dan lokasi' },
  ];
  let key = $state('sumber'); // daftar yang sedang dibuka
  let error = $state('');
  let flash = $state('');
  let form = $state(null); // { id, name, list }, id 0 untuk pilihan baru
  let before = $state.raw({ name: '', list: '' });
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let sourceDirty = $state(false); // form sumber permintaan, isinya diurus SourceForm
  let dirty = $derived(!!form && (form.name !== before.name || form.list !== before.list || sourceDirty));
  $effect(() => {
    changed = dirty;
    return () => (changed = false);
  });

  let list = $derived(data?.lists.find((l) => l.key === key));
  let mixed = $derived(key === 'fasilitas');
  let options = $derived((data?.options ?? []).filter((o) => o.list === key || (mixed && o.list === 'barang')).sort((a, b) => b.active - a.active || a.id - b.id));
  let groups = $derived(mixed ? KINDS.map((k) => ({ ...k, options: options.filter((o) => o.list === k.key) })) : [{ key, options }]);

  async function load() {
    error = '';
    const res = await api('GET', PATH);
    if (res.status === 200) data = res.data;
    else error = problem(res.status);
  }
  load();

  function close() {
    form = null;
    failure = '';
    stale = false;
    errors = {};
  }
  const mayLeave = () => !dirty || confirm('Isian belum disimpan. Lanjut tanpa menyimpan?');
  function choose(next) {
    if (next === key || !mayLeave()) return;
    close();
    flash = '';
    key = next;
  }
  function edit(o) {
    if (!mayLeave()) return;
    close();
    flash = '';
    before = { name: o?.name ?? '', list: o?.list ?? (mixed ? '' : key) };
    form = { id: o?.id ?? 0, ...before };
  }
  function reload() {
    close();
    load();
  }
  async function send(method, id, body, message) {
    if (saving) return;
    saving = true;
    failure = flash = '';
    const res = await api(method, id ? `${PATH}/${id}` : PATH, body);
    saving = false;
    if (res.status === 200) {
      data = res.data;
      close();
      flash = message;
      return;
    }
    ({ failure, stale, errors } = explain(res.status, res.data));
  }
  function saved(latest, message) {
    data = latest;
    close();
    flash = message;
  }
  function save(event) {
    event.preventDefault();
    if (!form.list) {
      errors = { list: 'Pilih Fasilitas atau Barang.' };
      return;
    }
    const o = options.find((x) => x.id === form.id);
    if (o) send('PUT', o.id, { list: form.list, name: form.name, active: o.active, version: o.version }, 'Pilihan tersimpan.');
    else send('POST', 0, { list: form.list, name: form.name }, 'Pilihan ditambahkan.');
  }
  function toggle(o) {
    if (!mayLeave()) return;
    form = null;
    send('PUT', o.id, { name: o.name, active: !o.active, version: o.version }, `${o.name} ${o.active ? 'dinonaktifkan' : 'diaktifkan lagi'}.`);
  }
  function remove(o) {
    if (!confirm(`Hapus ${o.name} dari ${list.label}?`)) return;
    form = null;
    send('DELETE', o.id, { version: o.version }, `${o.name} dihapus.`);
  }
</script>

{#snippet editor()}
  {#if key === 'sumber'}
    <SourceForm source={options.find((o) => o.id === form.id)} {data} bind:dirty={sourceDirty} onSaved={saved} onReload={reload} onCancel={close} />
  {:else}
  <form class="vf box" novalidate onsubmit={save}>
    {#if mixed}
      <div class="field kind"><span id="masuk-ke">Masuk ke</span>
        <div class="pick" role="group" aria-labelledby="masuk-ke">{#each KINDS as k (k.key)}<button type="button" class={form.list === k.key ? 'on' : ''} aria-pressed={form.list === k.key} onclick={() => { form.list = k.key; errors = {}; }}>{k.label}</button>{/each}</div>
        {#if form.list}<small class="soft">{KINDS.find((k) => k.key === form.list).about}.</small>{/if}
        {#if errors.list}<small class="wrong">{errors.list}</small>{/if}</div>
    {/if}
    <label class="field"><span>{form.id || mixed ? 'Nama pilihan' : `Pilihan baru di ${list.label}`}</span>
      <input bind:value={form.name} maxlength="60" autocomplete="off" aria-invalid={errors.name ? 'true' : undefined} {@attach (el) => el.focus()} />
      {#if errors.name}<small class="wrong">{errors.name}</small>{/if}</label>
    <SaveBar label="Simpan pilihan" {saving} changed={dirty} {failure} {stale} onReload={reload} onCancel={close} />
  </form>
  {/if}
{/snippet}

<section aria-labelledby="pengaturan-property">
  <div class="top main"><h2 id="pengaturan-property">Pengaturan Property</h2>
    {#if data}<div class="pick" role="group" aria-label="Daftar pilihan">{#each data.lists as l (l.key)}<button type="button" class={l.key === key ? 'on' : ''} aria-pressed={l.key === key} aria-label={l.label} onclick={(e) => { choose(l.key); e.currentTarget.scrollIntoView({ block: 'nearest', inline: 'center' }); }}>{SHORT[l.key]}</button>{/each}</div>{/if}</div>
  {#if error}<p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if !data}<p class="soft">Memuat…</p>
  {:else}
    <div class="top"><div><h3>{list.label}</h3><p class="soft">{list.linked ? `Dipakai di ${list.used}.` : `Untuk ${list.used}. Belum tersambung, jadi pilihan di form itu belum ikut berubah.`}</p></div>
      {#if form?.id !== 0}<button type="button" class="edge" onclick={() => edit()}>Tambah pilihan</button>{/if}</div>
    {#if flash}<p class="flash" role="status">{flash}</p>{/if}
    {#if failure && !form}<p class="notice fail" role="alert">{failure} {#if stale}<button type="button" onclick={reload}>Muat data terbaru</button>{/if}</p>{/if}
    {#if form?.id === 0}{@render editor()}{/if}
    {#each groups as g (g.key)}
    {#if g.label}<p class="group"><b>{g.label}</b><span class="soft">{g.about}</span></p>
      {#if !g.options.length}<p class="soft">Belum ada pilihan.</p>{/if}{/if}
    {#each g.options as o (o.id)}
      {#if form?.id === o.id}{@render editor()}
      {:else}
        <div class={['item', !o.active && 'off']}>
          {#if o.channel}<SocialIcon channel={o.channel} size={36} />{/if}
          <div class="what"><p><b>{o.name}</b>{#if !o.active}<span class="tag plain">Nonaktif</span>{/if}{#if o.required}<span class="tag plain">Dikunci</span>{:else if o.fixedName}<span class="tag plain">Nama dikunci</span>{/if}</p>
            {#if o.mode === 'offline'}<p class="soft">Offline</p>{:else if o.accountId}<p class="soft">Online, {o.channel}, {o.username}</p>{:else if o.mode}<p class="soft">Online, {o.channel}. <span class="warn">Akun belum dihubungkan</span></p>{/if}</div>
          <div class="do">
            {#if !o.fixedName}<button type="button" class="edge" aria-label="{o.mode || mixed ? 'Ubah' : 'Ubah nama'} {o.name}" onclick={() => edit(o)}>{o.mode || mixed ? 'Ubah' : 'Ubah nama'}</button>{/if}
            {#if !o.required}<button type="button" class="edge" disabled={saving} aria-label="{o.active ? 'Nonaktifkan' : 'Aktifkan'} {o.name}" onclick={() => toggle(o)}>{o.active ? 'Nonaktifkan' : 'Aktifkan'}</button>{/if}
            {#if !o.builtin}<button type="button" class="edge" disabled={saving} aria-label="Hapus {o.name}" onclick={() => remove(o)}>Hapus</button>{/if}
          </div>
        </div>
      {/if}
    {/each}
    {/each}
  {/if}
</section>

<style>
  section { max-width: 1100px; padding: 20px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .main { margin-bottom: 20px; }
  /* Sama dengan .pick di InsightTab.svelte. */
  .pick { display: flex; max-width: 100%; padding: 3px; overflow-x: auto; scrollbar-width: none; background: #11181a; border: 1px solid #3b4240; border-radius: 10px; }
  .pick button { flex: none; min-height: 34px; padding: 0 16px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .pick button:hover { color: #f6f0e5; }
  .pick button:focus-visible { outline-offset: -2px; }
  .pick .on, .pick .on:hover { color: #211a0b; background: #cfa953; }
  .kind { margin-bottom: 18px; }
  .kind .pick { width: fit-content; background: #0c1110; }
  .kind small.soft { font-size: 13px; }
  .group { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 10px; padding-bottom: 8px; border-bottom: 1px solid #3f3922; }
  .group b { font-size: 15px; font-weight: 600; color: #ebcd88; }
  .item + .group, .soft + .group { margin-top: 26px; }
  .flash { margin-bottom: 12px; font-size: 15px; color: #ebcd88; }
  .fail { margin-bottom: 12px; }
  .item { min-height: 60px; padding: 9px 0; }
  .item:last-child { border-bottom: 0; }
  .off b { font-weight: 400; color: #b5b0a4; }
  @media (max-width: 900px) {
    section { padding: 16px 14px; }
    section :global(.actions .note:not(:has(p))) { display: none; }
  }
</style>
