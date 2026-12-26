<script>
  import { STAGES, minute, today } from './shared.js';

  // Tombol Simpan dan Lanjut untuk satu tahap, dengan alasan kalau belum bisa lanjut.
  // saveButton: false kalau isinya disimpan satu per satu, bukan sekaligus.
  // touched: tahap ini pernah disimpan. missing: yang masih kurang. wrong: isian yang salah.
  let { number, villa, changed, saving, uploading, message, failure, stale, missing, wrong = '', touched, saveButton = true, onReload, onAdvance } = $props();

  let open = $derived(villa.stage === number);
  let running = $derived(villa.form.running);
  let on = $derived(running ? '' : today()); // tanggal selesai tahap, dikirim lewat onAdvance. Property yang sudah berjalan boleh kosong
  let late = $derived(on > today());
  let blocked = $derived(!!wrong || late || missing.length > 0);
</script>

<div class="actions">
  <div class="note">
    {#if failure}
      <p class="wrong" role="alert">{failure} {#if stale}<button type="button" class="link" onclick={onReload}>Muat data terbaru</button>{/if}</p>
    {:else if message && !changed}
      <p class="ok" role="status">{message}</p>
    {:else if touched && !changed}
      <p>Terakhir disimpan {minute(villa.updatedAt)} oleh {villa.updatedBy}.</p>
    {/if}
    {#if uploading}<p>Tunggu sampai file selesai diunggah.</p>{/if}
    {#if open && blocked}
      <div id="kurang-{number}">
        {#if wrong}<p class="wrong">{wrong}</p>{/if}
        {#if late}<p class="wrong">Tanggal selesai tahap tidak boleh setelah hari ini.</p>{/if}
        {#if missing.length}<p>Sebelum lanjut, lengkapi: {missing.join(', ')}.</p>{/if}
      </div>
    {/if}
  </div>
  {#if saveButton}<button class="secondary" disabled={saving || uploading || !changed}>Simpan</button>{/if}
  {#if open}
    <label class="field when"><span>Tanggal selesai tahap{#if running}<em>&nbsp;(opsional)</em>{/if}</span><input type="date" bind:value={on} max={today()} aria-invalid={late ? 'true' : undefined} /></label>
    <button type="button" class="primary" disabled={saving || uploading || blocked} aria-describedby={blocked ? `kurang-${number}` : undefined}
      onclick={() => onAdvance(on)}>Lanjut ke {STAGES[number].label}</button>
  {/if}
</div>
