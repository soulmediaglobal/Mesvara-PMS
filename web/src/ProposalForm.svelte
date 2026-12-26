<script>
  import { untrack } from 'svelte';
  import PhotoPicker from './PhotoPicker.svelte';
  import StageActions from './StageActions.svelte';
  import Absent from './Absent.svelte';
  import { STAGES, absentOf, api, minute, problem, readNumber, rupiah, thousands } from './shared.js';

  let { id, villa, options, dirty = $bindable(false), onSaved, onReload } = $props();

  const STATUS = [['ada', 'Sudah ada'], ['owner', 'Owner beli sendiri'], ['manajemen', 'Kita belikan']];
  const ACTUAL = [...STATUS, ['batal', 'Tidak jadi']];
  const label = (status) => ACTUAL.find(([value]) => value === status)?.[1] ?? '';
  const ITEM = { id: null, name: '', qty: null, price: null, status: '', note: '', extra: false,
    actualStatus: '', actualQty: null, actualPrice: null, receipt: null };
  const TRANSFER = { id: null, sentOn: '', amount: null, sender: '', bank: '', accountNumber: '', accountHolder: '', proof: null };

  let nextKey = 0;
  const row = (blank, data) => ({ ...blank, ...data, key: nextKey++ });
  const pick = (blank, r) => Object.fromEntries(Object.keys(blank).map((k) => [k, typeof r[k] === 'string' ? r[k].trim() : r[k]]));
  const isEmpty = (blank, r) => Object.keys(blank).every((k) => k === 'id' || k === 'extra' || r[k] === null || r[k] === '' || !String(r[k]).trim());
  const itemRow = (data) => ({ ...row(ITEM, data), busy: false, problem: '' });
  const toForm = (p, from = villa) => ({
    items: p.items.length ? p.items.map(itemRow) : [itemRow()],
    transfers: p.transfers.map((t) => ({ ...row(TRANSFER, t), busy: false })),
    absent: absentOf(from, 3),
  });
  // Baris kosong tetap dikirim supaya pesan salahnya kembali ke baris yang benar. Server yang membuangnya.
  const toData = (f) => ({ items: f.items.map((i) => pick(ITEM, i)), transfers: f.transfers.map((t) => pick(TRANSFER, t)) });
  function fingerprint(f) {
    const d = toData(f);
    return JSON.stringify({ items: d.items.filter((i) => !isEmpty(ITEM, i)), transfers: d.transfers.filter((t) => !isEmpty(TRANSFER, t)), absent: f.absent });
  }

  let form = $state(untrack(() => toForm(villa.proposal)));
  let saved = $state(untrack(() => fingerprint(form)));
  let errors = $state.raw({});
  let failure = $state('');
  let message = $state('');
  let saving = $state(false);
  let stale = $state(false);
  let element = $state();

  let changed = $derived(fingerprint(form) !== saved);
  $effect(() => {
    dirty = changed;
  });
  $effect(() => () => (dirty = false));

  let items = $derived(form.items.filter((i) => !isEmpty(ITEM, i)));
  let transfers = $derived(form.transfers.filter((t) => !isEmpty(TRANSFER, t)));
  let uploading = $derived([...form.transfers, ...form.items].some((x) => x.busy));

  // Estimasi yang sudah disimpan jadi patokan. Setelah itu yang diisi adalah aktualnya.
  let locked = $derived(!!villa.proposal.lockedAt);
  let planned = $derived(items.filter((i) => !i.extra));

  const cost = (i) => (i.status === 'ada' ? 0 : (i.qty ?? 0) * (i.price ?? 0));
  const sum = (list, value) => list.reduce((total, x) => total + value(x), 0);
  const byStatus = (status) => sum(planned.filter((i) => i.status === status), cost);
  let undecided = $derived(byStatus(''));
  let estimate = $derived(sum(planned, cost));

  const buys = (status) => status === 'owner' || status === 'manajemen';
  const actualCost = (i) => (i.actualQty ?? 0) * (i.actualPrice ?? 0);
  // Perkiraan terkini satu barang: aktual kalau harganya sudah ada, kalau belum memakai estimasi.
  function current(i) {
    if (!i.actualStatus) return { status: i.status, cost: cost(i) };
    if (!buys(i.actualStatus)) return { status: i.actualStatus, cost: 0 };
    return { status: i.actualStatus, cost: actualCost(i) || cost(i) };
  }
  const nowBy = (status) => sum(items.map(current).filter((c) => c.status === status), (c) => c.cost);
  let byOwner = $derived(locked ? nowBy('owner') : byStatus('owner'));
  let byUs = $derived(locked ? nowBy('manajemen') : byStatus('manajemen'));
  let projected = $derived(byOwner + byUs);

  // Yang masih kurang dari aktual satu barang. Tidak menghalangi apa pun, hanya pengingat.
  function pending(i) {
    if (!i.actualStatus) return [];
    if (!buys(i.actualStatus)) return [];
    return [!i.actualQty && 'jumlah', !i.actualPrice && 'harga', i.receipt === null && 'nota'].filter(Boolean);
  }
  // Selisih aktual terhadap estimasi. null: aktualnya belum cukup untuk dihitung.
  function difference(i) {
    if (!i.actualStatus || (buys(i.actualStatus) && !actualCost(i))) return null;
    return (buys(i.actualStatus) ? actualCost(i) : 0) - (i.extra ? 0 : cost(i));
  }
  const signed = (n) => (n > 0 ? '+' : n < 0 ? '−' : '') + thousands.format(Math.abs(n));
  let compared = $derived(items.filter((i) => difference(i) !== null));
  let actualTotal = $derived(sum(compared, (i) => (buys(i.actualStatus) ? actualCost(i) : 0)));
  let finished = $derived(items.filter((i) => i.actualStatus && !pending(i).length).length);
  function setActual(i, status) {
    i.actualStatus = status;
    if (buys(status) && i.actualQty === null) i.actualQty = i.qty;
  }
  let received = $derived(sum(transfers, (t) => t.amount ?? 0));
  let gap = $derived(received - byUs);

  let missingEstimate = $derived.by(() => {
    const list = [];
    if (!planned.length) list.push('minimal satu kebutuhan');
    if (items.some((i) => !i.name.trim())) list.push('nama barang');
    if (planned.some((i) => !i.qty)) list.push('jumlah barang');
    if (planned.some((i) => !i.price && i.status !== 'ada')) list.push('harga satuan');
    if (planned.some((i) => !i.status)) list.push('status barang');
    return list;
  });
  let missing = $derived.by(() => {
    const list = locked ? [...missingEstimate] : villa.form.running && form.absent.length ? [] : ['estimasi, lalu klik Simpan Estimasi'];
    if (transfers.some((t) => Object.keys(TRANSFER).some((k) => k !== 'id' && (t[k] === null || !String(t[k]).trim())))) list.push('data transfer yang belum lengkap');
    return list;
  });

  let accounts = $derived.by(() => {
    const seen = new Map();
    const typed = transfers.filter((t) => t.bank && t.accountNumber.trim() && t.accountHolder.trim())
      .map((t) => ({ bank: t.bank, number: t.accountNumber.replace(/[\s.-]/g, ''), holder: t.accountHolder.trim() }));
    for (const a of [...options.accounts, ...typed]) seen.set(`${a.bank} ${a.number} a.n. ${a.holder}`, a);
    return [...seen];
  });
  function fillAccount(t, input) {
    const account = accounts.find(([name]) => name === input.value)?.[1];
    input.value = '';
    if (account) Object.assign(t, { bank: account.bank, accountNumber: account.number, accountHolder: account.holder });
  }

  function removeItem(item) {
    if (item.actualStatus && !confirm(`Hapus ${item.name.trim() || 'barang ini'} beserta data aktualnya?`)) return;
    form.items = form.items.filter((i) => i.key !== item.key);
    errors = {};
  }
  function removeTransfer(t, n) {
    if (!isEmpty(TRANSFER, t) && !confirm(`Hapus catatan transfer ${n}${t.amount ? ` sebesar ${rupiah.format(t.amount)}` : ''}?`)) return;
    form.transfers = form.transfers.filter((x) => x.key !== t.key);
    errors = {};
  }

  // Excel dibaca server, ditampilkan dulu, lalu ditambahkan ke daftar kalau staf setuju.
  let reading = $state(false);
  let excelError = $state('');
  let preview = $state.raw(null);
  let skipSame = $state(true);
  let names = $derived(new Set(items.map((i) => i.name.trim().toLowerCase()).filter(Boolean)));
  let same = $derived(preview ? preview.items.filter((i) => names.has(i.name.toLowerCase())).length : 0);
  let incoming = $derived(preview ? preview.items.filter((i) => !(skipSame && names.has(i.name.toLowerCase()))) : []);

  async function readExcel(event) {
    const input = event.currentTarget;
    const file = input.files[0];
    input.value = '';
    if (!file || reading) return;
    reading = true;
    excelError = '';
    preview = null;
    skipSame = true;
    try {
      const res = await fetch('/api/kebutuhan/baca', { method: 'POST', body: file, headers: { 'Content-Type': 'application/octet-stream' } });
      const data = await res.json().catch(() => ({}));
      if (res.ok) preview = { name: file.name, items: data.items };
      else excelError = [413, 422].includes(res.status) ? data.error : problem(res.status);
    } catch {
      excelError = problem(0);
    }
    reading = false;
  }
  function addPreview() {
    form.items = [...form.items.filter((i) => !isEmpty(ITEM, i)), ...incoming.map(({ name, qty, price, status, note }) => itemRow({ name, qty, price, status, note }))];
    preview = null;
    errors = {};
  }

  // action: '' simpan biasa, 'lock' simpan estimasi, 'unlock' ubah estimasi, 'advance' lanjut tahap.
  async function save(action, finishedOn) {
    if (saving || uploading) return;
    saving = true;
    failure = message = '';
    errors = {};
    const { status, data } = await api('PUT', `/api/villa/${id}/proposal`, { proposal: toData(form), absent: form.absent, finishedOn, version: villa.version, [action || 'draft']: true });
    saving = false;
    if (status === 200) {
      form = toForm(data.proposal, data); // tanda "Belum ada" yang sudah lengkap dilepas server
      saved = fingerprint(form);
      stale = false;
      message = { lock: 'Estimasi tersimpan. Aktual bisa mulai diisi.', unlock: 'Estimasi terbuka lagi. Klik Simpan Estimasi kalau sudah selesai diubah.' }[action] ?? 'Tersimpan.';
      onSaved(data, action === 'advance' ? `Tersimpan. Lanjut ke tahap ${STAGES[data.stage - 1].label}.` : '');
    } else if (status === 422) {
      errors = data.fields;
      failure = `Belum tersimpan. ${errors.form ?? errors.finishedOn ?? 'Periksa isian yang ditandai.'}`;
      requestAnimationFrame(() => element?.querySelector('[aria-invalid="true"]')?.focus());
    } else if (status === 409) {
      stale = true;
      failure = 'Belum tersimpan. Data ini sudah diubah dari tempat lain.';
    } else {
      failure = `Belum tersimpan. ${problem(status)}`;
    }
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}

