<!-- Tab Ruangan dan Fasilitas: galeri ruangan, foto, dan daftar fasilitas. -->
<script>
  import ItemList from './ItemList.svelte';
  import RoomForm from './RoomForm.svelte';
  import { edits } from './access.svelte.js';
  import { page, roomKind, roomLack } from './shared.js';

  // gallery: alamat galeri. sub: '' untuk galeri, 'baru' untuk ruangan baru, atau alamat ruangan.
  let { property, sub, home, gallery, open, go, tidy, onSaved, onReload, onStart } = $props();

  let editing = $state(false);
  let shownPhoto = $state(0);
  $effect(() => {
    sub;
    editing = false;
    shownPhoto = 0;
  });

  const src = (photo) => `/api/foto/${photo}`;

  // Urut sesuai kategori, supaya ruangan sejenis berdekatan.
  let rooms = $derived([...property.roomList].sort((a, b) => a.kindId - b.kindId || a.id - b.id));
  const itemCount = (r) => property.items.filter((i) => i.roomId === r.id).reduce((n, i) => n + i.qty, 0);
  let room = $derived(rooms.find((r) => r.slug === sub) ?? rooms.find((r) => String(r.id) === sub));
  // Link lama memakai nomor ruangan.
  $effect(() => {
    if (room && room.slug !== sub) tidy(`${home}/ruangan/${room.slug}`);
  });
  let big = $derived(room && (room.photos[shownPhoto] ?? room.photos[0]));

  function saved(data, message) {
    page.unsaved = false;
    const slug = data.property.roomList.find((r) => r.id === data.savedRoom)?.slug;
    if (slug && slug === sub) {
      editing = false;
      shownPhoto = 0;
      onSaved(data.property, message);
    } else {
      onSaved(data.property, message, slug ? `${home}/ruangan/${slug}` : gallery);
    }
  }
</script>

{#snippet arrow()}<svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true"><path d="M14 8H2M7 3 2 8l5 5" /></svg>{/snippet}

{#if sub && sub !== 'baru' && !room}
  <p class="notice">Ruangan ini tidak ditemukan. <a href={gallery} onclick={(e) => open(e, gallery)}>Lihat semua ruangan</a></p>
{:else if (sub === 'baru' || editing) && edits('ruangan')}
  {#key sub}
    <RoomForm {property} {room} onSaved={saved} onReload={() => { editing = false; onReload(); }}
      onCancel={() => { if (room) editing = false; else go(gallery); }} />
  {/key}
{:else if room}
  <section>
      <div class="title"><a class="back" href={gallery} onclick={(e) => open(e, gallery)}>{@render arrow()}Kembali ke ruangan</a><h2>{room.name}</h2><span class="soft">{roomKind(room)}</span>
        <button type="button" class="gold" onclick={() => { onStart(); editing = true; }}>Ubah ruangan dan foto</button></div>
      <div class={['pics', room.photos.length < 2 && 'single']}>
        {#if big}<a class="big" href={src(big)} target="_blank" rel="noopener"><img src={src(big)} alt="Foto {room.name}" /></a>
        {:else}<p class="big none">Belum ada foto ruangan</p>{/if}
        {#if room.photos.length > 1}
          <div class="thumbs">
            {#each room.photos as photo, n (photo)}
              <button type="button" aria-label="Lihat foto {n + 1}" aria-pressed={photo === big} onclick={() => (shownPhoto = n)}><img src={src(photo)} alt="" loading="lazy" /></button>
            {/each}
          </div>
        {/if}
      </div>
  </section>
  <section class="part">{#key room.id}<ItemList {property} {room} {rooms} {onSaved} {onReload} />{/key}</section>
{:else}
  <section>
    <div class="top"><h2>Ruangan</h2><a class="edge" data-edit href="{home}/ruangan/baru" onclick={(e) => open(e, `${home}/ruangan/baru`)}>Tambah ruangan</a></div>
    {#if rooms.length}
      <div class="rooms">
        {#each rooms as r (r.id)}
          <article>
            {#if r.photos.length}<img src={src(r.photos[0])} alt="" loading="lazy" />
            {:else}<svg width="44" height="38" viewBox="0 0 44 38" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><rect x="1" y="1" width="42" height="36" rx="5" /><circle cx="13" cy="12" r="3.5" /><path d="m2 32 12-11 7 6 9-11 13 14" /></svg>{/if}
            <div>
              <div class="who"><p class="kind">{roomKind(r)}</p><h3>{r.name}</h3><p class={roomLack(r) && 'warn'}>{roomLack(r) || (itemCount(r) ? `${itemCount(r)} fasilitas` : 'Belum ada fasilitas')}</p></div>
              <a class="edge" href="{home}/ruangan/{r.slug}" aria-label="Lihat ruangan {r.name}" onclick={(e) => open(e, `${home}/ruangan/${r.slug}`)}>Lihat ruangan</a>
            </div>
          </article>
        {/each}
      </div>
    {:else}
      <p class="notice">Belum ada ruangan.</p>
    {/if}
  </section>
  <section class="part"><ItemList {property} {rooms} {onSaved} {onReload} /></section>
{/if}

<style>
  .title { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 20px; margin-bottom: 12px; }
  .title h2 { font-size: 24px; }
  .rooms { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 14px; }
  article { position: relative; height: 190px; overflow: hidden; color: #8d9391; background: #11181a; border: 1px solid #3b4240; border-radius: 12px; }
  article > img { width: 100%; height: 100%; object-fit: cover; }
  article > svg { position: absolute; top: 46%; left: 50%; margin-left: -22px; }
  /* Tulisan di kiri atas, tombol di kanan bawah. Gelapnya hanya di belakang tulisan. */
  article > div { position: absolute; inset: 0; display: flex; flex-direction: column; justify-content: space-between; padding: 12px 14px 14px; color: #f6f0e5; background: linear-gradient(rgb(6 9 10 / 0.88), rgb(6 9 10 / 0.7) 32%, transparent 62%); }
  article .edge { align-self: flex-end; background: rgb(11 16 17 / 0.85); }
  .who :is(h3, p) { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .who h3 { font-size: 15px; line-height: 1.4; }
  .who p { font-size: 13px; line-height: 1.4; }
  .who .kind { color: #ebcd88; }
  .who p:not(.warn, .kind) { color: #d4cfc3; }
  .part { margin-top: 34px; padding-top: 28px; border-top: 1px solid #3b4240; }
  .title .gold { margin-left: auto; }
  .pics { display: grid; grid-template-columns: minmax(0, 3fr) minmax(0, 1fr); gap: 14px; }
  .pics.single { grid-template-columns: 1fr; }
  .big { display: grid; place-items: center; height: 330px; overflow: hidden; color: #b5b0a4; background: #11181a; border: 1px solid #3b4240; border-radius: 12px; }
  .big img { width: 100%; height: 330px; object-fit: cover; }
  .thumbs { display: grid; align-content: start; gap: 12px; max-height: 330px; padding: 2px; overflow-y: auto; }
  .thumbs button { height: 74px; overflow: hidden; border: 2px solid transparent; border-radius: 10px; }
  .thumbs button[aria-pressed='true'] { border-color: #ebcd88; }
  .thumbs img { width: 100%; height: 100%; object-fit: cover; }

  @media (max-width: 900px) {
    .pics { grid-template-columns: 1fr; }
    .big, .big img { height: 240px; }
    .thumbs { grid-template-columns: repeat(auto-fill, minmax(96px, 1fr)); max-height: none; }
  }
</style>
