<!-- Bagian "Vendor" di menu Konfigurasi: pihak luar yang dipanggil atau dibayar per layanan. Dipakai di form Kegiatan, dan kategori dengan purpose juga dipakai form lain. -->
<script>
  import PhoneField from './PhoneField.svelte';
  import PlaceFields from './PlaceFields.svelte';
  import SaveBar from './SaveBar.svelte';
  import VendorCategories from './VendorCategories.svelte';
  import { api, explain, minute, placeName, problem } from './shared.js';

  let { changed = $bindable(false) } = $props();

  const PATH = '/api/vendor';
  let data = $state.raw(null); // { vendors, categories, contactKinds }
  let wilayah = $state.raw([]);
  let error = $state('');
  let flash = $state('');
  let search = $state('');
  let picked = $state(0); // nomor kategori yang sedang dibuka, kalau tidak ada dipakai yang pertama
  let managing = $state(false); // "Kelola kategori" sedang dibuka
  let categoryDirty = $state(false);
  let form = $state(null);
  let before = $state('');
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let dirty = $derived((!!form && JSON.stringify(form) !== before) || categoryDirty);
  let category = $derived(data?.categories.find((c) => c.id === picked) ?? data?.categories[0]);
  $effect(() => {
    changed = dirty;
    return () => (changed = false);
  });

  let mine = $derived((data?.vendors ?? []).filter((a) => a.categoryId === category?.id));
  let vendors = $derived.by(() => {
    const words = search.toLowerCase().split(/\s+/).filter(Boolean);
    return mine
      .filter((a) => {
        const text = [a.name, a.note, a.address, placeOf(a), ...a.contacts.flatMap((c) => [c.name, c.phone, c.kind])].join(' ').toLowerCase();
        return a.id === form?.id || words.every((w) => text.includes(w));
      })
      .sort((a, b) => b.active - a.active);
  });

  async function load() {
    error = '';
    const [res, options] = await Promise.all([api('GET', PATH), api('GET', '/api/pilihan')]);
    const failed = [res, options].find((r) => r.status !== 200);
    if (failed) {
      error = problem(failed.status);
      return;
    }
    wilayah = options.data.wilayah;
    data = res.data;
  }
  load();

  const placeOf = (a) => (a.wilayah ? `${placeName(wilayah, a.wilayah)} ${wilayah.find((w) => w.code === a.wilayah)?.postcode ?? ''}`.trim() : '');

  // Kontak. id hanya untuk menandai kotaknya di layar.
  const MAX_CONTACTS = 10; // sama dengan maxVendorContacts di vendor.go
  let lastId = 0;
  const filled = (c) => !!(c.name || c.phone || c.kind);
  const blank = () => ({ name: '', phone: '', kind: '', id: ++lastId });
  function removeContact(contact) {
    if (filled(contact) && !confirm(`Hapus ${contact.name || 'kontak ini'}? Baru berlaku setelah disimpan.`)) return;
    form.contacts = form.contacts.filter((c) => c.id !== contact.id);
    if (!form.contacts.length) form.contacts.push(blank());
    // Urutannya berubah, jadi pesan salah per kontak tidak cocok lagi.
    clear(...Object.keys(errors).filter((key) => key.startsWith('contacts.')));
  }

  const mayLeave = () => !dirty || confirm('Isian belum disimpan. Lanjut tanpa menyimpan?');
  function choose(next) {
    if (next === category.id || !mayLeave()) return;
    close();
    managing = false;
    flash = search = '';
    picked = next;
  }
  function manage() {
    if (!mayLeave()) return;
    close();
    flash = '';
    managing = true;
  }
  function categorySaved(latest, message) {
    const added = latest.categories.find((c) => !data.categories.some((old) => old.id === c.id));
    if (added) picked = added.id;
    data = latest;
    flash = message;
  }
  function edit(a) {
    if (!mayLeave()) return;
    close();
    managing = false;
    flash = '';
    form = { id: a?.id ?? 0, version: a?.version ?? 0, categoryId: category.id, active: a?.active ?? true, name: a?.name ?? '', wilayah: a?.wilayah ?? '', address: a?.address ?? '', mapUrl: a?.mapUrl ?? '',
      contacts: (a?.contacts.length ? a.contacts : [{ name: '', phone: '', kind: '' }]).map((c) => ({ ...c, id: ++lastId })), note: a?.note ?? '' };
    before = JSON.stringify(form);
  }
  function close() {
    form = null;
    failure = '';
    stale = false;
    errors = {};
  }
  function reload() {
    close();
    managing = false;
    load();
  }
  async function send(method, body, message) {
    if (saving) return;
    saving = true;
    failure = flash = '';
    const res = await api(method, body.id ? `${PATH}/${body.id}` : PATH, body);
    saving = false;
    if (res.status === 200) {
      data = res.data;
      // Vendor yang baru disimpan harus langsung kelihatan.
      if (method === 'POST') search = '';
      close();
      flash = message;
      return;
    }
    ({ failure, stale, errors } = explain(res.status, res.data));
  }
  // Pesan salah hilang begitu isiannya diganti.
  function clear(...keys) {
    const left = Object.entries(errors).filter(([key]) => !keys.includes(key));
    if (left.length === Object.keys(errors).length) return;
    errors = Object.fromEntries(left);
    if (!left.length) failure = '';
  }
  function save(event) {
    event.preventDefault();
    send(form.id ? 'PUT' : 'POST', form, form.id ? 'Vendor tersimpan.' : 'Vendor ditambahkan.');
  }
  function toggle(a) {
    if (!mayLeave()) return;
    close();
    send('PUT', { ...a, active: !a.active }, `${a.name} ${a.active ? 'dinonaktifkan' : 'diaktifkan lagi'}.`);
  }
  function remove(a) {
    if (!confirm(`Hapus vendor ${a.name}? Kalau hanya tidak dipakai lagi, cukup dinonaktifkan.`) || !mayLeave()) return;
    close();
    send('DELETE', { id: a.id, version: a.version }, `Vendor ${a.name} dihapus.`);
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}
{#snippet editor()}
  <form class="vf box" novalidate autocomplete="off" onsubmit={save}>
    <label class="field"><span>Nama vendor<em>&nbsp;(wajib)</em></span><input bind:value={form.name} maxlength="120" autocomplete="off" aria-invalid={errors.name ? 'true' : undefined} oninput={() => clear('name')} {@attach (el) => el.focus()} />{@render wrong('name')}</label>
    <div class="group gap" role="group" aria-labelledby="alamat-vendor">
      <p id="alamat-vendor">Alamat vendor</p>
      <PlaceFields {wilayah} code={form.wilayah} error={errors.wilayah} onChange={(code) => { form.wilayah = code; clear('wilayah'); }} />
      <label class="field"><span>Alamat</span><input bind:value={form.address} maxlength="500" autocomplete="off" placeholder="Jalan, nomor, RT/RW, atau patokan" aria-invalid={errors.address ? 'true' : undefined} oninput={() => clear('address')} />{@render wrong('address')}</label>
    </div>
    <label class="field gap"><span>Link Google Maps</span><input bind:value={form.mapUrl} type="url" maxlength="1000" autocomplete="off" placeholder="https://maps.app.goo.gl/…" aria-invalid={errors.mapUrl ? 'true' : undefined} oninput={() => clear('mapUrl')} />{@render wrong('mapUrl')}</label>
    <div class="group gap" role="group" aria-labelledby="kontak-vendor">
      <p id="kontak-vendor">Kontak</p>
      {#each form.contacts as c, i (c.id)}
        <div class="contact" role="group" aria-label="Kontak {i + 1}">
          <div class="head"><p>Kontak {i + 1}</p>
            {#if form.contacts.length > 1 || filled(c)}<button type="button" class="edge" aria-label="Hapus kontak {i + 1}" onclick={() => removeContact(c)}>Hapus kontak</button>{/if}</div>
          <div class="grid three">
            <label class="field"><span>Nama</span><input bind:value={c.name} maxlength="120" autocomplete="off" aria-invalid={errors[`contacts.${i}.name`] ? 'true' : undefined} oninput={() => clear(`contacts.${i}.name`)} />{@render wrong(`contacts.${i}.name`)}</label>
            <PhoneField label="Nomor HP" value={c.phone} error={errors[`contacts.${i}.phone`]} onChange={(phone) => { c.phone = phone; clear(`contacts.${i}.phone`, `contacts.${i}.name`); }} />
            <label class="field"><span>Jenis</span><select bind:value={c.kind} aria-invalid={errors[`contacts.${i}.kind`] ? 'true' : undefined} onchange={() => clear(`contacts.${i}.kind`)}><option value="">Pilih jenis</option>{#each data.contactKinds as k (k)}<option>{k}</option>{/each}</select>{@render wrong(`contacts.${i}.kind`)}</label>
          </div>
        </div>
      {/each}
      {#if form.contacts.length < MAX_CONTACTS}<button type="button" class="edge" onclick={() => form.contacts.push(blank())}>Tambah kontak</button>
      {:else}<p class="soft">Kontak maksimal {MAX_CONTACTS}.</p>{/if}
    </div>
    <label class="field gap"><span>Catatan</span><input bind:value={form.note} maxlength="500" autocomplete="off" placeholder="Misalnya jam layanan" aria-invalid={errors.note ? 'true' : undefined} oninput={() => clear('note')} />{@render wrong('note')}</label>
    <SaveBar label="Simpan vendor" {saving} changed={dirty} {failure} {stale} onReload={reload} onCancel={close} />
  </form>
{/snippet}

<section aria-labelledby="vendor">
  <div class="top main"><h2 id="vendor">Vendor</h2>
    {#if data}<div class="pick" role="group" aria-label="Kategori vendor">{#each data.categories as c (c.id)}<button type="button" class={c === category ? 'on' : ''} aria-pressed={c === category} onclick={(e) => { choose(c.id); e.currentTarget.scrollIntoView({ block: 'nearest', inline: 'center' }); }}>{c.name}</button>{/each}</div>{/if}</div>
  <div class="top"><div><h3>{category?.name ?? 'Belum ada kategori'}</h3><p class="soft">Pihak luar yang dipanggil atau dibayar per layanan. Dipakai di Kegiatan dan Maintenance{category?.purpose === 'internet' ? ', dan untuk pilihan provider internet di Profile property' : ''}.</p></div>
    {#if data}<div class="buttons">{#if !managing}<button type="button" class="edge" onclick={manage}>Kelola kategori</button>{/if}{#if category && form?.id !== 0}<button type="button" class="edge" onclick={() => edit()}>Tambah vendor</button>{/if}</div>{/if}</div>
  {#if flash}<p class="flash" role="status">{flash}</p>{/if}
  {#if error && !data}<p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if !data}<p class="soft">Memuat…</p>
  {:else}
    {#if failure && !form}<p class="notice fail" role="alert">{failure} {#if stale}<button type="button" onclick={reload}>Muat data terbaru</button>{/if}</p>{/if}
    {#if managing}<VendorCategories {data} bind:dirty={categoryDirty} onSaved={categorySaved} onReload={reload} onClose={() => (managing = false)} />{/if}
    {#if form?.id === 0}{@render editor()}{/if}
    {#if mine.length}
      <div class="vf find"><label class="field"><span>Cari</span><input type="search" bind:value={search} autocomplete="off" placeholder="Nama, kontak, atau alamat" /></label></div>
    {/if}
    {#each vendors as a (a.id)}
      {#if form?.id === a.id}{@render editor()}
      {:else}
        <div class={['item', !a.active && 'off']}>
          <div class="what"><p class="name"><b>{a.name}</b>{#if !a.active}<span class="tag plain">Nonaktif</span>{/if}</p>
            {#each a.contacts as c, i (i)}<p class="reach">{#if c.kind}<span class="soft">{c.kind}</span>{/if}{#if c.name}<span>{c.name}</span>{/if}{#if c.phone}<a href="tel:{c.phone}">{c.phone}</a>{/if}</p>
            {:else}<p class="soft">Kontak belum diisi</p>{/each}
            {#if a.address || a.wilayah}<p>{[a.address, placeOf(a)].filter(Boolean).join(', ')}</p>{/if}
            {#if a.mapUrl}<p class="reach"><a href={a.mapUrl} target="_blank" rel="noopener noreferrer">Buka di Google Maps</a></p>{/if}
            {#if a.note}<p>{a.note}</p>{/if}
            {#if a.updatedBy}<p class="soft">Diubah {minute(a.updatedAt)} oleh {a.updatedBy}</p>{/if}</div>
          <div class="do"><button type="button" class="edge" aria-label="Ubah {a.name}" onclick={() => edit(a)}>Ubah</button>
            <button type="button" class="edge" disabled={saving} aria-label="{a.active ? 'Nonaktifkan' : 'Aktifkan'} {a.name}" onclick={() => toggle(a)}>{a.active ? 'Nonaktifkan' : 'Aktifkan'}</button>
            <button type="button" class="edge" disabled={saving} aria-label="Hapus {a.name}" onclick={() => remove(a)}>Hapus</button></div>
        </div>
      {/if}
    {:else}{#if !form && category}<p class="soft">{mine.length ? 'Tidak ada vendor yang cocok.' : `Belum ada vendor ${category.name}.`}</p>{/if}{/each}
  {/if}
</section>

<style>
  section { max-width: 1100px; padding: 20px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .buttons { display: flex; flex-wrap: wrap; gap: 8px; }
  .flash { margin-bottom: 12px; font-size: 15px; color: #ebcd88; }
  .fail { margin-bottom: 12px; }
  .gap { margin-top: 18px; }
  /* Sama dengan alamat dan PIC di ManagementData.svelte: label kelompok setingkat dengan label isian lain. */
  .group > p { margin-bottom: 10px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .group :global(.field span) { font-weight: 400; color: #b5b0a4; }
  .group > :global(.field) { margin-top: 16px; }
  .contact { margin-bottom: 14px; padding: 12px 14px 16px; background: rgb(255 255 255 / 0.02); border: 1px solid #2f2c1e; border-radius: 10px; }
  .head { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 40px; margin-bottom: 8px; font-size: 13px; color: #b5b0a4; }
  .find { max-width: 420px; margin-bottom: 8px; }
  .main { margin-bottom: 20px; }
  /* Sama dengan .pick di PropertyOptions.svelte. */
  .pick { display: flex; max-width: 100%; padding: 3px; overflow-x: auto; scrollbar-width: none; background: #11181a; border: 1px solid #3b4240; border-radius: 10px; }
  .pick button { flex: none; min-height: 34px; padding: 0 16px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .pick button:hover { color: #f6f0e5; }
  .pick button:focus-visible { outline-offset: -2px; }
  .pick .on, .pick .on:hover { color: #211a0b; background: #cfa953; }
  .item:last-child { border-bottom: 0; }
  .item p { font-size: 14px; }
  .item .name { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; margin-top: 0; font-size: 15px; }
  .item .tag { margin-left: 0; }
  .item .soft { font-size: 13px; }
  .reach { display: flex; flex-wrap: wrap; gap: 2px 16px; }
  .reach a { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .off b { font-weight: 400; color: #b5b0a4; }
  @media (max-width: 900px) {
    section { padding: 16px 14px; }
    section :global(.actions .note:not(:has(p))) { display: none; }
    .find { max-width: none; }
  }
</style>
