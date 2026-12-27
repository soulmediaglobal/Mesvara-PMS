<!-- Centang fasilitas dan barang satu property di tahap 1. Pilihannya dari Konfigurasi, dan rinciannya dicatat di tab Ruangan dan Fasilitas. -->
<script>
  // choices: semua pilihan dari /api/pilihan. saved: property yang tersimpan, supaya yang sudah nonaktif tetap tampil di sana.
  // ids: nomor yang dicentang, selalu urut. old: catatan lama yang tidak ada di daftar, hanya bisa dilepas.
  let { choices, saved, ids = $bindable(), old = $bindable() } = $props();

  let shown = $derived(choices.filter((c) => c.active || saved?.facilityIds.includes(c.id)));
  let groups = $derived([['fasilitas', 'Fasilitas'], ['barang', 'Barang']].map(([kind, label]) => ({ label, list: shown.filter((c) => c.kind === kind) })).filter((g) => g.list.length));
  // Urutan aslinya dipertahankan, supaya melepas lalu mencentang lagi tidak dianggap perubahan.
  let notes = $derived(saved?.facilities ?? []);

  const toggle = (id, on) => (ids = on ? [...ids, id].sort((a, b) => a - b) : ids.filter((x) => x !== id));
  const toggleOld = (name, on) => (old = notes.filter((x) => (x === name ? on : old.includes(x))));
</script>

{#snippet chip(label, checked, onChange)}
  <label class="chip"><input type="checkbox" {checked} onchange={(e) => onChange(e.currentTarget.checked)} />{label}</label>
{/snippet}

{#each groups as g (g.label)}
  <p class="label">{g.label}<em>&nbsp;(opsional)</em></p>
  <div class="chips" role="group" aria-label={g.label}>{#each g.list as c (c.id)}{@render chip(c.active ? c.name : `${c.name} (Nonaktif)`, ids.includes(c.id), (on) => toggle(c.id, on))}{/each}</div>
{/each}
{#if notes.length}
  <p class="label">Tercatat sebelumnya</p>
  <div class="chips" role="group" aria-label="Tercatat sebelumnya">{#each notes as name (name)}{@render chip(name, old.includes(name), (on) => toggleOld(name, on))}{/each}</div>
  <p class="soft">Tidak ada lagi di daftar Konfigurasi. Kalau dilepas dan disimpan, tidak bisa dicentang lagi.</p>
{/if}

<style>
  .label { margin: 18px 0 9px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .label em { font-weight: 400; font-style: normal; color: #aaa599; }
  /* Sama dengan ChipPicker.svelte. */
  .chips { display: flex; flex-wrap: wrap; gap: 10px; }
  .chip { display: flex; align-items: center; gap: 9px; min-height: 42px; padding: 0 14px; font-size: 15px; background: #0c1110; border: 1px solid #766b4c; border-radius: 8px; cursor: pointer; overflow-wrap: anywhere; }
  .chip:has(:checked) { color: #ebcd88; background: rgb(216 174 82 / 0.14); border-color: #d8ae52; }
  .chip input { width: 17px; height: 17px; margin: 0; accent-color: #d8ae52; }
  .soft { margin-top: 8px; font-size: 13px; color: #b5b0a4; }
</style>
