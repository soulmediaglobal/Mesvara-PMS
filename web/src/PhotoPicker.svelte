<script>
  import { shrink } from './photo.js';
  import { problem } from './shared.js';

  // photos: nomor foto yang sudah terunggah. onChange dipanggil dengan daftar baru.
  // pdf: boleh PDF juga. names: nama file untuk nomor yang berisi PDF, onNamed dipanggil saat PDF baru terunggah.
  // below: isian di bawah tiap foto.
  // to dan from: alamat unggah dan alamat buka, untuk file yang bukan milik property.
  let { villaId, to = `/api/villa/${villaId}`, from = '/api/foto', photos, max = Infinity, label, text, busy = $bindable(false), failure = $bindable(''), compact = false, disabled = false, pdf = false, names = {}, below, onNamed, onChange } = $props();

  let progress = $state('');

  async function upload(event) {
    const input = event.currentTarget;
    const picked = input.files.length;
    const files = [...input.files].slice(0, max - photos.length);
    input.value = '';
    if (!files.length || busy) return;
    const left = max > 1 ? picked - files.length : 0;
    busy = true;
    failure = '';
    const unreadable = [];
    const large = [];
    for (const [i, file] of files.entries()) {
      progress = files.length > 1 ? `Mengunggah ${i + 1} dari ${files.length}…` : 'Mengunggah…';
      const isPdf = pdf && (file.type === 'application/pdf' || /\.pdf$/i.test(file.name));
      if (isPdf && file.size > 20 * 1024 * 1024) {
        large.push(file.name);
        continue;
      }
      let blob = file;
      try {
        if (!isPdf) blob = await shrink(file);
      } catch {
        unreadable.push(file.name);
        continue;
      }
      try {
        const res = await fetch(`${to}/${isPdf ? 'pdf' : 'foto'}`, { method: 'POST', body: blob,
          headers: isPdf ? { 'Content-Type': 'application/pdf', 'X-Nama-File': encodeURIComponent(file.name.toWellFormed()) } : { 'Content-Type': 'image/jpeg' } });
        if (isPdf && res.status === 422) {
          unreadable.push(file.name);
          continue;
        }
        if (!res.ok) throw res.status;
        const { id } = await res.json();
        if (isPdf) onNamed(id, file.name);
        onChange([...photos, id]);
      } catch (status) {
        failure = `${file.name} belum terunggah. ${problem(typeof status === 'number' ? status : 0)}`;
        break;
      }
    }
    busy = false;
    progress = '';
    if (unreadable.length) failure = `${unreadable.join(', ')} tidak bisa dibaca. Pakai ${pdf ? 'PDF atau ' : ''}foto JPG, PNG, atau WebP. ${failure}`;
    if (large.length) failure = `${large.join(', ')} lebih dari 20 MB. ${failure}`;
    if (left > 0) failure = `${left} foto tidak dimasukkan, maksimal ${max} foto. ${failure}`;
  }
</script>

{#snippet thumb(photo, n)}
    <span class="thumb">
      <a href="{from}/{photo}" target="_blank" rel="noopener">
        {#if names[photo]}<span class="pdf"><b>PDF</b><span>{names[photo]}</span></span>
        {:else}<img src="{from}/{photo}" alt="{label} {n + 1}" loading="lazy" />{/if}
      </a>
      <button type="button" aria-label="Hapus {label} {n + 1}" onclick={() => onChange(photos.filter((p) => p !== photo))}>
        <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="m3 3 8 8M11 3l-8 8" /></svg>
      </button>
    </span>
{/snippet}

<div class={['photos', compact && 'compact']}>
  {#each photos as photo, n (photo)}
    {#if below}<div class="item">{@render thumb(photo, n)}{@render below(photo, n)}</div>{:else}{@render thumb(photo, n)}{/if}
  {/each}
  {#if photos.length < max}
    <label class={['drop', busy && 'busy', disabled && 'off']}>
      <input type="file" accept={pdf ? 'image/*,application/pdf' : 'image/*'} multiple={max > 1} disabled={busy || disabled} aria-label="Tambah {label}" onchange={upload} />
      <span role="status">{compact && busy ? 'Mengunggah…' : disabled ? '-' : progress || text}</span>
    </label>
  {/if}
</div>
{#if failure && !compact}<small class="wrong" role="alert">{failure}</small>{/if}

<style>
  .photos { display: flex; flex-wrap: wrap; gap: 10px; }
  .thumb { display: block; position: relative; width: 116px; height: 88px; }
  .thumb a { display: block; height: 100%; border-radius: 8px; overflow: hidden; background: #0c1110; }
  .thumb img { width: 100%; height: 100%; object-fit: cover; }
  .pdf { display: grid; align-content: center; gap: 5px; height: 100%; padding: 8px 10px; }
  .pdf b { font-size: 15px; color: #ebcd88; }
  .pdf span { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; font-size: 12px; line-height: 1.35; color: #d4cfc3; overflow: hidden; overflow-wrap: anywhere; }
  .item { display: grid; align-content: start; gap: 10px; width: 220px; }
  .item .thumb { width: 100%; height: 150px; }
  .thumb button { position: absolute; top: 5px; right: 5px; display: grid; place-items: center; width: 28px; height: 28px; color: #f6f0e5; background: rgb(12 16 17 / 0.82); border-radius: 50%; }
  .thumb button:hover { color: #ffb499; }
  .drop { position: relative; display: grid; place-items: center; min-width: 116px; height: 88px; padding: 0 12px; font-size: 14px; font-weight: 600; text-align: center; color: #ebcd88; border: 1px dashed #766b4c; border-radius: 8px; cursor: pointer; }
  .drop:not(.off):hover { background: rgb(216 174 82 / 0.08); }
  .drop.busy { color: #bdb8ab; cursor: progress; }
  .drop input { position: absolute; inset: 0; width: 100%; opacity: 0; cursor: inherit; }
  .drop input::file-selector-button { cursor: inherit; }
  .drop.off { color: #8d8a82; background: #202423; border-color: transparent; cursor: not-allowed; }
  .compact :is(.thumb, .drop) { width: 76px; min-width: 76px; height: 46px; padding: 0 4px; font-size: 13px; line-height: 1.25; }
  .compact .thumb { padding: 0; }
  .compact .thumb button { top: -7px; right: -7px; width: 24px; height: 24px; background: #2a2f2d; }
  .drop:focus-within { outline: 2px solid #ebcd88; outline-offset: 2px; }
  .wrong { display: block; margin-top: 8px; }
</style>
