<!-- Tab Profile, data property. Lokasi, jenis, dan jumlah kamar sama dengan tahap 1 pendaftaran. -->
<script>
  import PlaceFields from './PlaceFields.svelte';
  import SaveBar from './SaveBar.svelte';
  import { activeChoices, placeName, readNumber, rupiah, thousands } from './shared.js';

  let { property, ed, options } = $props();

  let place = $derived(property.profile.place);
  let info = $derived(property.info);
  let editing = $derived(ed.key === 'property' && !!ed.form);
  let postcode = $derived(options.wilayah.find((w) => w.code === place.wilayah)?.postcode ?? '');
  const clock = (t) => t && t.replace(':', '.');

  let facts = $derived([
    ['Jenis', place.kind],
    ['Jumlah kamar', place.rooms && thousands.format(place.rooms)],
    ['Kapasitas tamu', info.capacity && `${thousands.format(info.capacity)} tamu`],
    ['Nomor HP admin', info.adminPhone],
    ['Check-in', clock(info.checkIn)],
    ['Check-out', clock(info.checkOut)],
    ['Deposit', info.deposit ? rupiah.format(info.deposit) : 'Tidak ada'],
  ]);
  // Opsional, jadi yang kosong tidak ditandai.
  let electric = $derived([['Nomor pelanggan', info.electricMeter], ['Nama pelanggan', info.electricName]]);
  let internet = $derived([['Provider', info.internetProvider], ['Nomor pelanggan', info.internetNumber], ['Nama WiFi', info.wifiName], ['Password WiFi', info.wifiPassword]]);

  function save(event) {
    event.preventDefault();
    const { kind, kindId, rooms, wilayah, address, mapUrl, ...rest } = ed.form;
    ed.send('PUT', `/api/property/${property.id}/identitas`, { place: { kindId, rooms, wilayah, address, mapUrl }, info: rest, version: property.version, villaVersion: property.profile.villaVersion }, 'Data property tersimpan.');
  }
</script>

