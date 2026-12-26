<!-- Tombol Batal dan Simpan untuk form di Management Property, dengan pesan kalau gagal. -->
<script>
  let { label, saving, changed = true, busy = false, failure, stale = false, onReload, onCancel, children } = $props();
</script>

<div class="actions">
  <div class="note">
    {#if failure}<p class="wrong" role="alert">{failure} {#if stale}<button type="button" class="link" onclick={onReload}>Muat data terbaru</button>{/if}</p>{/if}
    {#if busy}<p>Tunggu sampai file selesai diunggah.</p>{/if}
  </div>
  {@render children?.()}
  <button type="button" class="secondary" disabled={saving || busy} onclick={onCancel}>Batal</button>
  <button class="primary" disabled={saving || busy || !changed}>{label}</button>
</div>
