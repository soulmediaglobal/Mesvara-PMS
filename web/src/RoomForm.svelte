<!-- Form satu ruangan: kategori, nama, dan foto. Disimpan per ruangan. -->
<script>
  import { untrack } from 'svelte';
  import PhotoPicker from './PhotoPicker.svelte';
  import PickOrType from './PickOrType.svelte';
  import { activeChoices, api, page, problem } from './shared.js';

  // room kosong berarti ruangan baru.
  let { property, room, onSaved, onCancel, onReload } = $props();

  const AREAS = ['Kolam Renang', 'Fitness', 'Dapur'];
  const EXAMPLES = { 'Kamar Tidur': 'Kamar Utama', 'Ruang Tamu': 'Ruang Tamu Depan', 'Kamar Mandi': 'Kamar Mandi Utama', 'Ruang Makan': 'Ruang Makan Lantai 1',
    'Luar Ruangan': 'Tampak Depan', 'Ruang Hiburan': 'Ruang Karaoke', 'Area Lain': 'Kolam Utama' };

  let form = $state(untrack(() => ({
    name: room?.name ?? '',
    kindId: room?.kindId ?? null,
    subkind: room?.subkind ?? '',
    photos: room ? [...room.photos] : [],
  })));

  let kind = $derived(property.roomKinds.find((k) => k.id === form.kindId)?.name ?? '');
  const content = () => JSON.stringify(form);
  const before = untrack(content);
  let changed = $derived(content() !== before);
  let uploading = $state(false);
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});

  $effect(() => {
    page.unsaved = changed || uploading;
    return () => (page.unsaved = false);
  });

  let visitRooms = $derived(property.visitRooms.map((r) => ({ ...r, photos: r.photos.filter((p) => !form.photos.includes(p)) })).filter((r) => r.photos.length));

  async function send(method, body) {
    saving = true;
    failure = '';
    stale = false;
    errors = {};
    const { status, data } = await api(method, `/api/property/${property.id}/ruangan${room ? `/${room.id}` : ''}`, body);
    saving = false;
    if (status === 200) return data;
    if (status === 422) {
      errors = data.fields;
      failure = data.fields.form ?? data.fields.photos ?? data.fields.kind ?? 'Belum tersimpan. Periksa isian yang ditandai.';
    } else if (status === 409 || status === 404) {
      failure = 'Ruangan ini sudah diubah atau dihapus dari tempat lain.';
      stale = true;
    } else failure = problem(status);
  }

  async function save(event) {
    event.preventDefault();
    if (saving || uploading) return;
    const data = await send(room ? 'PUT' : 'POST', {
      name: form.name, kindId: form.kindId, subkind: form.subkind, version: room?.version ?? 0, photos: form.photos,
    });
    if (data) onSaved(data, 'Ruangan tersimpan.');
  }

  async function remove() {
    if (!confirm(`Hapus ${room.name}? Foto di ruangan ini ikut terhapus. Fasilitasnya tetap ada, pindah ke "Bisa dipakai di mana saja".`)) return;
    const data = await send('DELETE', { version: room.version });
    if (data) onSaved(data, `${room.name} sudah dihapus.`);
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}

<form class="vf" onsubmit={save} novalidate>
  <h2>{room ? `Ubah ${room.name}` : 'Ruangan baru'}</h2>

  <fieldset>
    <legend>Data ruangan</legend>
    <div class="grid pair">
      <label class="field">
        <span>Kategori</span>
        <select bind:value={form.kindId} aria-invalid={errors.kind ? 'true' : undefined}>
          <option value={null} disabled>Pilih kategori</option>
          {#each activeChoices(property.roomKinds, room?.kindId) as k (k.id)}<option value={k.id}>{k.label}</option>{/each}
        </select>
        {@render wrong('kind')}
      </label>
      {#if kind === 'Area Lain'}
        <PickOrType label="Subkategori" choices={AREAS} value={form.subkind} empty="Pilih subkategori" otherLabel="Nama subkategori lain" error={errors.subkind} onChange={(value) => (form.subkind = value)} />
      {/if}
      <label class="field">
        <span>Nama ruangan</span>
        <input bind:value={form.name} maxlength="80" autocomplete="off" disabled={!kind} placeholder={kind ? `Misalnya ${EXAMPLES[kind] ?? kind}` : 'Pilih kategori dulu'} aria-invalid={errors.name ? 'true' : undefined} />
        {@render wrong('name')}
      </label>
    </div>
  </fieldset>

  <fieldset>
    <legend>Foto</legend>
    <PhotoPicker villaId={property.villaId} photos={form.photos} max={50} bind:busy={uploading} label="foto {form.name || 'ruangan'}" text="Unggah foto" onChange={(list) => (form.photos = list)}>
      {#snippet below(photo, n)}
        {#if n === 0}<p class="cover">Sampul</p>
        {:else}<button type="button" class="small" onclick={() => (form.photos = [photo, ...form.photos.filter((p) => p !== photo)])}>Jadikan sampul</button>{/if}
      {/snippet}
    </PhotoPicker>
    {@render wrong('photos')}
    {#if visitRooms.length}
      <details>
        <summary>Ambil dari foto visit</summary>
        {#each visitRooms as r}
          <h3>{r.name || 'Tanpa nama'}</h3>
          <div class="visit">
            {#each r.photos as photo (photo)}
              <div><img src="/api/foto/{photo}" alt="Foto visit {r.name}" loading="lazy" /><button type="button" class="small" disabled={form.photos.length >= 50} onclick={() => form.photos.push(photo)}>Pakai foto</button></div>
            {/each}
          </div>
        {/each}
      </details>
    {/if}
  </fieldset>

  <div class="actions">
    <div class="note">
      {#if failure}<p class="wrong" role="alert">{failure} {#if stale}<button type="button" class="link" onclick={onReload}>Muat data terbaru</button>{/if}</p>{/if}
      {#if uploading}<p>Tunggu sampai foto selesai diunggah.</p>{/if}
    </div>
    {#if room}<button type="button" class="link remove" disabled={saving || uploading} onclick={remove}>Hapus ruangan</button>{/if}
    <button type="button" class="secondary" disabled={saving || uploading} onclick={onCancel}>Batal</button>
    <button class="primary" disabled={saving || uploading || !changed}>Simpan ruangan</button>
  </div>
</form>

<style>
  form { max-width: 920px; }
  form > h2 { font-family: 'Mesvara Serif', Georgia, serif; font-size: 21px; font-weight: 400; overflow-wrap: anywhere; }
  .cover { display: grid; place-items: center; min-height: 40px; font-size: 14px; font-weight: 600; color: #ebcd88; }
  details { margin-top: 20px; }
  summary { width: fit-content; padding: 8px 0; font-size: 15px; font-weight: 600; color: #ebcd88; cursor: pointer; }
  h3 { margin: 14px 0 10px; font-size: 14px; font-weight: 600; }
  .visit { display: flex; flex-wrap: wrap; gap: 12px; }
  .visit div { display: grid; gap: 8px; width: 150px; }
  .visit img { width: 100%; height: 104px; object-fit: cover; border-radius: 8px; }
  .remove { min-height: 44px; color: #ffb499; }
</style>
