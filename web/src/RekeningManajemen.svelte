<!-- Bagian "Rekening Manajemen" di menu Konfigurasi. Berdiri sendiri, belum terhubung ke dompet dan arus kas. -->
<script>
  import SaveBar from './SaveBar.svelte';
  import SearchPicker from './SearchPicker.svelte';
  import { api, day, explain, minute, problem, rupiah, thousands } from './shared.js';

  let { changed = $bindable(false) } = $props();

  const PURPOSES = [['operasional', 'Kegiatan Operasional'], ['penampung', 'Penampung Pendapatan'], ['lainnya', 'Lainnya']];
  const purposeOf = (a) => (a.purpose === 'lainnya' ? a.purposeNote : PURPOSES.find(([key]) => key === a.purpose)[1]);
  // Urutan dan warna tetap per penggunaan. Sudah diuji buta warna di latar gelap, jangan diganti tanpa diuji ulang.
  const GROUPS = [['penampung', 'Penampung Pendapatan', '#c2922e'], ['operasional', 'Kegiatan Operasional', '#3a8fb7'], ['lainnya', 'Lainnya', '#c65a8a']];
  const colorOf = (a) => GROUPS.find(([key]) => key === a.purpose)[2];
  const EMPTY = { id: 0, version: 0, bank: '', number: '', holder: '', purpose: '', purposeNote: '', openedOn: '', opening: null };

  let data = $state.raw(null); // { accounts, banks }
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

  // Proporsi saldo awal, bukan saldo sekarang: rekening ini belum terhubung ke transaksi.
  let accounts = $derived([...(data?.accounts ?? [])].sort((a, b) => (b.opening ?? -1) - (a.opening ?? -1) || a.id - b.id));
  let counted = $derived(accounts.filter((a) => a.opening !== null));
  let total = $derived(counted.reduce((sum, a) => sum + a.opening, 0));
  let groups = $derived(GROUPS.map(([key, label, color]) => ({ key, label, color, sum: counted.filter((a) => a.purpose === key).reduce((sum, a) => sum + a.opening, 0) })).filter((g) => g.sum));
  let dates = $derived(counted.map((a) => a.openedOn).sort());
  const share = (value) => {
    const p = (value / total) * 100;
    return p > 0 && p < 1 ? '<1%' : p > 99 && p < 100 ? '>99%' : `${Math.round(p)}%`;
  };

  async function load() {
    error = '';
    const res = await api('GET', '/api/rekening-manajemen');
    if (res.status === 200) data = res.data;
    else error = problem(res.status);
  }
  load();

  function edit(account) {
    if (dirty && !confirm('Isian rekening belum disimpan. Ganti?')) return;
    const { updatedAt, updatedBy, ...rest } = account;
    form = rest;
    before = JSON.stringify(rest);
    flash = failure = '';
    stale = false;
    errors = {};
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
  async function send(method, body, message) {
    if (saving) return;
    saving = true;
    failure = flash = '';
    const res = await api(method, `/api/rekening-manajemen${body.id ? `/${body.id}` : ''}`, body);
    saving = false;
    if (res.status === 200) {
      data = res.data;
      close();
      flash = message;
      return;
    }
    ({ failure, stale, errors } = explain(res.status, res.data));
  }
  function save(event) {
    event.preventDefault();
    send(form.id ? 'PUT' : 'POST', form, form.id ? 'Rekening tersimpan.' : 'Rekening ditambahkan.');
  }
  function remove(a) {
    if (!confirm(`Hapus rekening ${a.bank} ${a.number}?`)) return;
    send('DELETE', { id: a.id, version: a.version }, `Rekening ${a.bank} ${a.number} dihapus.`);
  }
  // Rp 0 berbeda dari kosong, jadi tidak memakai readNumber.
  function readOpening(event) {
    const digits = event.currentTarget.value.replace(/,\d{0,2}$/, '').replace(/\D/g, '').slice(0, 12);
    form.opening = digits ? Number(digits) : null;
    event.currentTarget.value = digits ? thousands.format(form.opening) : '';
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}
{#snippet editor()}
  <form class="vf box" novalidate onsubmit={save}>
    <div class="grid three">
      <SearchPicker label="Nama bank" items={data.banks} placeholder="Ketik nama bank, misalnya BCA" otherAbout="Pakai sebagai bank lain, misalnya BPR" value={form.bank} error={errors.bank} onChange={(bank) => (form.bank = bank)} />
      <label class="field"><span>Nomor rekening</span><input value={form.number} inputmode="numeric" maxlength="40" autocomplete="off" placeholder="Hanya angka" aria-invalid={errors.number ? 'true' : undefined} oninput={(e) => (form.number = e.currentTarget.value = e.currentTarget.value.replace(/\D/g, ''))} />{@render wrong('number')}</label>
      <label class="field"><span>Nama pemilik rekening</span><input bind:value={form.holder} maxlength="120" autocomplete="off" aria-invalid={errors.holder ? 'true' : undefined} />{@render wrong('holder')}</label>
    </div>
    <div class="grid three">
      <label class="field"><span>Penggunaan rekening</span>
        <select bind:value={form.purpose} aria-invalid={errors.purpose ? 'true' : undefined}>
          <option value="">Pilih penggunaan</option>
          {#each PURPOSES as [key, label] (key)}<option value={key}>{label}</option>{/each}
        </select>{@render wrong('purpose')}</label>
      {#if form.purpose === 'lainnya'}
        <label class="field"><span>Tulis penggunaannya</span><input bind:value={form.purposeNote} maxlength="120" autocomplete="off" placeholder="Misalnya dana darurat" aria-invalid={errors.purposeNote ? 'true' : undefined} />{@render wrong('purposeNote')}</label>
      {/if}
    </div>
    <div class="opening" role="group" aria-labelledby="saldo-awal">
      <p id="saldo-awal">Saldo awal <span class="soft">(boleh menyusul)</span></p>
      <div class="grid three">
        <label class="field"><span>Tanggal saldo awal</span><input type="date" bind:value={form.openedOn} aria-invalid={errors.openedOn ? 'true' : undefined} />{@render wrong('openedOn')}</label>
        <label class="field"><span>Jumlah saldo awal (Rp)</span><input value={form.opening === null ? '' : thousands.format(form.opening)} inputmode="numeric" autocomplete="off" placeholder="Belum diisi" aria-invalid={errors.opening ? 'true' : undefined} oninput={readOpening} />{@render wrong('opening')}</label>
      </div>
    </div>
    <SaveBar label="Simpan rekening" {saving} changed={dirty} {failure} {stale} onReload={reload} onCancel={close} />
  </form>
{/snippet}

<section aria-labelledby="rekening-manajemen">
  <div class="top"><h2 id="rekening-manajemen">Rekening Manajemen</h2>{#if data && form?.id !== 0}<button type="button" class="edge" onclick={() => edit({ ...EMPTY })}>Tambah rekening</button>{/if}</div>
  {#if flash}<p class="flash" role="status">{flash}</p>{/if}
  {#if error}<p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if !data}<p class="soft">Memuat…</p>
  {:else}
    {#if failure && !form}<p class="notice fail" role="alert">{failure} <button type="button" onclick={reload}>Muat data terbaru</button></p>{/if}
    {#if form?.id === 0}{@render editor()}{/if}
    {#if counted.length}
      <div class="sum">
        <div class="total"><p class="soft">Total saldo awal</p><p class="big">{rupiah.format(total)}</p>
          <p class="soft">{dates[0] === dates.at(-1) ? `Per ${day(dates[0])}` : `Tanggalnya berbeda, dari ${day(dates[0])} sampai ${day(dates.at(-1))}`}</p></div>
        {#if total}
          <div class="stack" aria-hidden="true">{#each groups as g (g.key)}<i style:flex-grow={g.sum} style:background={g.color} title="{g.label}: {rupiah.format(g.sum)}, {share(g.sum)}"></i>{/each}</div>
          <ul>{#each groups as g (g.key)}<li><i style:background={g.color}></i>{g.label} <b>{share(g.sum)}</b> <span class="soft">{rupiah.format(g.sum)}</span></li>{/each}</ul>
        {/if}
        {#if counted.length < accounts.length}<p class="warn less">{accounts.length - counted.length} rekening belum diisi saldo awalnya, jadi belum dihitung.</p>{/if}
      </div>
    {/if}
    {#each accounts as a (a.id)}
      {#if form?.id === a.id}{@render editor()}
      {:else}
        <div class="item">
          <div class="what"><p class="name"><b>{a.bank} {a.number}</b><span class="tag">{purposeOf(a)}</span></p>
            <p>{a.holder}</p>
            {#if a.opening === null}<p class="warn">Saldo awal belum diisi</p>
            {:else}
              <p class="amount"><span>Saldo awal <b>{rupiah.format(a.opening)}</b> per {day(a.openedOn)}</span>{#if total}<b>{share(a.opening)}</b>{/if}</p>
              {#if total}<div class="track" aria-hidden="true">{#if a.opening}<i style:width="{(a.opening / total) * 100}%" style:background={colorOf(a)}></i>{/if}</div>{/if}
            {/if}
            <p class="soft">Terakhir diubah {minute(a.updatedAt)} oleh {a.updatedBy}</p></div>
          <div class="do"><button type="button" class="edge" aria-label="Ubah rekening {a.bank} {a.number}" onclick={() => edit(a)}>Ubah</button><button type="button" class="edge" disabled={saving} aria-label="Hapus rekening {a.bank} {a.number}" onclick={() => remove(a)}>Hapus</button></div>
        </div>
      {/if}
    {:else}{#if !form}<p class="soft">Belum ada rekening.</p>{/if}{/each}
  {/if}
</section>

<style>
  section { max-width: 1100px; padding: 20px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .sum { margin-bottom: 8px; padding-bottom: 18px; border-bottom: 1px solid #2b3231; }
  .big { margin: 2px 0; font-size: 26px; font-weight: 600; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .stack { display: flex; gap: 2px; height: 24px; margin: 16px 0 12px; overflow: hidden; border-radius: 4px; }
  .stack i { flex: 1 1 0; min-width: 3px; }
  ul { display: flex; flex-wrap: wrap; gap: 6px 22px; margin: 0; padding: 0; list-style: none; font-size: 14px; }
  li i { display: inline-block; width: 10px; height: 10px; margin-right: 8px; border-radius: 2px; }
  li b { font-weight: 600; }
  .less { margin-top: 12px; font-size: 14px; }
  .item .amount { display: flex; justify-content: space-between; gap: 12px; font-variant-numeric: tabular-nums; }
  .track { height: 6px; margin: 7px 0 6px; overflow: hidden; background: #202423; border-radius: 3px; }
  .track i { display: block; min-width: 2px; height: 100%; border-radius: 3px; }
  .flash { margin-bottom: 12px; font-size: 15px; color: #ebcd88; }
  .fail { margin-bottom: 12px; }
  .item:last-child { border-bottom: 0; }
  .item p { font-size: 14px; }
  .item .name { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 10px; font-size: 15px; }
  .item .tag { margin-left: 0; }
  .item .soft { font-size: 13px; }
  .opening { margin-top: 20px; }
  .opening > p { margin-bottom: 10px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .opening > p span { font-weight: 400; }
  .opening .field > span { font-weight: 400; color: #b5b0a4; }
  @media (max-width: 900px) {
    section { padding: 16px 14px; }
    section :global(.actions .note:not(:has(p))) { display: none; }
  }
</style>