{#snippet comparison(i, n, bought, gap)}
  <div class="line">
    <div class="name">
      {#if i.extra}
        <div class="field"><input bind:value={i.name} aria-label="Nama barang baru" placeholder="Nama barang" autocomplete="off" aria-invalid={errors[`items.${n}.name`] ? 'true' : undefined} />{@render wrong(`items.${n}.name`)}</div>
        <button type="button" class="link" disabled={i.busy} onclick={() => removeItem(i)}>Hapus</button>
      {:else}
        <h3>{i.name}</h3>{#if i.note}<small>{i.note}</small>{/if}
      {/if}
    </div>
    <div class="est">
      <b>Estimasi</b>
      {#if i.extra}
        <p class="none">Tidak ada di estimasi</p>
      {:else}
        <div class="field"><input value={label(i.status)} aria-label="Status estimasi {i.name}" disabled /></div>
        <div class="field"><input class="num" value={thousands.format(i.qty)} aria-label="Jumlah estimasi {i.name}" disabled /></div>
        <div class="field"><input class="num" value={i.price === null ? '-' : thousands.format(i.price)} aria-label="Harga estimasi {i.name}" disabled /></div>
        <small class="num sub">{i.status === 'ada' ? 'Tidak beli' : `= ${rupiah.format(cost(i))}`}</small>
      {/if}
    </div>
    <div class="act">
      <b>Aktual</b>
      <div class="field"><select value={i.actualStatus} aria-label="Status akhir {i.name || 'barang baru'}" onchange={(e) => setActual(i, e.currentTarget.value)} aria-invalid={errors[`items.${n}.actualStatus`] ? 'true' : undefined}>
        <option value="">Belum</option>
        {#each ACTUAL as [value, text] (value)}<option {value}>{text}</option>{/each}
      </select></div>
      <div class="field"><input class="num" value={bought && i.actualQty !== null ? thousands.format(i.actualQty) : ''} placeholder={bought ? '' : '-'} disabled={!bought} aria-label="Jumlah aktual {i.name}" inputmode="numeric"
        autocomplete="off" aria-invalid={errors[`items.${n}.actualQty`] ? 'true' : undefined} oninput={(e) => (i.actualQty = readNumber(e.currentTarget))} /></div>
      <div class="field"><input class="num" value={bought && i.actualPrice !== null ? thousands.format(i.actualPrice) : ''} placeholder={bought ? '' : '-'} disabled={!bought} aria-label="Harga aktual {i.name}" inputmode="numeric"
        autocomplete="off" aria-invalid={errors[`items.${n}.actualPrice`] ? 'true' : undefined} oninput={(e) => (i.actualPrice = readNumber(e.currentTarget))} /></div>
      <PhotoPicker compact villaId={id} photos={!bought || i.receipt === null ? [] : [i.receipt]} max={1} disabled={!bought} bind:busy={i.busy} bind:failure={i.problem}
        label="nota {i.name || 'barang baru'}" text="Unggah nota" onChange={(list) => (i.receipt = list[0] ?? null)} />
      <small class="num sub">
        {#if bought && actualCost(i)}= {rupiah.format(actualCost(i))}{:else if i.actualStatus && !bought}Tidak beli{/if}
        {#if pending(i).length}<span class="wrong">Belum ada {pending(i).join(', ')}</span>{/if}
      </small>
      {#each ['actualStatus', 'actualQty', 'actualPrice', 'receipt'] as key (key)}{@render wrong(`items.${n}.${key}`)}{/each}
      {#if i.problem}<small class="wrong" role="alert">{i.problem}</small>{/if}
    </div>
    <div class="gap num"><b>Selisih</b><span class={{ over: gap > 0, under: gap < 0 }}>{gap === null ? '-' : signed(gap)}</span></div>
  </div>
{/snippet}

<form class="panel" novalidate bind:this={element} onsubmit={(e) => { e.preventDefault(); save(''); }}>
  <h2>{STAGES[2].label}</h2>
  <p class="hint">
    {#if locked}Estimasi sudah disimpan. Isi aktual tiap barang setelah beres, bisa kapan saja walau property sudah lanjut ke tahap berikutnya.
    {:else}Isi estimasinya dulu, lalu klik Simpan Estimasi. Setelah itu aktual tiap barang bisa diisi.{/if}
  </p>
  {#if !locked}<Absent {villa} stage={3} marks={form.absent} onChange={(marks) => { form.absent = marks; }} />{/if}

  <fieldset>
    <legend>Daftar Kebutuhan</legend>
    {#if locked}
      <div class="lock">
        <p>Estimasi disimpan {minute(villa.proposal.lockedAt)}. Aktual lengkap {finished} dari {items.length} barang.</p>
        <button type="button" class="link" disabled={saving || uploading} onclick={() => save('unlock')}>Ubah Estimasi</button>
      </div>
      <div class="compare">
        <div class="line heads" aria-hidden="true">
          <span>Barang</span>
          <div class="est"><b>Estimasi (terkunci)</b><span>Status</span><span class="num">Jml</span><span class="num">Harga satuan</span></div>
          <div class="act"><b>Aktual</b><span>Status</span><span class="num">Jml</span><span class="num">Harga satuan</span><span>Nota</span></div>
          <span class="num">Selisih (Rp)</span>
        </div>
        {#each form.items as i, n (i.key)}
          {@render comparison(i, n, buys(i.actualStatus), difference(i))}
        {/each}
        <div class="line totals">
          <strong>Total</strong>
          <div class="est"><small>Estimasi</small><strong class="num">{rupiah.format(estimate)}</strong></div>
          <div class="act"><small>Aktual, {compared.length} dari {items.length} barang</small><strong class="num">{rupiah.format(actualTotal)}</strong></div>
          <div class="gap num"><small>Selisih</small><strong class={{ over: sum(compared, difference) > 0 }}>{compared.length ? signed(sum(compared, difference)) : '-'}</strong></div>
        </div>
      </div>
      <button type="button" class="small" onclick={() => form.items.push(itemRow({ extra: true }))}>+ Tambah barang di aktual</button>
      <p class="hint">Total selisih hanya menghitung {compared.length} barang yang aktualnya sudah terisi, jadi belum tentu sama dengan estimasi dikurangi aktual.</p>

      <dl>
        <div><dt>Owner beli sendiri</dt><dd>{rupiah.format(byOwner)}</dd></div>
        <div><dt>Kita belikan</dt><dd>{rupiah.format(byUs)}</dd></div>
        <div class="grand"><dt>Perkiraan terkini</dt><dd>{rupiah.format(projected)}</dd></div>
      </dl>
      <p class="hint right">Memakai harga aktual kalau sudah diisi, selain itu memakai estimasi.</p>
    {:else}
    <div class="excel">
      <a class="small" href="/api/kebutuhan/format" download>Unduh format Excel</a>
      <label class="small file">
        <input type="file" accept=".xlsx" disabled={reading} onchange={readExcel} />
        <span role="status">{reading ? 'Membaca file…' : 'Unggah Excel'}</span>
      </label>
      <p>Unggahan harus memakai format ini. Isinya tampil dulu untuk dicek.</p>
    </div>
    {#if excelError}<p class="wrong" role="alert">{excelError}</p>{/if}

    {#if preview}
      <div class="row preview">
        <h3>{preview.items.length} baris dari {preview.name}</h3>
        <div class="scroll">
          <table>
            <thead><tr><th>Baris</th><th>Barang atau biaya</th><th class="num">Jumlah</th><th class="num">Harga satuan</th><th>Status</th><th>Perlu dicek</th></tr></thead>
            <tbody>
              {#each preview.items as i (i.row)}
                <tr class={{ skipped: !incoming.includes(i) }}>
                  <td>{i.row}</td><td>{i.name || '-'}</td>
                  <td class="num">{i.qty === null ? '-' : thousands.format(i.qty)}</td>
                  <td class="num">{i.price === null ? '-' : thousands.format(i.price)}</td>
                  <td>{STATUS.find(([v]) => v === i.status)?.[1] ?? '-'}</td>
                  <td class="wrong">{i.problems.join('. ')}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        {#if same}<label class="same"><input type="checkbox" bind:checked={skipSame} /> Lewati {same} baris yang namanya sudah ada di daftar</label>{/if}
        <p class="hint">Baris ditambahkan ke daftar, tidak menimpa yang sudah ada. Yang perlu dicek bisa dilengkapi setelah masuk daftar.</p>
        <div class="buttons">
          <button type="button" class="small" disabled={!incoming.length} onclick={addPreview}>Tambahkan {incoming.length} baris</button>
          <button type="button" class="link" onclick={() => (preview = null)}>Batal</button>
        </div>
      </div>
    {/if}

    <div class="items">
      <div class="labels" aria-hidden="true"><span>Barang atau biaya</span><span>Jumlah</span><span>Harga satuan (Rp)</span><span>Status</span><span class="num">Total</span><span></span></div>
      {#each form.items as i, n (i.key)}
        {#if !i.extra}
        <div class="item">
          <div class="field what">
            <input bind:value={i.name} aria-label="Nama barang {n + 1}" placeholder="Nama barang atau biaya" autocomplete="off" aria-invalid={errors[`items.${n}.name`] ? 'true' : undefined} />
            <input class="memo" bind:value={i.note} aria-label="Catatan barang {n + 1}" placeholder="Catatan (opsional)" autocomplete="off" aria-invalid={errors[`items.${n}.note`] ? 'true' : undefined} />
            {@render wrong(`items.${n}.name`)}{@render wrong(`items.${n}.note`)}
          </div>
          <div class="field qty">
            <input value={i.qty === null ? '' : thousands.format(i.qty)} aria-label="Jumlah barang {n + 1}" placeholder="Jumlah" inputmode="numeric" autocomplete="off"
              aria-invalid={errors[`items.${n}.qty`] ? 'true' : undefined} oninput={(e) => (i.qty = readNumber(e.currentTarget))} />
            {@render wrong(`items.${n}.qty`)}
          </div>
          <div class="field price">
            <input value={i.price === null || i.status === 'ada' ? '' : thousands.format(i.price)} aria-label="Harga satuan barang {n + 1}" inputmode="numeric" autocomplete="off"
              placeholder={i.status === 'ada' ? 'Tidak perlu' : 'Harga satuan'} disabled={i.status === 'ada'}
              aria-invalid={errors[`items.${n}.price`] ? 'true' : undefined} oninput={(e) => (i.price = readNumber(e.currentTarget))} />
            {@render wrong(`items.${n}.price`)}
          </div>
          <div class="field state">
            <select bind:value={i.status} aria-label="Status barang {n + 1}" aria-invalid={errors[`items.${n}.status`] ? 'true' : undefined}>
              <option value="">Pilih status</option>
              {#each STATUS as [value, label] (value)}<option {value}>{label}</option>{/each}
            </select>
            {@render wrong(`items.${n}.status`)}
          </div>
          <span class="num sum">{cost(i) ? rupiah.format(cost(i)) : '-'}</span>
          <button type="button" class="remove" aria-label="Hapus barang {n + 1}" onclick={() => removeItem(i)}>
            <svg width="16" height="16" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" aria-hidden="true"><path d="m3 3 8 8M11 3l-8 8" /></svg>
          </button>
        </div>
        {/if}
      {/each}
    </div>
    {@render wrong('items')}
    <button type="button" class="small" onclick={() => form.items.push(itemRow())}>+ Tambah barang</button>

    <dl>
      <div><dt>Owner beli sendiri</dt><dd>{rupiah.format(byOwner)}</dd></div>
      <div><dt>Kita belikan</dt><dd>{rupiah.format(byUs)}</dd></div>
      {#if undecided}<div><dt>Belum ada status</dt><dd>{rupiah.format(undecided)}</dd></div>{/if}
      <div class="grand"><dt>Total estimasi modal awal</dt><dd>{rupiah.format(estimate)}</dd></div>
    </dl>
      <div class="finish">
        <p>
          {#if missingEstimate.length}Sebelum menyimpan estimasi, lengkapi: {missingEstimate.join(', ')}.
          {:else}Setelah disimpan, estimasi terkunci sebagai patokan. Masih bisa diubah lewat Ubah Estimasi.{/if}
          {#if items.some((i) => i.actualStatus)}Data aktual yang sudah diisi tetap tersimpan.{/if}
        </p>
        <button type="button" class="primary" disabled={saving || uploading || missingEstimate.length > 0} onclick={() => save('lock')}>Simpan Estimasi</button>
      </div>
    {/if}
  </fieldset>

  <fieldset>
    <legend>Dana Masuk dari Owner</legend>
    <p class="hint intro">Untuk barang yang kita belikan, owner transfer dulu. Catat setiap transfer satu per satu.{locked ? ' Dana yang dibutuhkan ikut berubah mengikuti aktual.' : ''}</p>
    <dl class="fund">
      <div><dt>Dibutuhkan</dt><dd>{rupiah.format(byUs)}</dd></div>
      <div><dt>Sudah masuk</dt><dd>{rupiah.format(received)}</dd></div>
      <div class={{ short: gap < 0 }}><dt>{gap < 0 ? 'Kurang' : gap > 0 ? 'Lebih' : 'Selisih'}</dt><dd>{rupiah.format(Math.abs(gap))}</dd></div>
    </dl>

    {#each form.transfers as t, n (t.key)}
      <div class="row">
        <div class="title"><h3>Transfer {n + 1}</h3><button type="button" class="link" disabled={t.busy} onclick={() => removeTransfer(t, n + 1)}>Hapus transfer</button></div>
        <div class="grid three">
          <label class="field"><span>Tanggal transfer</span><input type="date" bind:value={t.sentOn} aria-invalid={errors[`transfers.${n}.sentOn`] ? 'true' : undefined} />{@render wrong(`transfers.${n}.sentOn`)}</label>
          <label class="field"><span>Nominal (Rp)</span>
            <input value={t.amount === null ? '' : thousands.format(t.amount)} inputmode="numeric" autocomplete="off" aria-invalid={errors[`transfers.${n}.amount`] ? 'true' : undefined}
              oninput={(e) => (t.amount = readNumber(e.currentTarget))} />{@render wrong(`transfers.${n}.amount`)}</label>
          <label class="field"><span>Nama pengirim</span><input bind:value={t.sender} autocomplete="off" aria-invalid={errors[`transfers.${n}.sender`] ? 'true' : undefined} />{@render wrong(`transfers.${n}.sender`)}</label>
        </div>
        <div class="to">
          <h4>Rekening tujuan</h4>
          {#if accounts.length}
            <label class="field"><span class="hidden">Pakai rekening tersimpan</span>
              <select value="" onchange={(e) => fillAccount(t, e.currentTarget)}>
                <option value="">Pakai rekening tersimpan</option>
                {#each accounts as [name] (name)}<option>{name}</option>{/each}
              </select>
            </label>
          {/if}
        </div>
        <div class="grid three">
          <label class="field"><span>Nama bank</span>
            <select bind:value={t.bank} aria-invalid={errors[`transfers.${n}.bank`] ? 'true' : undefined}>
              <option value="">Pilih bank</option>
              {#each options.banks as bank (bank)}<option>{bank}</option>{/each}
            </select>{@render wrong(`transfers.${n}.bank`)}</label>
          <label class="field"><span>Nomor rekening</span><input bind:value={t.accountNumber} inputmode="numeric" autocomplete="off" aria-invalid={errors[`transfers.${n}.accountNumber`] ? 'true' : undefined} />{@render wrong(`transfers.${n}.accountNumber`)}</label>
          <label class="field"><span>Nama pemilik rekening</span><input bind:value={t.accountHolder} autocomplete="off" aria-invalid={errors[`transfers.${n}.accountHolder`] ? 'true' : undefined} />{@render wrong(`transfers.${n}.accountHolder`)}</label>
        </div>
        <div class="proof">
          <PhotoPicker villaId={id} photos={t.proof === null ? [] : [t.proof]} max={1} bind:busy={t.busy} label="bukti transfer {n + 1}" text="+ Bukti transfer"
            onChange={(list) => (t.proof = list[0] ?? null)} />
          {@render wrong(`transfers.${n}.proof`)}
        </div>
      </div>
    {/each}
    <button type="button" class="small" onclick={() => form.transfers.push({ ...row(TRANSFER), busy: false })}>+ Tambah transfer</button>
  </fieldset>

  <StageActions number={3} {villa} {changed} {saving} {uploading} {message} {failure} {stale} {missing} {onReload} onAdvance={(on) => save('advance', on)}
    touched={villa.proposal.items.length > 0 || villa.proposal.transfers.length > 0} />
</form>

<style>
  h3 { margin: 0; font-size: 15px; font-weight: 600; }
  h4 { margin: 0; font-size: 13px; font-weight: 600; color: #bdb8ab; }
  .num { text-align: right; font-variant-numeric: tabular-nums; }
  .hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }

  .excel { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 12px; margin-bottom: 16px; }
  .excel .small { display: inline-flex; align-items: center; }
  .excel .small:hover { background: rgb(216 174 82 / 0.1); }
  .excel p { flex: 1 1 260px; font-size: 13px; color: #bdb8ab; }
  .file { position: relative; cursor: pointer; }
  .file input { position: absolute; inset: 0; width: 100%; opacity: 0; cursor: pointer; }
  .file input::file-selector-button { cursor: pointer; }
  .file:focus-within { outline: 2px solid #ebcd88; outline-offset: 2px; }
  fieldset > .wrong { margin-bottom: 14px; }

  .preview { border-color: #766b4c; }
  .preview .same { margin: 12px 0 0; }
  .scroll { max-height: 360px; margin-top: 12px; overflow: auto; }
  table { width: 100%; min-width: 640px; border-collapse: collapse; font-size: 14px; }
  th { position: sticky; top: 0; padding: 8px 10px; font-size: 13px; font-weight: 600; text-align: left; color: #ebcd88; background: #171c1b; }
  th.num { text-align: right; }
  td { padding: 8px 10px; border-top: 1px solid #2f2c1e; overflow-wrap: anywhere; }
  .skipped td { opacity: 0.45; }
  .buttons { display: flex; align-items: center; gap: 18px; margin-top: 12px; }

  .items { container-type: inline-size; margin-bottom: 14px; }
  .labels, .item { display: grid; grid-template-columns: minmax(170px, 1fr) 84px 142px 178px 122px 40px; gap: 10px; }
  .labels { padding-bottom: 8px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .item { align-items: start; padding: 10px 0; border-top: 1px solid #2f2c1e; }
  .item .field { gap: 6px; }
  .item .memo { height: 36px; font-size: 14px; border-color: #3a372a; }
  .item .qty input, .item .price input { text-align: right; }
  .sum { padding-top: 12px; font-size: 14px; }
  .remove { display: grid; place-items: center; width: 40px; height: 46px; color: #aaa599; border-radius: 8px; }
  .remove:hover { color: #ffb499; }

  dl { display: grid; gap: 8px; max-width: 440px; margin: 20px 0 0 auto; font-size: 15px; }
  dl div { display: flex; justify-content: space-between; gap: 16px; }
  dt { color: #bdb8ab; }
  dd { margin: 0; font-weight: 600; font-variant-numeric: tabular-nums; }
  .grand { padding-top: 10px; border-top: 1px solid #3f3922; }
  .grand dt { color: #f6f0e5; }
  .grand dd { font-size: 18px; color: #ebcd88; }

  .lock { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 20px; margin-bottom: 14px; font-size: 14px; color: #e9ddbd; }
  .compare { container-type: inline-size; margin-bottom: 14px; }
  .line { display: grid; grid-template-columns: minmax(90px, 1fr) 288px 410px 80px; gap: 12px; align-items: start; padding: 12px 0; border-top: 1px solid #2f2c1e; }
  .est { display: grid; grid-template-columns: 138px 48px 86px; gap: 6px 8px; align-items: start; }
  .act { display: grid; grid-template-columns: 158px 54px 98px 76px; gap: 6px 8px; align-items: start; }
  .line .field :is(input, select) { padding: 0 9px; font-size: 14px; }
  .act select { padding-right: 28px; background-position: right 9px center; }
  .line b { display: none; font-size: 13px; font-weight: 600; color: #ebcd88; }
  .name { min-width: 0; padding-top: 11px; overflow-wrap: anywhere; }
  .name h3 { font-size: 14px; line-height: 1.4; }
  .name small, .line .sub { font-size: 13px; color: #bdb8ab; }
  .name:has(input) { padding-top: 0; }
  .name .link { min-height: 32px; font-size: 13px; }
  .est .sub { grid-column: 1 / -1; }
  .act .sub { display: flex; flex-wrap: wrap-reverse; justify-content: space-between; gap: 2px 10px; grid-column: 1 / 4; }
  .act .sub:not(:has(.wrong)) { justify-content: flex-end; }
  .act > .wrong { grid-column: 1 / -1; }
  .none { grid-column: 1 / -1; display: grid; place-items: center; height: 46px; font-size: 13px; color: #9d9a91; border: 1px dashed #3a372a; border-radius: 8px; }
  .gap span { display: block; padding-top: 13px; font-size: 14px; }
  .over { color: #ffb499; }
  .under { color: #ebcd88; }
  .heads { padding: 0 0 10px; font-size: 13px; color: #bdb8ab; border-top: 0; align-items: end; }
  .heads b { display: block; grid-column: 1 / -1; font-size: 14px; }
  .totals { align-items: center; padding-top: 14px; border-top: 1px solid #766b4c; }
  .totals .est, .totals .act { grid-template-columns: 1fr auto; align-items: baseline; }
  .totals .act { padding-right: 84px; }
  .totals small { font-size: 13px; color: #bdb8ab; }
  .totals .gap small { display: none; }
  .totals strong { font-size: 15px; white-space: nowrap; }

  @container (max-width: 880px) {
    .heads { display: none; }
    .line { grid-template-columns: minmax(0, 5fr) minmax(0, 6fr); gap: 10px 20px; padding: 16px 0; }
    .line > :is(.name, strong) { grid-column: 1 / -1; padding: 0; }
    .name:has(input) { display: flex; align-items: center; gap: 14px; }
    .name .field { flex: 1; }
    .line b { display: block; grid-column: 1 / -1; }
    .est, .act { grid-template-columns: minmax(0, 1fr) minmax(0, 2fr); }
    .act { grid-template-columns: minmax(0, 1fr) minmax(0, 2fr) 76px; }
    .est > .field:nth-of-type(1), .act > .field:nth-of-type(1) { grid-column: 1 / -1; }
    .act .sub { grid-column: 1 / -1; }
    .totals .act { padding-right: 0; }
    .gap { display: flex; justify-content: space-between; grid-column: 1 / -1; align-items: baseline; }
    .gap b { display: block; }
    .gap span { padding: 0; }
    .totals .gap small { display: block; }
  }
  @container (max-width: 520px) {
    .line { grid-template-columns: minmax(0, 1fr); }
  }
  .right { text-align: right; }
  .finish { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 12px 20px; margin-top: 20px; }
  .finish p { flex: 1 1 280px; font-size: 14px; color: #bdb8ab; }

  .intro { margin: -8px 0 14px; }
  .fund { grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); max-width: none; margin: 0 0 16px; padding: 14px 16px; background: rgb(255 255 255 / 0.02); border: 1px solid #2f2c1e; border-radius: 10px; }
  .fund div { display: grid; gap: 2px; }
  .fund dt { font-size: 13px; }
  .fund dd { font-size: 18px; }
  .short dd { color: #ffb499; }
  .title { display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px; }
  .to { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; margin: 18px 0 10px; }
  .to .field { flex: 0 1 340px; }
  .to select { height: 40px; font-size: 14px; }
  .proof { margin-top: 16px; }

  @container (max-width: 760px) {
    .labels { display: none; }
    .item { grid-template-columns: 1fr 1fr 40px; padding: 16px 0; }
    .what { grid-column: 1 / 3; }
    .remove { grid-column: 3; grid-row: 1; }
    .qty, .price { grid-row: 2; }
    .qty { grid-column: 1; }
    .price { grid-column: 2 / -1; }
    .state { grid-column: 1 / -1; }
    .sum { grid-column: 1 / -1; padding-top: 0; }
  }
</style>
