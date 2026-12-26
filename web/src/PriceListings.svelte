<!-- Tab Pengaturan Harga Sewa, harga per OTA. Barisnya dari listing aktif di Profile. -->
<script>
  import OtaLogo from './OtaLogo.svelte';
  import SaveBar from './SaveBar.svelte';
  import { api, compareBase, explain, OTA_PRICES, otaNet, percent, readNumber, readPercent, rupiah, thousands } from './shared.js';

  // editing dan changed dibaca PriceTab, supaya hanya satu form yang terbuka. locked: form base price sedang terbuka.
  let { property, home, go, locked, editing = $bindable(false), changed = $bindable(false), onSaved, onReload } = $props();

  let form = $state(null);
  let before = $state('');
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});

  let list = $derived(property.profile.listings.filter((l) => l.active));
  const sold = (l) => (l.roomId === null ? 'Utuh' : (property.roomList.find((r) => r.id === l.roomId)?.name ?? 'Kamar'));
  const basePrice = (l, key) => property.prices.find((p) => p.roomId === l.roomId)?.[key] ?? null;
  const mismatch = (l) => property.rentMode === (l.roomId === null ? 'kamar' : 'utuh');

  $effect(() => {
    editing = !!form;
    changed = !!form && JSON.stringify(form) !== before;
  });

  function edit() {
    const rows = list.map((l) => ({ id: l.id, version: l.version, commission: l.commission === null ? '' : percent(l.commission), setWeekday: l.setWeekday, setWeekend: l.setWeekend, offered: false }));
    before = JSON.stringify(rows);
    // Komisi yang kosong diisi angka terakhir untuk OTA yang sama. Baru tersimpan setelah staf menekan Simpan.
    list.forEach((l, i) => {
      const last = property.lastCommission[l.ota];
      if (l.commission === null && last !== undefined) Object.assign(rows[i], { commission: percent(last), offered: true });
    });
    form = rows;
    failure = '';
    errors = {};
  }
  async function save(event) {
    event.preventDefault();
    if (saving) return;
    const listings = form.map((f) => ({ id: f.id, version: f.version, commission: readPercent(f.commission), setWeekday: f.setWeekday, setWeekend: f.setWeekend }));
    const bad = listings.flatMap((l, i) => (l.commission === undefined ? [[`listings.${i}.commission`, 'Isi 0 sampai 99,99.']] : []));
    if (bad.length) {
      errors = Object.fromEntries(bad);
      failure = 'Belum tersimpan. Periksa isian yang ditandai.';
      stale = false;
      return;
    }
    saving = true;
    failure = '';
    const { status, data } = await api('PUT', `/api/property/${property.id}/harga-ota`, { listings });
    saving = false;
    if (status === 200) {
      form = null;
      onSaved(data.property, 'Harga per OTA tersimpan.');
    } else ({ failure, stale, errors } = explain(status, data));
  }
  /** Satu kolom harga: harga OTA, uang bersih setelah komisi, dan selisihnya dari base price dalam persen. */
  function price(l, i, p) {
    const base = basePrice(l, p.base);
    const commission = form ? readPercent(form[i].commission) : l.commission;
    const shown = form ? form[i][p.key] : l[p.key];
    return { shown, net: shown && commission != null ? otaNet(shown, commission) : null, compare: !shown ? '' : base ? compareBase(shown, base) : 'Base price belum diisi' };
  }
</script>

