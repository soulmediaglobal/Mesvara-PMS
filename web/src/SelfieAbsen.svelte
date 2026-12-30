<!-- Satu selfie absen dibuka besar, dengan lokasinya. -->
<script>
  import './config.css';
  import { map, meters, photo } from './absen.svelte.js';

  let { name, mark, kind, onClose } = $props();
</script>

<!-- Klik di area gelap mengenai dialog-nya sendiri, bukan isinya. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog class="cfg" aria-label="Selfie absen" {@attach (el) => el.showModal()} onclose={onClose} onclick={(e) => { if (e.target === e.currentTarget) e.currentTarget.close(); }}>
  <div class="shot">
    <img src={photo(mark)} alt="Selfie absen {kind} {name}" />
    <h2>{name}</h2>
    <p>Absen {kind} jam {mark.original || mark.clock}{mark.original ? `, dikoreksi jadi ${mark.clock}` : ''}</p>
    {#if mark.place}<p class={mark.outside ? 'warn' : 'soft'}>{meters(mark.distance)} dari titik {mark.place}</p>{/if}
    <p class="soft">Lokasi bisa meleset {meters(mark.accuracy)}, <a href={map(mark.lat, mark.lng)} target="_blank" rel="noopener noreferrer">lihat di Google Maps</a></p>
    <button type="button" class="edge" onclick={(e) => e.currentTarget.closest('dialog').close()}>Tutup</button>
  </div>
</dialog>

<style>
  dialog { width: min(420px, calc(100vw - 32px)); max-width: none; max-height: calc(100dvh - 24px); margin: auto; padding: 18px; color: #f6f0e5; background: #11181a; border: 1px solid #6b5a2b; border-radius: 14px; }
  dialog::backdrop { background: rgb(0 0 0 / 0.72); }
  .shot { display: grid; gap: 6px; font-size: 14px; }
  img { width: 100%; margin-bottom: 8px; border-radius: 10px; }
  a { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .edge { margin-top: 10px; }
</style>