{#snippet wrong(key)}{#if ed.errors[key]}<small class="wrong">{ed.errors[key]}</small>{/if}{/snippet}
{#snippet number(key, label, attrs = {})}
  <label class="field"><span>{label}</span>
    <input value={ed.form[key] ? thousands.format(ed.form[key]) : ''} inputmode="numeric" autocomplete="off" aria-invalid={ed.errors[key] ? 'true' : undefined} oninput={(e) => (ed.form[key] = readNumber(e.currentTarget))} {...attrs} />{@render wrong(key)}</label>
{/snippet}

{#snippet plain(name, value)}<p class="line"><span class="soft">{name}</span><b>{value || '-'}</b></p>{/snippet}
{#snippet text(key, label, attrs = {})}
  <label class="field"><span>{label}<em>&nbsp;(opsional)</em></span><input bind:value={ed.form[key]} maxlength="100" autocomplete="off" aria-invalid={ed.errors[key] ? 'true' : undefined} {...attrs} />{@render wrong(key)}</label>
{/snippet}

<div class="top"><h2>Data Property</h2>{#if !editing}<button type="button" class="edge" onclick={() => ed.open('property', { ...place, ...info })}>Ubah data property</button>{/if}</div>
{#if editing}
  <form class="vf box" novalidate onsubmit={save}>
    <p class="soft note">Lokasi, alamat, link map, jenis, dan jumlah kamar di Pendaftaran Property ikut berubah. Mengubah jumlah kamar tidak menambah atau menghapus ruangan di Ruangan dan Fasilitas.</p>
    <PlaceFields wilayah={options.wilayah} code={ed.form.wilayah} error={ed.errors.wilayah} onChange={(code) => (ed.form.wilayah = code)} />
    <div class="grid pair">
      <label class="field"><span>Alamat property</span><input bind:value={ed.form.address} maxlength="500" autocomplete="off" placeholder="Jalan, nomor, RT/RW, atau patokan" aria-invalid={ed.errors.address ? 'true' : undefined} />{@render wrong('address')}</label>
      <label class="field"><span>Link Google Maps</span><input bind:value={ed.form.mapUrl} type="url" autocomplete="off" placeholder="https://maps.app.goo.gl/…" aria-invalid={ed.errors.mapUrl ? 'true' : undefined} />{@render wrong('mapUrl')}</label>
    </div>
    <div class="grid four">
      <label class="field"><span>Jenis property</span>
        <select bind:value={ed.form.kindId} aria-invalid={ed.errors.kind ? 'true' : undefined}>
          <option value={null}>Pilih jenis</option>
          {#each activeChoices(options.kinds, place.kindId) as k (k.id)}<option value={k.id}>{k.label}</option>{/each}
        </select>{@render wrong('kind')}</label>
      {@render number('rooms', 'Jumlah kamar')}
      {@render number('capacity', 'Kapasitas tamu', { placeholder: 'Jumlah orang' })}
      <label class="field"><span>Nomor HP admin</span><input bind:value={ed.form.adminPhone} type="tel" autocomplete="off" placeholder="0812 3456 7890" aria-invalid={ed.errors.adminPhone ? 'true' : undefined} />{@render wrong('adminPhone')}</label>
      <label class="field"><span>Jam check-in</span><input type="time" bind:value={ed.form.checkIn} />{@render wrong('checkIn')}</label>
      <label class="field"><span>Jam check-out</span><input type="time" bind:value={ed.form.checkOut} />{@render wrong('checkOut')}</label>
      {@render number('deposit', 'Deposit (Rp)', { placeholder: 'Kosongkan kalau tidak ada' })}
    </div>
    <h3 class="next">Listrik</h3>
    <div class="grid pair">
      {@render text('electricMeter', 'Nomor pelanggan', { inputmode: 'numeric' })}
      {@render text('electricName', 'Nama pelanggan')}
    </div>
    <h3 class="next">Internet</h3>
    <div class="grid four">
      <label class="field"><span>Provider<em>&nbsp;(opsional)</em></span>
        <select bind:value={ed.form.internetVendorId} aria-invalid={ed.errors.internetVendorId ? 'true' : undefined}>
          <option value={null}>Pilih provider</option>
          {#each activeChoices(options.providers, info.internetVendorId) as p (p.id)}<option value={p.id}>{p.label}</option>{/each}
        </select>
        {#if !ed.form.internetVendorId && !info.internetVendorId && info.internetProvider}<small>Tercatat sebelumnya: {info.internetProvider}</small>{/if}
        <small class="soft">Belum ada di daftar? Tambahkan di Konfigurasi, Vendor.</small>{@render wrong('internetVendorId')}</label>
      {@render text('internetNumber', 'Nomor pelanggan', { autocapitalize: 'off', spellcheck: false })}
      {@render text('wifiName', 'Nama WiFi', { autocapitalize: 'off', spellcheck: false })}
      {@render text('wifiPassword', 'Password WiFi', { autocapitalize: 'off', spellcheck: false })}
    </div>
    <label class="field"><span>Aturan rumah</span><textarea class="tall" bind:value={ed.form.rules} maxlength="4000" placeholder="Satu aturan per baris"></textarea>{@render wrong('rules')}</label>
    <SaveBar label="Simpan data property" saving={ed.saving} changed={ed.changed} failure={ed.failure} stale={ed.stale} onReload={ed.reload} onCancel={ed.close} />
  </form>
{:else}
  <p class="line"><span class="soft">Alamat</span><b class={!place.address && 'warn'}>{place.address || 'Belum diisi'}</b></p>
  <p class="line"><span class="soft">Lokasi</span><b class={!place.wilayah && 'warn'}>{place.wilayah ? `${placeName(options.wilayah, place.wilayah)} ${postcode}` : 'Belum diisi'}</b></p>
  <p class="line"><span class="soft">Google Maps</span>{#if place.mapUrl}<a class="link" href={place.mapUrl} target="_blank" rel="noopener noreferrer">Buka peta</a>{:else}<b class="warn">Belum diisi</b>{/if}</p>
  <div class="facts">
    {#each facts as [name, value] (name)}<p class="line"><span class="soft">{name}</span><b class={!value && 'warn'}>{value || 'Belum diisi'}</b></p>{/each}
  </div>
  <h3 class="rules">Listrik</h3>
  <div class="facts">{#each electric as [name, value] (name)}{@render plain(name, value)}{/each}</div>
  <h3 class="rules">Internet</h3>
  <div class="facts">{#each internet as [name, value] (name)}{@render plain(name, value)}{/each}</div>
  <h3 class="rules">Aturan rumah</h3>
  {#if info.rules}<p class="text">{info.rules}</p>{:else}<p class="warn">Belum diisi</p>{/if}
{/if}

<style>
  .facts { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr)); gap: 0 40px; }
  .rules { margin: 20px 0 6px; }
  .text { font-size: 15px; line-height: 1.75; white-space: pre-line; overflow-wrap: anywhere; color: #dcd6c9; }
  .note { margin-bottom: 16px; }
  .next { margin: 22px 0 12px; }
  .grid + .field { margin-top: 16px; }
  .tall { min-height: 130px; }
  .link { font-weight: 600; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
</style>
