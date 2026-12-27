<!-- Tab "Data Manajemen" di menu Konfigurasi, satu data untuk seluruh aplikasi. -->
<script>
  import PhoneField from './PhoneField.svelte';
  import PlaceFields from './PlaceFields.svelte';
  import SaveBar from './SaveBar.svelte';
  import { api, explain, minute, placeName, problem } from './shared.js';

  let { changed = $bindable(false) } = $props();

  let data = $state.raw(null);
  let wilayah = $state.raw([]);
  let error = $state('');
  let flash = $state('');
  let form = $state(null);
  let before = $state('');
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let dirty = $derived(!!form && JSON.stringify(form) !== before);

  $effect(() => {
    changed = dirty;
    return () => (changed = false);
  });

  async function load() {
    error = '';
    const [res, options] = await Promise.all([api('GET', '/api/manajemen'), api('GET', '/api/pilihan')]);
    const failed = [res, options].find((r) => r.status !== 200);
    if (failed) {
      error = problem(failed.status);
      return;
    }
    wilayah = options.data.wilayah;
    data = res.data.management;
  }
  load();

  let postcode = $derived(wilayah.find((w) => w.code === data?.wilayah)?.postcode ?? '');
  let place = $derived(data?.wilayah ? `${placeName(wilayah, data.wilayah)} ${postcode}`.trim() : '');

  function edit() {
    const { updatedAt, updatedBy, ...rest } = data;
    form = { ...rest, pics: (rest.pics.length ? rest.pics : [{ name: '', phone: '', email: '' }]).map((p) => ({ ...p, id: ++lastId })) };
    before = JSON.stringify(form);
    flash = '';
  }
  // PIC. id hanya untuk menandai kotaknya di layar.
  const MAX_PICS = 10; // sama dengan maxPICs di management.go
  let lastId = 0;
  const filled = (p) => !!(p.name || p.phone || p.email);
  const blank = () => ({ name: '', phone: '', email: '', id: ++lastId });
  const addPic = () => form.pics.push(blank());
  function removePic(pic) {
    if (filled(pic) && !confirm(`Hapus ${pic.name || 'PIC ini'} dari daftar? Baru berlaku setelah disimpan.`)) return;
    form.pics = form.pics.filter((p) => p.id !== pic.id);
    if (!form.pics.length) addPic();
    // Urutannya berubah, jadi pesan salah per PIC tidak cocok lagi.
    errors = Object.fromEntries(Object.entries(errors).filter(([key]) => !key.startsWith('pics.')));
  }
  function close() {
    form = null;
    failure = '';
    stale = false;
    errors = {};
  }
  function reload() {
    close();
    load();
  }
  async function save(event) {
    event.preventDefault();
    if (saving) return;
    saving = true;
    failure = '';
    const res = await api('PUT', '/api/manajemen', form);
    saving = false;
    if (res.status === 200) {
      data = res.data.management;
      close();
      flash = 'Data manajemen tersimpan.';
      return;
    }
    ({ failure, stale, errors } = explain(res.status, res.data));
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}
{#snippet text(key, label, attrs = {})}
  <label class="field"><span>{label}</span><input bind:value={form[key]} maxlength="120" autocomplete="off" aria-invalid={errors[key] ? 'true' : undefined} {...attrs} />{@render wrong(key)}</label>
{/snippet}
{#snippet picText(pic, i, key, label, attrs)}
  <label class="field"><span>{label}</span><input bind:value={pic[key]} autocomplete="off" aria-invalid={errors[`pics.${i}.${key}`] ? 'true' : undefined} {...attrs} />{@render wrong(`pics.${i}.${key}`)}</label>
{/snippet}
{#snippet phone(key, label)}<PhoneField {label} value={form[key]} error={errors[key]} onChange={(value) => (form[key] = value)} />{/snippet}
{#snippet line(name, value)}<p class="line"><span class="soft">{name}</span><b class={!value && 'warn'}>{value || 'Belum diisi'}</b></p>{/snippet}
{#snippet lines(name, parts)}
  <div class="line many"><span class="soft">{name}</span>
    <div>{#each parts.some(([, v]) => v) ? parts : [] as [part, value] (part)}<p class={!value && 'warn'}>{value || `${part} belum diisi`}</p>{:else}<b class="warn">Belum diisi</b>{/each}</div></div>
{/snippet}

{#if flash}<p class="flash" role="status">{flash}</p>{/if}
{#if error}<p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
{:else if !data}<p class="soft">Memuat…</p>
{:else}
  <section aria-labelledby="data-manajemen">
    <div class="top"><h2 id="data-manajemen">Data Manajemen</h2>{#if !form}<button type="button" class="edge" onclick={edit}>Ubah data</button>{/if}</div>
    {#if form}
      <form class="vf" novalidate onsubmit={save}>
        <div class="grid three">
          {@render text('name', 'Nama Manajemen')}
          {@render phone('phone', 'No HP Manajemen')}
          {@render text('email', 'Email Manajemen', { type: 'email', maxlength: 200, placeholder: 'nama@contoh.com' })}
        </div>
        <div class="group" role="group" aria-labelledby="alamat-manajemen">
          <p id="alamat-manajemen">Alamat Manajemen</p>
          <PlaceFields {wilayah} code={form.wilayah} error={errors.wilayah} onChange={(code) => (form.wilayah = code)} />
          {@render text('address', 'Alamat', { maxlength: 500, placeholder: 'Jalan, nomor, RT/RW, atau patokan' })}
        </div>
        {@render text('mapUrl', 'Lokasi Kantor (link Google Maps)', { type: 'url', maxlength: 1000, placeholder: 'https://maps.app.goo.gl/…' })}
        <div class="group" role="group" aria-labelledby="pic-manajemen">
          <p id="pic-manajemen">PIC Manajemen</p>
          {#each form.pics as pic, i (pic.id)}
            <div class="pic" role="group" aria-label="PIC {i + 1}">
              <div class="head"><p>PIC {i + 1}{i ? '' : ' (kontak utama)'}</p>
                {#if form.pics.length > 1 || filled(pic)}<button type="button" class="edge" aria-label="Hapus PIC {i + 1}" onclick={() => removePic(pic)}>Hapus PIC</button>{/if}</div>
              <div class="grid three">
                {@render picText(pic, i, 'name', 'Nama', { maxlength: 120 })}
                {@render picText(pic, i, 'email', 'Email', { type: 'email', maxlength: 200, placeholder: 'nama@contoh.com' })}
                <PhoneField label="No HP" value={pic.phone} error={errors[`pics.${i}.phone`]} onChange={(value) => (pic.phone = value)} />
              </div>
            </div>
          {/each}
          {#if form.pics.length < MAX_PICS}<button type="button" class="edge" onclick={addPic}>Tambah PIC</button>
          {:else}<p class="soft">PIC maksimal {MAX_PICS} orang.</p>{/if}
        </div>
        <SaveBar label="Simpan data" {saving} changed={dirty} {failure} {stale} onReload={reload} onCancel={close} />
      </form>
    {:else}
      {@render line('Nama Manajemen', data.name)}
      {@render line('No HP Manajemen', data.phone)}
      {@render line('Email Manajemen', data.email)}
      {@render lines('Alamat Manajemen', [['Alamat', data.address], ['Lokasi', place]])}
      <p class="line"><span class="soft">Lokasi Kantor</span>{#if data.mapUrl}<a class="map" href={data.mapUrl} target="_blank" rel="noopener noreferrer">Buka di Google Maps</a>{:else}<b class="warn">Belum diisi</b>{/if}</p>
      <div class="line many"><span class="soft">PIC Manajemen</span>
        <div>{#each data.pics as pic, i (i)}
          <div class="person">{#if !i && data.pics.length > 1}<p class="soft">Kontak utama</p>{/if}
            {#each [['Nama', pic.name], ['Email', pic.email], ['No HP', pic.phone]] as [part, value] (part)}<p class={!value && 'warn'}>{value || `${part} belum diisi`}</p>{/each}</div>
        {:else}<b class="warn">Belum diisi</b>{/each}</div></div>
      {#if data.updatedAt}<p class="soft last">Terakhir diubah {minute(data.updatedAt)} oleh {data.updatedBy}</p>{/if}
    {/if}
  </section>
{/if}

<style>
  .many { align-items: flex-start; padding: 10px 0; }
  .many p { font-weight: 600; line-height: 1.6; }
  /* Label kelompok setingkat dengan label isian lain, isian di dalamnya lebih redup. */
  .group, form > :global(.field) { margin-top: 20px; }
  .group > p { margin-bottom: 10px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .pic { margin-bottom: 14px; padding: 12px 14px 16px; background: rgb(255 255 255 / 0.02); border: 1px solid #2f2c1e; border-radius: 10px; }
  .head { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 40px; margin-bottom: 8px; font-size: 13px; color: #b5b0a4; }
  .person + .person { margin-top: 12px; padding-top: 12px; border-top: 1px solid #2b3231; }
  .person .soft { font-weight: 400; }
  .group :global(.field span) { font-weight: 400; color: #b5b0a4; }
  .group > :global(.field) { margin-top: 16px; }
  .flash { margin-bottom: 16px; font-size: 15px; color: #ebcd88; }
  section { max-width: 1100px; padding: 20px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .map { font-weight: 600; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .last { margin-top: 16px; }
  @media (max-width: 900px) { section { padding: 16px 14px; } }
</style>