{#snippet result(x)}
  {#if x.compare}<small class="compare">{x.compare}</small>{/if}
  {#if x.net !== null}<small class="soft">Bersih {rupiah.format(x.net)}</small>{/if}
{/snippet}

<div class="top head">
  <div><h2>Harga per OTA</h2><p class="soft">Dari listing aktif di tab Profile. Harga sebelum potongan komisi OTA. Bersih berarti setelah komisi, belum menghitung promo dan biaya lain.</p></div>
  {#if !form && list.length}<button type="button" class="edge" disabled={locked} onclick={edit}>Ubah komisi dan harga</button>{/if}
</div>
<form class="vf" novalidate onsubmit={save}>
  {#each list as l, i (l.id)}
    <div class="otarow">
      <div class="ota"><OtaLogo ota={l.ota} /><div><h3>{l.ota}</h3><p class="soft">{sold(l)}</p></div></div>
      {#if form?.[i]}
        <label class="field"><span>Komisi (%)</span>
          <input bind:value={form[i].commission} inputmode="decimal" maxlength="6" autocomplete="off" aria-label="{l.ota} {sold(l)}, komisi dalam persen" aria-invalid={errors[`listings.${i}.commission`] ? 'true' : undefined} oninput={() => (form[i].offered = false)} />
          {#if errors[`listings.${i}.commission`]}<small class="wrong">{errors[`listings.${i}.commission`]}</small>{:else if form[i].offered}<small class="soft">Dari komisi {l.ota} terakhir, cek dulu</small>{/if}</label>
      {:else}
        <p><span class="soft">Komisi</span><b class={l.commission === null && 'none'}>{l.commission === null ? 'Belum diisi' : `${percent(l.commission)}%`}</b></p>
      {/if}
      {#each OTA_PRICES as p (p.key)}
        {@const x = price(l, i, p)}
        {#if form?.[i]}
          <div>
            <label class="field"><span>{p.label}</span>
              <input value={form[i][p.key] ? thousands.format(form[i][p.key]) : ''} inputmode="numeric" autocomplete="off" aria-label="{l.ota} {sold(l)}, {p.label}"
                aria-invalid={errors[`listings.${i}.${p.key}`] ? 'true' : undefined} oninput={(e) => (form[i][p.key] = readNumber(e.currentTarget))} />
              {#if errors[`listings.${i}.${p.key}`]}<small class="wrong">{errors[`listings.${i}.${p.key}`]}</small>{/if}</label>
            {@render result(x)}
          </div>
        {:else}
          <div><span class="soft">{p.label}</span><b class={x.shown ? 'main' : 'none'}>{x.shown ? rupiah.format(x.shown) : 'Belum diisi'}</b>{@render result(x)}</div>
        {/if}
      {/each}
      {#if mismatch(l)}<p class="warn odd">Cara sewa sekarang tidak menjual {sold(l)}. Cek listing ini atau cara sewanya.</p>{/if}
    </div>
  {:else}
    <p class="notice">Belum ada listing aktif. <a href={home} onclick={(e) => go(e, home)}>Tambahkan di tab Profile</a></p>
  {/each}
  {#if form}<SaveBar label="Simpan komisi dan harga" {saving} {changed} {failure} {stale} onReload={() => { form = null; onReload(); }} onCancel={() => { form = null; failure = ''; }} />{/if}
</form>

<style>
  .head { margin-top: 32px; }
  .head .soft { max-width: 640px; margin-top: 4px; }
  .otarow { display: grid; grid-template-columns: minmax(150px, 1.1fr) 130px repeat(2, minmax(0, 1.4fr)); gap: 8px 18px; align-items: start; padding: 14px 0; border-bottom: 1px solid #2b3231; }
  .ota { display: flex; align-items: center; gap: 12px; min-width: 0; }
  .otarow b { display: block; margin-top: 3px; font-size: 14px; font-weight: 600; font-variant-numeric: tabular-nums; color: #e7e1d5; }
  .otarow b.main { font-size: 16px; color: #f0d99f; }
  .otarow b.none { color: #ffb499; }
  .otarow small { display: block; margin-top: 4px; font-size: 13px; }
  .otarow .field input { padding: 0 9px; }
  .otarow .compare { color: #ebcd88; }
  .odd { grid-column: 1 / -1; font-size: 13px; }
  @media (max-width: 900px) {
    .otarow { grid-template-columns: 1fr 1fr; }
    .ota { grid-column: 1 / -1; }
    .otarow > :nth-child(2) { grid-column: 1 / -1; }
  }
</style>
