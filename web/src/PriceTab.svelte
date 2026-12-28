<!-- Tab Pengaturan Harga Sewa. Base price jadi pembanding harga per OTA, dan pilihan harga saat mencatat booking. -->
<script>
  import PriceListings from './PriceListings.svelte';
  import PriceLog from './PriceLog.svelte';
  import SaveBar from './SaveBar.svelte';
  import { edits } from './access.svelte.js';
  import { PRICES, RENT_MODES, api, explain, page, priceRows, readNumber, rupiah, thousands } from './shared.js';

  let { property, cover, home, open, onSaved, onReload } = $props();

  let form = $state(null); // harga per baris selama mengubah
  let before = '';
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let changed = $derived(!!form && JSON.stringify(form) !== before);
  let rows = $derived(priceRows(property));
  let otaEditing = $state(false);
  let otaChanged = $state(false);

  $effect(() => {
    page.unsaved = changed || otaChanged;
    return () => (page.unsaved = false);
  });

  // Jumlah harga semua kamar, untuk dibandingkan dengan sewa utuh. Kosong kalau ada yang belum diisi.
  function sum(key) {
    const list = rows.filter((r) => r.roomId).map((r) => r[key]);
    return list.length && list.every(Boolean) ? rupiah.format(list.reduce((a, b) => a + b, 0)) : '';
  }

  function edit() {
    form = rows.map((r) => ({ roomId: r.roomId, ...Object.fromEntries(PRICES.map((p) => [p.key, r[p.key]])) }));
    before = JSON.stringify(form);
    failure = '';
    errors = {};
  }
  async function send(rentMode, prices, message) {
    if (saving) return;
    saving = true;
    failure = '';
    const { status, data } = await api('PUT', `/api/property/${property.id}/harga`, { rentMode, prices, version: property.version });
    saving = false;
    if (status === 200) {
      form = null;
      onSaved(data.property, message);
      return;
    }
    ({ failure, stale, errors } = explain(status, data));
  }
</script>

<section>
  <div class="top">
    <h2>Cara sewa</h2>
    <fieldset disabled={saving || !!form || otaEditing || !edits('harga')}>
      <legend>Cara sewa</legend>
      {#each RENT_MODES as m (m.key)}
        <label class={property.rentMode === m.key && 'on'}><input type="radio" name="cara-sewa" value={m.key} checked={property.rentMode === m.key}
          onchange={() => send(m.key, [], 'Cara sewa tersimpan.')} />{m.label}</label>
      {/each}
    </fieldset>
  </div>
  <p class={['about', !property.rentMode && 'warn']}>{RENT_MODES.find((m) => m.key === property.rentMode)?.about ?? 'Pilih cara sewa dulu, lalu base price-nya bisa diisi.'}</p>
  {#if failure && !form}<p class="warn about" role="alert">{failure} {#if stale}<button type="button" class="reload" onclick={onReload}>Muat data terbaru</button>{/if}</p>{/if}

  {#if property.rentMode}
    <div class="top">
      <div><h2>Base price</h2><p class="soft">Sebelum potongan komisi OTA. Weekend berarti menginap Jumat dan Sabtu malam. Mingguan, bulanan, dan tahunan opsional.</p></div>
      {#if !form && rows.length}<button type="button" class="edge" disabled={otaEditing} onclick={edit}>Ubah base price</button>{/if}
    </div>
    <form class="vf" novalidate onsubmit={(e) => { e.preventDefault(); send(property.rentMode, form, 'Base price tersimpan.'); }}>
      {#each rows as r, i (r.roomId)}
        
        <div class={['price', form && 'editing']}>
          {#if r.photo ?? (r.roomId ? null : cover)}<img src="/api/foto/{r.photo ?? cover}" alt="" loading="lazy" />{:else}<span class="nophoto"></span>{/if}
          <h3>{r.name}</h3>
          {#each PRICES as p (p.key)}
            {#if form}
              <label class="field"><span>{p.label}</span>
                <input value={form[i][p.key] ? thousands.format(form[i][p.key]) : ''} inputmode="numeric" autocomplete="off" aria-label="{r.name}, {p.label}"
                  aria-invalid={errors[`prices.${i}.${p.key}`] ? 'true' : undefined} oninput={(e) => (form[i][p.key] = readNumber(e.currentTarget))} /></label>
            {:else}
              <p><span class="soft">{p.label}</span><b class={[p.main && 'main', p.main && !r[p.key] && 'none']}>{r[p.key] ? rupiah.format(r[p.key]) : p.main ? 'Belum diisi' : '-'}</b></p>
            {/if}
          {/each}
        </div>
      {:else}
        <p class="notice">Belum ada kamar tidur. Tambahkan dulu di tab Ruangan dan Fasilitas.</p>
      {/each}
      {#if form}<SaveBar label="Simpan base price" {saving} {changed} {failure} {stale} onReload={() => { form = null; onReload(); }} onCancel={() => { form = null; failure = ''; }} />{/if}
    </form>
    {#if property.rentMode === 'dua' && !form && sum('weekday') && sum('weekend')}
      <p class="compare">Kalau semua kamar disewa sendiri: {sum('weekday')} weekday, {sum('weekend')} weekend.</p>
    {/if}
    <PriceListings {property} {home} go={open} locked={!!form} bind:editing={otaEditing} bind:changed={otaChanged} {onSaved} {onReload} />
    <PriceLog list={property.priceLog} />
  {/if}
</section>

<style>
  fieldset { display: flex; flex-wrap: wrap; min-width: 0; margin: 0; padding: 4px; border: 1px solid #3b4240; border-radius: 10px; }
  legend { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  fieldset label { display: flex; align-items: center; gap: 9px; min-height: 38px; padding: 0 14px; font-size: 14px; font-weight: 600; color: #d4cfc3; border-radius: 7px; cursor: pointer; }
  fieldset label.on { color: #ebcd88; background: #2c2614; }
  fieldset:disabled label { cursor: not-allowed; }
  fieldset input { width: 16px; height: 16px; margin: 0; accent-color: #ebcd88; }
  .about { margin: -4px 0 20px; font-size: 14px; }
  .about:not(.warn) { color: #b5b0a4; }
  .reload { color: #ebcd88; text-decoration: underline; }
  .top .soft { max-width: 640px; margin-top: 4px; }
  .price { display: grid; grid-template-columns: 88px minmax(100px, 1.1fr) repeat(5, minmax(0, 1fr)); gap: 14px; align-items: center; padding: 10px 0; border-bottom: 1px solid #2b3231; }
  .price img, .nophoto { width: 100%; height: 56px; object-fit: cover; background: #11181a; border-radius: 9px; }
  .price b { display: block; margin-top: 3px; font-size: 14px; font-weight: 600; font-variant-numeric: tabular-nums; color: #e7e1d5; }
  .price b.main { font-size: 16px; color: #f0d99f; }
  .price b.none { font-size: 14px; color: #ffb499; }
  .price .field input { padding: 0 9px; }
  .compare { margin-top: 16px; font-size: 14px; color: #dcd6c9; }
  @media (max-width: 1180px) {
    .price { grid-template-columns: repeat(auto-fit, minmax(135px, 1fr)); }
    .price h3 { grid-column: span 2; }
  }
  @media (max-width: 560px) {
    .price { grid-template-columns: 1fr 1fr; }
    .price h3 { grid-column: auto; }
  }
</style>
