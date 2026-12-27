<!-- Tab Profile, listing OTA. Harga dan komisi per OTA ada di tab Pengaturan Harga Sewa. -->
<script>
  import OtaLogo from './OtaLogo.svelte';
  import SaveBar from './SaveBar.svelte';

  let { property, ed, otas } = $props();

  let list = $derived(property.profile.listings);
  // Yang nonaktif di Konfigurasi hanya tampil di listing yang sudah memakainya.
  let saved = $derived(list.find((l) => l.id === ed.form?.id)?.ota);
  let path = $derived(`/api/property/${property.id}/listing`);
  let editing = $derived(ed.key === 'listing' && !!ed.form);
  let bedrooms = $derived(property.roomList.filter((r) => r.kind === 'Kamar Tidur'));
  let busy = $derived(ed.saving || !!ed.form);
  const sold = (l) => (l.roomId === null ? 'Utuh' : (property.roomList.find((r) => r.id === l.roomId)?.name ?? 'Kamar'));

  function save(event) {
    event.preventDefault();
    const { id } = ed.form;
    ed.send(id ? 'PUT' : 'POST', id ? `${path}/${id}` : path, ed.form, 'Listing tersimpan.');
  }
  const toggle = (l) => ed.send('PUT', `${path}/${l.id}`, { ...l, active: !l.active }, `Listing ${l.ota} ${l.active ? 'dinonaktifkan' : 'diaktifkan'}.`, 'listing');
  function remove(l) {
    if (!confirm(`Hapus listing ${l.ota} (${sold(l)}) dari daftar? Kalau hanya berhenti tayang, pakai Nonaktifkan.`)) return;
    ed.send('DELETE', `${path}/${l.id}`, { version: l.version }, 'Listing dihapus.', 'listing');
  }
</script>

{#snippet wrong(key)}{#if ed.errors[key]}<small class="wrong">{ed.errors[key]}</small>{/if}{/snippet}

<div class="top">
  <div><h2>Listing OTA</h2><p class="soft">Tempat property ini tayang. Satu OTA boleh punya beberapa listing.</p></div>
  {#if !editing}<button type="button" class="edge" onclick={() => ed.open('listing', { id: 0, version: 0, ota: '', url: '', roomId: null, active: true, payOwner: false })}>Tambah listing</button>{/if}
</div>
{#if editing}
  <form class="vf box" novalidate onsubmit={save}>
    <div class="grid cols">
      <label class="field"><span>Nama OTA</span>
        <select bind:value={ed.form.ota} aria-invalid={ed.errors.ota ? 'true' : undefined}>
          <option value="">Pilih OTA</option>
          {#each otas.filter((o) => o.active || o.name === saved) as o (o.name)}<option value={o.name}>{o.active ? o.name : `${o.name} (Nonaktif)`}</option>{/each}
        </select>{@render wrong('ota')}</label>
      <label class="field"><span>Yang dijual</span>
        <select bind:value={ed.form.roomId}>
          <option value={null}>Utuh</option>
          {#each bedrooms as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
        </select></label>
      <label class="field"><span>Cair ke</span>
        <select bind:value={ed.form.payOwner}><option value={false}>Manajemen</option><option value={true}>Pemilik</option></select></label>
      <label class="field"><span>Link listing</span><input bind:value={ed.form.url} type="url" autocomplete="off" placeholder="https://…" aria-invalid={ed.errors.url ? 'true' : undefined} />{@render wrong('url')}</label>
    </div>
    {#if ed.form.payOwner}<p class="hint">Uangnya tidak masuk dompet, tapi dihitung sebagai tagihan ke pemilik sejak tamu check-in.</p>{/if}
    {#if ed.form.id && ed.form.payOwner !== list.find((l) => l.id === ed.form.id)?.payOwner}<p class="hint">Hanya berlaku untuk booking berikutnya. Booking yang sudah tercatat diubah satu per satu di tab Booking.</p>{/if}
    <SaveBar label="Simpan listing" saving={ed.saving} changed={ed.changed} failure={ed.failure} stale={ed.stale} onReload={ed.reload} onCancel={ed.close} />
  </form>
{:else if ed.key === 'listing' && ed.failure}
  <p class="warn fail" role="alert">{ed.failure} {#if ed.stale}<button type="button" class="reload" onclick={ed.reload}>Muat data terbaru</button>{/if}</p>
{/if}

{#each list as l (l.id)}
  <div class={['item', !l.active && 'off']}>
    <div class="mark"><OtaLogo ota={l.ota} /></div>
    <div class="what"><b>{l.ota}</b><span class="tag plain">{sold(l)}</span><span class={['tag', !l.active && 'plain']}>{l.active ? 'Aktif' : 'Nonaktif'}</span>{#if l.payOwner}<span class="tag plain">Cair ke pemilik</span>{/if}
      <p><a class="url" href={l.url} target="_blank" rel="noopener noreferrer">URL ke landing page property</a></p></div>
    <div class="do">
      <button type="button" class="edge" disabled={busy} onclick={() => toggle(l)}>{l.active ? 'Nonaktifkan' : 'Aktifkan'}</button>
      <button type="button" class="edge" disabled={busy} onclick={() => ed.open('listing', { ...l })}>Ubah</button>
      <button type="button" class="edge" disabled={busy} onclick={() => remove(l)}>Hapus</button>
    </div>
  </div>
{:else}
  <p class="soft">Belum ada listing.</p>
{/each}

<style>
  .top .soft { margin-top: 4px; }
  .cols { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) minmax(0, 1fr) minmax(0, 2fr); }
  .fail { margin-bottom: 12px; font-size: 14px; }
  .reload { color: #ebcd88; text-decoration: underline; }
  .url { font-size: 13px; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .mark:empty { display: none; }
  .off .mark { opacity: 0.55; }
  .off b { color: #b5b0a4; }
  @media (max-width: 900px) { .cols { grid-template-columns: 1fr; } }
</style>
