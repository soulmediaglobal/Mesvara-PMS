<!-- Satu form untuk semua transaksi di Pencatatan Arus Kas. row: transaksi yang sedang diubah. -->
<script>
  import { untrack } from 'svelte';
  import './form.css';
  import PhotoPicker from './PhotoPicker.svelte';
  import { FLOWS, INVEST, MONEY_IN, MONEY_OUT, OWN, PAYERS, choiceOf, dueOf, effect as change, feeCost, held, sharedTo } from './cashStats.js';
  import { api, day, explain, page, readNumber, rupiah, thousands, today } from './shared.js';

  // payFor: nomor booking langsung yang mau dicatat pembayarannya.
  let { row = null, payFor = null, cash, property, onSaved, onReload, onCancel } = $props();

  const ours = () => cash.pockets.filter((p) => p.party === 'manajemen' && p.active && !p.forShare); // penampung bagi hasil tidak pernah jadi pilihan otomatis untuk operasional
  const first = (kind, except = null) => (ours().find((p) => p.kind === kind && p.id !== except) ?? ours().find((p) => p.id !== except))?.id ?? null;
  const [startFlow, startChoice] = untrack(() => (row ? choiceOf(row) : payFor ? ['masuk', 'bayar'] : ['keluar', '']));
  let flow = $state(startFlow);
  let form = $state(untrack(() => ({
    choice: startChoice, doneOn: row?.doneOn ?? today(), amount: row ? row.amount - (row.feeAdded ? row.fee : 0) : cash.unpaid.find((b) => b.id === payFor)?.amount ?? null, hasFee: !!row?.fee, fee: row?.fee || null, feeAdded: row?.fee ? row.feeAdded : startFlow !== 'masuk', description: row?.description ?? '',
    fromId: row ? row.fromId : startFlow === 'masuk' ? null : first('kas'), toId: row ? row.toId : first('bank'), payer: row?.payer || OWN, ownerSide: row?.ownerSide ?? false, accountId: row?.accountId ?? null, bookingId: payFor, bookingIds: [], sender: row?.sender ?? '', proof: row?.proof ?? null,
  })));
  let names = $state(untrack(() => (row?.proofName ? { [row.proof]: row.proofName } : {})));
  let before = $state(untrack(() => JSON.stringify(form)));
  let done = $state(false); // sudah menyimpan minimal satu transaksi
  let saving = $state(false);
  let uploading = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});

  // Tanggal, kategori, dan pocket saja belum dianggap isian yang hilang kalau halaman ditinggalkan.
  let changed = $derived(row ? JSON.stringify(form) !== before : !!(form.amount || form.fee || form.description || form.sender || form.proof));
  $effect(() => {
    page.unsaved = changed || uploading;
    return () => (page.unsaved = false);
  });

  let choice = $derived((flow === 'masuk' ? MONEY_IN : MONEY_OUT).find((c) => c.key === form.choice));
  let extra = $derived(choice?.category === 'Investasi Tambahan');
  let opex = $derived(flow === 'keluar' && form.choice.startsWith('opex:') ? form.choice.slice(5) : '');
  const usable = (id) => cash.pockets.filter((p) => p.active || p.id === id);
  let invest = $derived(form.choice === INVEST); // belanja memakai investasi pemilik, bukan OPEX
  let ownerWay = $derived(opex ? 'Dibayar langsung oleh pemilik' : choice?.ownerSide ? 'Rekening pemilik' : ''); // uangnya tidak lewat dompet
  let bySide = $derived(form.ownerSide && !!ownerWay);
  let from = $derived(usable(row?.fromId).filter((p) => p.kind !== 'ota' || flow === 'pindah' || p.id === row?.fromId));
  let to = $derived(usable(row?.toId).filter((p) => p.kind !== 'ota' && !(flow === 'pindah' && p.id === form.fromId)));
  let ota = $derived(flow === 'pindah' ? (cash.pockets.find((p) => p.id === form.fromId && p.kind === 'ota') ?? null) : null);
  let pending = $derived(ota ? cash.pending.filter((b) => b.ota === ota.ota) : []);
  let picked = $derived(pending.filter((b) => form.bookingIds.includes(b.id)).reduce((n, b) => n + b.amount, 0));
  // Biaya yang ditambahkan ikut keluar dari asalnya, yang dipotong mengurangi yang diterima.
  let canAdd = $derived(flow !== 'masuk');
  let fee = $derived(form.hasFee ? (form.fee ?? 0) : 0);
  let added = $derived(form.feeAdded && canAdd);
  let sent = $derived((form.amount ?? 0) + (added ? fee : 0));
  let received = $derived(sent - fee);
  let source = $derived(bySide || flow === 'masuk' || (flow === 'keluar' && choice?.pocket === false) ? null : (cash.pockets.find((p) => p.id === form.fromId) ?? null));
  // Saldo pocket asal tanpa transaksi yang sedang diubah. Aturannya sama dengan checkBalance di server.
  let left = $derived(source ? source.balance - (row?.counted ? change(row, source.id) : 0) : 0);
  let over = $derived(!!source && form.doneOn >= cash.startedOn && form.amount && sent > left && !(row?.counted && row.fromId === source.id && sent <= row.amount) ? `Saldo ${source.name} cuma ${rupiah.format(left)}${added && fee ? ', belum cukup untuk nominal dan biayanya' : ''}.` : '');
  let auto = $derived(flow !== 'pindah' ? '' : ota ? `Disburse dari ${ota.ota}` : 'Pindah kas');
  let receiver = $derived(cash.owners.length > 0 && ['bagi:Pemilik', 'balik:Dana Pemilik'].includes(choice?.key)); // rekening tujuan, hanya informasi
  let shares = $derived(choice?.key === 'bagi:Manajemen' ? usable(row?.toId).filter((p) => p.forShare || p.id === row?.toId) : []); // dompet penampung jatah manajemen
  let taken = $derived(choice?.key === 'bagi:Manajemen' ? dueOf(cash, () => 'OTA') : null);
  let due = $derived(['setor', 'bagi'].includes(choice?.kind) && choice.category !== 'Manajemen' ? dueOf(cash, () => 'OTA') : null);
  let ownerLeft = $derived(held(cash, 'Dana Pemilik') + (row?.kind === 'keluar' && row.payer === 'Pemilik' && row.counted ? row.amount : 0));
  let ownFee = $derived(feeCost({ kind: flow === 'pindah' ? 'pindah' : opex ? 'keluar' : choice?.kind, category: choice?.category, payer: invest ? 'Pemilik' : form.payer, fee, feeAdded: added }));
  let result = $derived.by(() => {
    if (!fee || !form.amount || received <= 0) return '';
    const into = cash.pockets.find((p) => p.id === form.toId)?.name ?? 'dompet';
    const text = bySide ? `${flow === 'masuk' ? 'Diterima' : 'Dibayar'} pemilik ${rupiah.format(flow === 'masuk' ? received : sent)}.` : source ? `Keluar dari ${source.name} ${rupiah.format(sent)}, diterima ${rupiah.format(received)}.` : flow === 'masuk' ? `Masuk ke ${into} ${rupiah.format(received)}.` : `Total ${rupiah.format(sent)}.`;
    return `${text} ${ota ? 'Biayanya dicatat sebagai Potongan OTA.' : ownFee ? 'Biayanya dicatat sebagai Biaya Transfer di OPEX.' : ''}`;
  });
  let unpaid = $derived(cash.unpaid.find((b) => b.id === form.bookingId));

  function setFlow(key) {
    flow = key;
    form.choice = key === 'masuk' ? (cash.unpaid.length ? 'bayar' : '') : '';
    form.fromId = key === 'masuk' ? null : key === 'pindah' ? (cash.pockets.find((p) => p.kind === 'ota' && p.balance > 0)?.id ?? first('bank')) : first('kas');
    form.toId = first('bank', key === 'pindah' ? form.fromId : null);
    form.bookingIds = [];
    form.ownerSide = false;
    form.feeAdded = usualFee(key);
    errors = {};
    failure = '';
  }
  // Bank biasanya menagih biaya di atas nominal, OTA dan pembayaran masuk memotongnya.
  const usualFee = (key) => key === 'keluar' || (key === 'pindah' && cash.pockets.find((p) => p.id === form.fromId)?.kind !== 'ota');
  function setChoice() {
    form.ownerSide = false;
    if (receiver) form.accountId ??= (cash.owners.find((a) => a.main) ?? cash.owners[0]).id;
    if (form.choice === 'bagi:Manajemen') form.toId = cash.pockets.find((p) => p.forShare && p.active)?.id ?? null;
    else if (flow === 'keluar') form.toId = null;
    if (flow === 'masuk' && form.toId === null) form.toId = first('bank');
    if (flow === 'keluar' && form.fromId === null) form.fromId = first('kas');
  }
  function setFrom(id) {
    form.fromId = id;
    form.feeAdded = usualFee(flow);
    form.bookingIds = [];
    if (form.toId === id) form.toId = null;
  }
  function pick(id, on) {
    const old = picked;
    form.bookingIds = on ? [...form.bookingIds, id] : form.bookingIds.filter((x) => x !== id);
    if (!form.amount || form.amount === old) form.amount = picked || null; // nominal mengikuti pilihan sampai diketik sendiri
  }
  async function save(event) {
    event.preventDefault();
    if (saving || uploading) return;
    const body = { doneOn: form.doneOn, amount: sent, description: form.description, proof: form.proof, version: row?.version ?? 0, fee, feeAdded: added };
    const wrong = {};
    if (form.hasFee && !fee) wrong.fee = 'Isi biayanya, atau pilih Tidak.';
    else if (fee && form.amount && received <= 0) wrong.fee = 'Biaya harus lebih kecil dari nominalnya.';
    if (flow === 'pindah') {
      Object.assign(body, { fromId: form.fromId, toId: form.toId, description: form.description || auto });
      if (ota) {
        Object.assign(body, { kind: 'cair', bookingIds: form.bookingIds, other: sent - picked, received, fee: 0 }); // selisihnya jadi Potongan OTA
        if (form.amount && sent < picked) wrong.amount = `Lebih kecil dari booking yang dipilih, ${rupiah.format(picked)}. Potongannya diisi di biaya.`;
      } else body.kind = 'pindah';
      if (!form.amount) wrong.amount = 'Isi nominalnya.';
    } else if (opex) Object.assign(body, { kind: 'keluar', category: opex, fromId: bySide ? null : form.fromId, payer: form.payer, ownerSide: bySide });
    else if (choice) Object.assign(body, { kind: choice.kind, category: invest ? (row?.category ?? choice.category) : (choice.category ?? ''), payer: choice.payer ?? '', sender: extra ? form.sender : '', ownerSide: bySide, accountId: receiver ? form.accountId : null, fromId: flow === 'keluar' ? form.fromId : null, toId: (flow === 'masuk' && !bySide) || shares.length ? form.toId : null, bookingId: choice.kind === 'bayar' ? form.bookingId : null });
    else wrong.category = 'Pilih kategorinya.';
    if (over || Object.keys(wrong).length) {
      errors = wrong;
      failure = 'Belum tersimpan. Periksa isian yang ditandai.';
      stale = false;
      return;
    }
    saving = true;
    failure = '';
    const { status, data } = await api(row ? 'PUT' : 'POST', `/api/property/${property.id}/transaksi${row ? `/${row.id}` : ''}`, body);
    saving = false;
    if (status !== 200) {
      ({ failure, stale, errors } = explain(status, data));
      return;
    }
    errors = {};
    done = true;
    // Jenis, tanggal, kategori, dan pocket tetap, supaya beberapa catatan bisa diisi berurutan.
    Object.assign(form, { amount: null, hasFee: false, fee: null, description: '', sender: '', proof: null, bookingIds: [], bookingId: null });
    onSaved(data.cash, 'Transaksi tersimpan.', body.doneOn);
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}
{#snippet pockets(key, label, list, empty, onchange, side = '')}
  <label class="field"><span>{label}</span><select value={side && bySide ? 'pemilik' : form[key]} onchange={(e) => { const n = e.currentTarget.selectedIndex; const id = n ? (list[n - 1]?.id ?? null) : null; form.ownerSide = !!side && n > list.length; onchange ? onchange(id) : (form[key] = id); }} aria-invalid={errors[key] ? 'true' : undefined}>
    <option value={null}>{empty}</option>{#each list as p (p.id)}<option value={p.id}>{p.name}</option>{/each}{#if side}<option value="pemilik">{side}</option>{/if}</select>{#if key === 'fromId' && source}<small class="ok">Saldo {rupiah.format(left)}</small>{:else if side && bySide}<small class="ok">{flow === 'masuk' ? 'Menambah' : 'Mengurangi'} tagihan ke pemilik, saldo dompet tidak berubah</small>{/if}{@render wrong(key)}</label>
{/snippet}

<form class="vf quick" novalidate onsubmit={save}>
  <div class="flows">
    {#if row}<b>Ubah transaksi</b>{:else}<div role="group" aria-label="Jenis transaksi">{#each FLOWS as f (f.key)}<button type="button" class={flow === f.key ? 'on' : ''} aria-pressed={flow === f.key} onclick={() => setFlow(f.key)}>{f.label}</button>{/each}</div>{/if}
  </div>
  <div class="cells">
    <label class="field"><span>Tanggal</span><input type="date" bind:value={form.doneOn} aria-invalid={errors.doneOn ? 'true' : undefined} />{@render wrong('doneOn')}</label>
    {#if flow === 'pindah'}
      {@render pockets('fromId', 'Dari', from, 'Pilih dompet', setFrom)}
      {@render pockets('toId', 'Ke', to, 'Pilih dompet')}
    {:else}
      <label class="field"><span>Kategori</span><select bind:value={form.choice} onchange={setChoice} disabled={!!row && row.kind !== 'keluar'} aria-invalid={errors.category ? 'true' : undefined}>
        <option value="" disabled>Pilih kategori</option>
        {#if flow === 'masuk'}{#each ['Penyewaan', 'Dari pemilik', 'Lainnya'] as g (g)}{@const list = MONEY_IN.filter((c) => c.group === g && (c.kind !== 'bayar' || cash.unpaid.length))}{#if list.length}<optgroup label={g}>{#each list as c (c.key)}<option value={c.key}>{c.label}</option>{/each}</optgroup>{/if}{/each}
        {:else}
          <optgroup label="OPEX">{#each cash.categories as c (c)}<option value="opex:{c}">{c}</option>{/each}</optgroup>
          {#each ['Ke pemilik', 'Lainnya'] as g (g)}{@const list = MONEY_OUT.filter((c) => c.group === g && (!c.old || c.key === form.choice) && (row?.kind !== 'keluar' || c.key === INVEST))}{#if list.length}<optgroup label={g}>{#each list as c (c.key)}<option value={c.key}>{c.label}</option>{/each}</optgroup>{/if}{/each}
        {/if}</select>
        {#if choice?.kind.startsWith('titip_')}<small class="ok">{choice.category === 'Deposit Tamu' ? 'Masih dititipkan' : 'Sisa investasi'} {rupiah.format(held(cash, choice.category))}</small>{/if}
        {#if invest}<small class="ok">Bukan OPEX. Sisa investasi {rupiah.format(ownerLeft)}</small>{/if}
        {#if taken}<small class="ok">Belum dipindahkan {rupiah.format(Math.max(0, taken.earned - sharedTo(cash.rows.filter((r) => r.counted && r.id !== row?.id), 'Manajemen')))}</small>{/if}
        {#if due}<small class="ok">{due.amount > 0 ? `Tagihan ke pemilik ${rupiah.format(due.amount)}` : due.amount < 0 ? `Harus ditransfer ke pemilik ${rupiah.format(-due.amount)}` : 'Tidak ada tagihan'}</small>{/if}{@render wrong('category')}</label>
      {#if choice?.kind === 'bayar'}
        <label class="field"><span>Tamu</span><select bind:value={form.bookingId} onchange={() => (form.amount = unpaid?.amount ?? null)} aria-invalid={errors.bookingId ? 'true' : undefined}><option value={null} disabled>Pilih tamu</option>{#each cash.unpaid as b (b.id)}<option value={b.id}>{b.guest}, check-in {day(b.startOn)}</option>{/each}</select>
          {#if unpaid}<small class="ok">Kurang {rupiah.format(unpaid.amount)} dari {rupiah.format(unpaid.total)}</small>{/if}{@render wrong('bookingId')}</label>
      {/if}
      {#if choice?.pocket !== false}
        {#if flow === 'masuk'}{@render pockets('toId', 'Masuk ke', to, 'Pilih dompet', undefined, ownerWay)}
        {:else}{@render pockets('fromId', 'Dibayar dari', from, invest ? 'Langsung oleh pemilik, uang pribadi' : opex && form.payer !== OWN ? `Langsung oleh ${form.payer.toLowerCase()}` : 'Pilih dompet', undefined, ownerWay)}{/if}
        {#if shares.length}{@render pockets('toId', 'Masuk ke', shares, 'Pilih dompet')}{/if}
        {#if receiver}<label class="field"><span>Rekening tujuan</span><select bind:value={form.accountId} aria-invalid={errors.accountId ? 'true' : undefined}><option value={null}>Pilih rekening</option>{#if row?.accountId && !cash.owners.some((a) => a.id === row.accountId)}<option value={row.accountId}>{row.account} (sudah dihapus)</option>{/if}{#each cash.owners as a (a.id)}<option value={a.id}>{a.name}{a.main ? ' (utama)' : ''}</option>{/each}</select>{@render wrong('accountId')}</label>{/if}
      {/if}
    {/if}
    {#if extra}<label class="field"><span>Pengirim<em>&nbsp;(opsional)</em></span><input bind:value={form.sender} maxlength="120" autocomplete="off" placeholder="Nama di rekening pengirim" aria-invalid={errors.sender ? 'true' : undefined} />{@render wrong('sender')}</label>{/if}
    {#if opex}
      <label class="field"><span>Penanggung biaya</span><select bind:value={form.payer} aria-invalid={errors.payer ? 'true' : undefined}>{#each PAYERS as p (p)}<option value={p}>{p === OWN ? 'Kas property (OPEX)' : p}</option>{/each}</select>
        {#if form.payer !== OWN}<small class="ok">Bukan OPEX</small>{/if}{@render wrong('payer')}</label>
    {/if}
    <label class="field"><span>Nominal (Rp)</span><input value={form.amount ? thousands.format(form.amount) : ''} inputmode="numeric" autocomplete="off" aria-invalid={over || errors.amount || errors.other ? 'true' : undefined} oninput={(e) => (form.amount = readNumber(e.currentTarget))} />{#if over}<small class="wrong" role="alert">{over}</small>{:else}{@render wrong('amount')}{@render wrong('other')}{@render wrong('received')}{/if}</label>
    {#if choice?.pocket !== false}
      <div class="field"><span>Ada biaya?</span><div class="yesno" role="group" aria-label="Ada biaya?">{#each [[false, 'Tidak'], [true, 'Ya']] as [value, label] (label)}<button type="button" class={form.hasFee === value ? 'on' : ''} aria-pressed={form.hasFee === value} onclick={() => (form.hasFee = value)}>{label}</button>{/each}</div></div>
      {#if form.hasFee}
        <label class="field"><span>Biaya (Rp)</span><input value={form.fee ? thousands.format(form.fee) : ''} inputmode="numeric" autocomplete="off" aria-invalid={errors.fee ? 'true' : undefined} oninput={(e) => { form.fee = readNumber(e.currentTarget); errors = { ...errors, fee: undefined }; }} />{@render wrong('fee')}</label>
        <label class="field"><span>Cara potong</span><select value={added} disabled={!canAdd} onchange={(e) => (form.feeAdded = e.currentTarget.selectedIndex === 0)}><option value={true}>Ditambahkan</option><option value={false}>Dipotong</option></select></label>
      {/if}
    {/if}
    <label class="field wide"><span>Keterangan{#if opex !== 'Lainnya' && choice?.kind !== 'masuk'}<em>&nbsp;(opsional)</em>{/if}</span><input bind:value={form.description} maxlength="500" autocomplete="off" placeholder={auto || (opex ? 'Misalnya Voucher listrik 20 kWh' : '')} aria-invalid={errors.description ? 'true' : undefined} />{@render wrong('description')}</label>
    <div class="field"><span>{flow === 'keluar' ? 'Nota' : 'Bukti'}</span><PhotoPicker compact villaId={property.villaId} photos={form.proof ? [form.proof] : []} max={1} pdf {names} bind:busy={uploading} bind:failure={() => '', (m) => (failure = m || failure)} label="nota" text="Unggah" onNamed={(id, name) => (names[id] = name)} onChange={(files) => (form.proof = files[0] ?? null)} />{@render wrong('proof')}</div>
  </div>
  {#if result}<p class="result" role="status">{result}</p>{/if}
  {#if pending.length && !row}
    <details><summary>Tandai booking yang cair (opsional), {pending.length} menunggu</summary>
      <div class="pick">{#each pending as b (b.id)}<label><input type="checkbox" checked={form.bookingIds.includes(b.id)} onchange={(e) => pick(b.id, e.currentTarget.checked)} /><span>{b.guest || 'Tamu'}, check-in {day(b.startOn)}</span><b>{rupiah.format(b.amount)}</b></label>{/each}</div></details>
  {/if}
  <div class="end">
    <p role="alert">{#if failure}<span class="wrong">{failure}</span> {#if stale}<button type="button" class="link" onclick={onReload}>Muat data terbaru</button>{/if}{:else if uploading}Tunggu sampai nota selesai diunggah.{/if}</p>
    <button type="button" class="secondary" onclick={onCancel}>{done && !changed ? 'Selesai' : 'Batal'}</button>
    <button class="primary" disabled={saving || uploading || (row && !changed)}>Simpan</button>
  </div>
</form>

<style>
  .quick { padding: 16px 18px; background: #11181a; border: 1px solid #6b5a2b; border-radius: 12px; }
  .flows { margin-bottom: 14px; }
  .flows div { display: inline-flex; padding: 3px; background: #0b1011; border: 1px solid #3b4240; border-radius: 10px; }
  .flows button { min-height: 38px; padding: 0 18px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .flows button:hover { color: #f6f0e5; }
  .flows .on, .flows .on:hover { color: #211a0b; background: #cfa953; }
  .cells { display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 14px; }
  .wide { grid-column: span 2; }
  .yesno { display: flex; height: 46px; padding: 3px; background: #0c1110; border: 1px solid #766b4c; border-radius: 8px; }
  .yesno button { flex: 1; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 6px; }
  .yesno .on { color: #211a0b; background: #cfa953; }
  .result { margin-top: 14px; padding: 10px 14px; font-size: 14px; color: #e9ddbd; background: #221e12; border: 1px solid #6b5a2b; border-radius: 8px; }
  details { margin-top: 12px; font-size: 14px; }
  summary { width: fit-content; min-height: 32px; color: #ebcd88; cursor: pointer; }
  .pick { max-height: 240px; overflow-y: auto; }
  .pick label { display: flex; align-items: center; gap: 12px; min-height: 42px; border-bottom: 1px solid #2b3231; cursor: pointer; }
  .pick input { flex: none; width: 18px; height: 18px; margin: 0; accent-color: #d8ae52; }
  .pick span { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .pick b { font-weight: 600; font-variant-numeric: tabular-nums; }
  .end { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 10px; margin-top: 12px; }
  .end p { flex: 1 1 200px; font-size: 14px; color: #bdb8ab; }
  @media (max-width: 560px) { .cells { grid-template-columns: 1fr 1fr; } .flows div { display: flex; } .flows button { flex: 1; padding: 0 6px; } }
</style>
