<!-- Daftar fasilitas property. room: hanya yang ada di ruangan itu. Kosong berarti semua, dikelompokkan per lokasi. -->
<script>
  import { Editor } from './editor.svelte.js';
  import SaveBar from './SaveBar.svelte';
  import { activeChoices, page, readNumber, thousands } from './shared.js';

  let { property, room, rooms, onSaved, onReload } = $props();

  const ANYWHERE = 'Bisa dipakai di mana saja';

  const ed = new Editor((latest, message) => onSaved(latest, message), () => onReload());
  $effect(() => {
    page.unsaved = ed.changed;
    return () => (page.unsaved = false);
  });

  let path = $derived(`/api/property/${property.id}/fasilitas`);
  let busy = $derived(ed.saving || !!ed.form);
  let groups = $derived(
    (room ? [room] : [...rooms, null])
      .map((r) => ({ id: r?.id ?? null, name: r?.name ?? ANYWHERE, items: property.items.filter((i) => i.roomId === (r?.id ?? null)) }))
      .filter((g) => g.items.length),
  );
  let editing = $derived(ed.form?.id ? property.items.find((i) => i.id === ed.form.id) : null); // barang lama tanpa pilihan tetap memakai namanya
  // Hanya jenis Barang. Yang tersimpan di baris ini tetap ada walau sudah nonaktif atau dipindah jadi Fasilitas.
  let choices = $derived(activeChoices(property.itemChoices.filter((c) => c.kind === 'barang' || c.id === editing?.optionId), editing?.optionId));
  const start = (item = { id: 0, version: 0, optionId: null, name: '', brand: '', qty: 1, roomId: room?.id ?? null }) => ed.open('fasilitas', item);

  function save(event) {
    event.preventDefault();
    const { id } = ed.form;
    ed.send(id ? 'PUT' : 'POST', id ? `${path}/${id}` : path, { ...ed.form, qty: ed.form.qty ?? 0 }, 'Fasilitas tersimpan.');
  }
  function remove(item) {
    if (!confirm(`Hapus ${item.name}${item.brand ? ` ${item.brand}` : ''} dari daftar fasilitas?`)) return;
    ed.send('DELETE', `${path}/${item.id}`, { version: item.version }, 'Fasilitas dihapus.', 'fasilitas');
  }
</script>

{#snippet wrong(key)}{#if ed.errors[key]}<small class="wrong">{ed.errors[key]}</small>{/if}{/snippet}

<div class="top">
  <div><h2>{room ? `Fasilitas di ${room.name}` : 'Fasilitas'}</h2>{#if !room}<p class="soft">Peralatan yang perlu dirawat atau mahal diganti. Lokasinya boleh di ruangan tertentu atau bebas.</p>{/if}</div>
  {#if !ed.form}<button type="button" class="edge" onclick={() => start()}>Tambah fasilitas</button>{/if}
</div>
{#if ed.form}
  <form class="vf box" novalidate onsubmit={save}>
    <div class="grid cols">
      <label class="field"><span>Fasilitas</span>
        <select bind:value={ed.form.optionId} aria-invalid={ed.errors.optionId ? 'true' : undefined}>
          <option value={null}>{editing?.optionId === null ? editing.name : 'Pilih fasilitas'}</option>
          {#each choices as c (c.id)}<option value={c.id}>{c.label}</option>{/each}
        </select>
        <small class="soft">Belum ada di daftar? Tambahkan di Konfigurasi, Pengaturan Property.</small>{@render wrong('optionId')}</label>
      <label class="field"><span>Merek<em>&nbsp;(opsional)</em></span><input bind:value={ed.form.brand} maxlength="120" autocomplete="off" aria-invalid={ed.errors.brand ? 'true' : undefined} />{@render wrong('brand')}</label>
      <label class="field"><span>Jumlah</span><input value={ed.form.qty ? thousands.format(ed.form.qty) : ''} inputmode="numeric" autocomplete="off" aria-invalid={ed.errors.qty ? 'true' : undefined} oninput={(e) => (ed.form.qty = readNumber(e.currentTarget))} />{@render wrong('qty')}</label>
      <label class="field"><span>Lokasi</span>
        <select bind:value={ed.form.roomId}>
          <option value={null}>{ANYWHERE}</option>
          {#each rooms as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
        </select></label>
    </div>
    <SaveBar label="Simpan fasilitas" saving={ed.saving} changed={ed.changed} failure={ed.failure} stale={ed.stale} onReload={ed.reload} onCancel={ed.close} />
  </form>
{:else if ed.failure}
  <p class="warn fail" role="alert">{ed.failure} {#if ed.stale}<button type="button" class="reload" onclick={ed.reload}>Muat data terbaru</button>{/if}</p>
{/if}

{#each groups as g (g.id)}
  {#if !room}<h3>{g.name}</h3>{/if}
  {#each g.items as item (item.id)}
    <div class="item">
      <div class="what"><b>{item.name}</b>{#if item.qty > 1}<span class="tag plain">{thousands.format(item.qty)} buah</span>{/if}{#if item.brand}<p class="soft">{item.brand}</p>{/if}</div>
      <div class="do">
        <button type="button" class="edge" disabled={busy} aria-label="Ubah {item.name}" onclick={() => start(item)}>Ubah</button>
        <button type="button" class="edge" disabled={busy} aria-label="Hapus {item.name}" onclick={() => remove(item)}>Hapus</button>
      </div>
    </div>
  {/each}
{:else}
  <p class="soft">Belum ada fasilitas{room ? ' di ruangan ini' : ''}.</p>
{/each}

<style>
  .top .soft { margin-top: 4px; }
  h3 { margin-top: 22px; color: #ebcd88; }
  .item { padding: 8px 0; }
  .cols { grid-template-columns: minmax(0, 1.2fr) minmax(0, 1.2fr) 100px minmax(0, 1.4fr); }
  .fail { margin-bottom: 12px; font-size: 14px; }
  .reload { color: #ebcd88; text-decoration: underline; }
  @media (max-width: 900px) { .cols { grid-template-columns: 1fr; } }
</style>
