<!-- Tab Profile, bagian Dompet: uang di manajemen, dan yang masih di OTA. Rekening pemilik ada di ProfileAccounts, tanpa saldo. -->
<script>
  import PickOrType from './PickOrType.svelte';
  import SaveBar from './SaveBar.svelte';
  import { api, day, problem, readNumber, rupiah, thousands, today } from './shared.js';

  let { property, ed } = $props();

  let cash = $state.raw(null);
  let error = $state('');
  let path = $derived(`/api/property/${property.id}`);
  let busy = $derived(ed.saving || !!ed.form);
  let editing = $derived(ed.key === 'dompet' && !!ed.form);
  let dating = $derived(ed.key === 'dompet-mulai' && !!ed.form);
  let form;

  async function load() {
    error = '';
    const { status, data } = await api('GET', `${path}/arus-kas`);
    if (status === 200) cash = data.cash;
    else error = problem(status);
  }
  $effect(() => {
    property; // rekening, listing, dan dompet yang baru disimpan mengubah property
    load();
  });

  const PARTIES = [
    { key: 'manajemen', name: 'Manajemen', color: '#8f7fd6' },
    { key: 'ota', name: 'OTA', color: '#cf6549' },
  ];
  const KINDS = [['kas', 'Cash'], ['bank', 'Rekening bank'], ['ewallet', 'E-wallet']];
  const kindName = { kas: 'Cash', bank: 'Bank', ewallet: 'E-wallet' };

  let columns = $derived(PARTIES.map((p) => {
    const mine = (cash?.pockets ?? []).filter((w) => w.party === p.key);
    // Dompet yang tidak lagi terpakai dan kosong tidak perlu tampil: OTA tanpa listing.
    const shown = mine.filter((w) => w.balance || (w.party !== 'ota' || w.listed));
    return { ...p, list: shown.toSorted((a, b) => b.active - a.active), sum: mine.reduce((n, w) => n + w.balance, 0) };
  }));
  const auto = (w) => w.bank && w.name === `${w.bank} ${w.number}`;
  const title = (w) => (w.ota ? w.ota : auto(w) ? w.bank : w.name);
  const detail = (w) => {
    if (w.ota) return w.listed ? 'Otomatis dari Listing OTA' : 'Listing-nya sudah tidak aktif';
    if (w.kind === 'kas') return w.holder ? `Cash, dipegang ${w.holder}` : 'Cash';
    if (!w.number) return 'Nomor rekening belum diisi';
    return `${title(w) === w.bank ? kindName[w.kind] : w.bank} ${w.number}, ${w.holder}`;
  };

  function show(key, value) {
    ed.open(key, value);
    if (ed.key === key) requestAnimationFrame(() => form?.scrollIntoView({ block: 'nearest', behavior: 'smooth' }));
  }
  const add = (party) => show('dompet', { id: 0, version: 0, party, kind: 'bank', name: '', bank: '', number: '', holder: '', opening: null, active: true, forShare: false });
  const edit = (w) => show('dompet', { ...w, name: auto(w) ? '' : w.name });
  const start = () => show('dompet-mulai', { startedOn: cash.startedOn || today(), openingDue: Math.abs(cash.openingDue) || null, holds: cash.openingDue >= 0 });
  function pickKind(kind) {
    Object.assign(ed.form, { kind, bank: '', number: '' });
    ed.errors = {};
    ed.failure = '';
  }
  let offers = $derived(editing && ed.form.party === 'manajemen' && !ed.form.id ? cash.accounts.filter((a) => a.kind === ed.form.kind) : []);
  function useAccount(value) {
    const a = offers[Number(value)];
    if (value !== '' && a) Object.assign(ed.form, { bank: a.bank, number: a.number, holder: a.holder });
  }
  // Nol harus bisa diisi, karena berbeda dari "belum diisi".
  function readOpening(input) {
    const zero = /^\s*0+\s*$/.test(input.value);
    ed.form.opening = readNumber(input) ?? (zero ? 0 : null);
    if (zero) input.value = '0';
  }
  function save(event) {
    event.preventDefault();
    const { id } = ed.form;
    ed.send(id ? 'PUT' : 'POST', `${path}/pocket${id ? `/${id}` : ''}`, { ...ed.form }, 'Dompet tersimpan.');
  }
  function saveStart(event) {
    event.preventDefault();
    ed.send('PUT', `${path}/arus-kas`, { startedOn: ed.form.startedOn, openingDue: (ed.form.openingDue ?? 0) * (ed.form.holds ? 1 : -1), version: cash.version }, 'Tanggal mulai tersimpan.');
  }
  function remove(w) {
    if (!confirm(`Hapus dompet ${title(w)} ${w.number}?`)) return;
    ed.send('DELETE', `${path}/pocket/${w.id}`, { version: w.version }, 'Dompet dihapus.', 'dompet');
  }
</script>

{#snippet wrong(key)}{#if ed.errors[key]}<small class="wrong">{ed.errors[key]}</small>{/if}{/snippet}
{#snippet text(key, label, attrs = {}, optional = false)}
  <label class="field"><span>{label}{#if optional}<em>&nbsp;(opsional)</em>{/if}</span><input bind:value={ed.form[key]} maxlength="120" autocomplete="off" aria-invalid={ed.errors[key] ? 'true' : undefined} {...attrs} />{@render wrong(key)}</label>
{/snippet}

<div class="top"><div><h2>Dompet</h2><p class="soft">Uang property ini yang dipegang manajemen, dan yang masih tertahan di OTA.</p></div></div>
{#if error}
  <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
{:else if cash}
  {#if dating}
    <form class="vf box" novalidate onsubmit={saveStart} bind:this={form}>
      <h3>Tanggal mulai pencatatan</h3>
      <p class="hint">Saldo awal semua dompet dihitung per tanggal ini. Transaksi mulai tanggal ini mengubah saldo, sedangkan yang sebelumnya dianggap sudah termasuk saldo awal.</p>
      <div class="grid three date"><label class="field"><span>Mulai dicatat sejak</span><input type="date" bind:value={ed.form.startedOn} max={today()} aria-invalid={ed.errors.startedOn ? 'true' : undefined} />{@render wrong('startedOn')}</label>
        <label class="field"><span>Hitungan awal dengan pemilik</span><select bind:value={ed.form.holds}><option value={true}>Pemilik masih harus setor</option><option value={false}>Manajemen masih harus transfer</option></select></label>
        <label class="field"><span>Nominalnya (Rp)<em>&nbsp;(kosong kalau tidak ada)</em></span><input value={ed.form.openingDue ? thousands.format(Math.abs(ed.form.openingDue)) : ''} inputmode="numeric" autocomplete="off" aria-invalid={ed.errors.openingDue ? 'true' : undefined} oninput={(e) => (ed.form.openingDue = readNumber(e.currentTarget))} />{@render wrong('openingDue')}</label></div>
      <SaveBar label="Simpan tanggal" saving={ed.saving} changed={ed.changed || !cash.startedOn} failure={ed.failure} stale={ed.stale} onReload={ed.reload} onCancel={ed.close} />
    </form>
  {:else}
    <p class="since">{#if cash.startedOn}<span class="soft">Saldo dihitung sejak {day(cash.startedOn)}</span>{:else}<span class="warn">Tanggal mulai pencatatan belum diisi, jadi transaksi belum mengubah saldo.</span>{/if}
      <button type="button" class="text" disabled={busy} onclick={start}>{cash.startedOn ? 'Ubah tanggal' : 'Isi tanggal'}</button></p>
  {/if}

  {#if editing}
    {@const f = ed.form}
    <form class="vf box" novalidate onsubmit={save} bind:this={form}>
      <h3>{f.id ? `Ubah dompet ${title(cash.pockets.find((w) => w.id === f.id) ?? f)}` : 'Dompet baru untuk manajemen'}</h3>
      {#if !f.id}
        <div class="kinds" role="group" aria-label="Jenis dompet">{#each KINDS as [key, name] (key)}<button type="button" class={f.kind === key ? 'on' : ''} aria-pressed={f.kind === key} onclick={() => pickKind(key)}>{name}</button>{/each}</div>
      {/if}
      {#if f.sharedWith}<p class="hint">Rekening ini juga dipakai di {f.sharedWith}. Perubahan bank, nomor, dan nama pemiliknya ikut berlaku di sana, saldonya tetap terpisah.</p>{/if}
      <div class="grid three date">
        {#if offers.length}
          <label class="field"><span>Pakai yang sudah terdaftar</span><select onchange={(e) => useAccount(e.currentTarget.value)}><option value="">Isi baru</option>{#each offers as a, n (n)}<option value={n}>{a.bank} {a.number}, {a.holder}</option>{/each}</select></label>
        {/if}
        {#if f.kind === 'kas'}
          {@render text('name', 'Nama dompet', { placeholder: 'Misalnya Petty cash', maxlength: 60 })}
          {@render text('holder', 'Dipegang oleh', {}, true)}
        {:else if f.kind === 'bank'}
          <label class="field"><span>Nama bank</span><select bind:value={f.bank} aria-invalid={ed.errors.bank ? 'true' : undefined}><option value="">Pilih bank</option>{#each cash.banks as b (b)}<option>{b}</option>{/each}</select>{@render wrong('bank')}</label>
          {@render text('number', 'Nomor rekening', { inputmode: 'numeric', maxlength: 40 })}
          {@render text('holder', 'Nama pemilik rekening')}
        {:else if f.kind === 'ewallet'}
          <PickOrType label="E-wallet" choices={cash.ewallets} value={f.bank} empty="Pilih e-wallet" otherLabel="Nama e-wallet lain" max={40} error={ed.errors.bank} onChange={(value) => (f.bank = value)} />
          {@render text('number', 'Nomor HP', { type: 'tel', placeholder: '0812 3456 7890', maxlength: 40 })}
          {@render text('holder', 'Nama pemilik akun')}
        {/if}
        {#if f.kind === 'ewallet' || (f.kind === 'bank' && f.party === 'manajemen')}{@render text('name', 'Nama dompet', { placeholder: 'Misalnya Rekening talangan', maxlength: 60 }, true)}{/if}
        {#if f.party === 'manajemen'}<label class="field"><span>Dipakai untuk</span><select bind:value={f.forShare}><option value={false}>Operasional villa</option><option value={true}>Penampung bagi hasil</option></select></label>{/if}
        <label class="field"><span>Saldo awal (Rp)<em>&nbsp;{cash.startedOn ? `per ${day(cash.startedOn)}` : '(boleh menyusul)'}</em></span><input value={f.opening === null ? '' : thousands.format(f.opening)} inputmode="numeric" autocomplete="off" aria-invalid={ed.errors.opening ? 'true' : undefined} oninput={(e) => readOpening(e.currentTarget)} />{@render wrong('opening')}</label>
      </div>
      {#if f.id && f.party !== 'ota'}<label class="same keep"><input type="checkbox" bind:checked={f.active} />Dompet masih dipakai</label>{/if}
      <SaveBar label="Simpan dompet" saving={ed.saving} changed={ed.changed} failure={ed.failure} stale={ed.stale} onReload={ed.reload} onCancel={ed.close} />
    </form>
  {:else if ed.key === 'dompet' && ed.failure}
    <p class="warn fail" role="alert">{ed.failure} {#if ed.stale}<button type="button" class="text" onclick={ed.reload}>Muat data terbaru</button>{/if}</p>
  {/if}

  {#if columns.some((c) => c.sum > 0)}
    <div class="bar" role="img" aria-label={columns.map((c) => `${c.name} ${rupiah.format(c.sum)}`).join(', ')}>{#each columns.filter((c) => c.sum > 0) as c (c.key)}<span style:flex-grow={c.sum} style:background={c.color}></span>{/each}</div>
  {/if}
  <div class="cols">
    {#each columns as c (c.key)}
      <div class="col">
        <p class="who"><i style:background={c.color}></i>{c.name}</p>
        <p class={['sum', c.sum < 0 && 'warn']}>{rupiah.format(c.sum)}</p>
        <p class="soft">{c.list.length} dompet{c.key === 'ota' ? ', belum cair' : ''}</p>
        {#each c.list as w (w.id)}
          <div class={['wallet', !w.active && 'off']}>
            <p class="name"><b>{title(w)}{#if w.forShare}<span class="tag plain">Bagi hasil</span>{/if}{#if !w.active}<span class="tag plain">Nonaktif</span>{/if}</b>
              {#if w.opening === null && !w.balance}<span class="warn">Belum diisi</span>{:else}<span class={w.balance < 0 ? 'warn' : ''}>{rupiah.format(w.balance)}</span>{/if}</p>
            <p class={['soft', !w.ota && w.kind !== 'kas' && !w.number && 'warn']}>{detail(w)}</p>
            <p class="do">
              <button type="button" class="text" disabled={busy} aria-label="{!w.ota ? 'Ubah' : w.opening === null ? 'Isi saldo awal' : 'Ubah saldo awal'} {title(w)}" onclick={() => edit(w)}>{!w.ota ? 'Ubah' : w.opening === null ? 'Isi saldo awal' : 'Ubah saldo awal'}</button>
              {#if !w.ota && !w.used}<button type="button" class="text" disabled={busy} aria-label="Hapus {title(w)}" onclick={() => remove(w)}>Hapus</button>{/if}
            </p>
          </div>
        {/each}
        {#if c.key === 'ota'}{#if !c.list.length}<p class="soft empty">Muncul otomatis dari Listing OTA yang cair ke manajemen.</p>{/if}
        {:else}<button type="button" class="edge" disabled={busy} onclick={() => add(c.key)}>Tambah dompet {c.key}</button>{/if}
      </div>
    {/each}
  </div>
{/if}

<style>
  .top .soft { margin-top: 4px; }
  .since { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 14px; margin-bottom: 14px; font-size: 13px; }
  .text { min-height: 32px; font-size: 13px; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .text:disabled { opacity: 0.55; cursor: not-allowed; }
  .kinds { display: inline-flex; flex-wrap: wrap; margin-top: 14px; padding: 3px; background: #0b1011; border: 1px solid #3b4240; border-radius: 10px; }
  .kinds button { min-height: 38px; padding: 0 18px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .kinds .on { color: #211a0b; background: #cfa953; }
  .date { margin-top: 16px; }
  .keep { margin: 16px 0 0; }
  .fail { margin: 12px 0; font-size: 14px; }
  .bar { display: flex; gap: 2px; height: 10px; margin-bottom: 20px; overflow: hidden; border-radius: 4px; }
  .bar span { flex: 1 1 0; min-width: 4px; }
  .cols { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .col { min-width: 0; padding: 0 22px; border-left: 1px solid #3b4240; }
  .col:first-child { padding-left: 0; border: 0; }
  .col:last-child { padding-right: 0; }
  .who { display: flex; align-items: center; gap: 8px; font-size: 14px; }
  .who i { width: 9px; height: 9px; border-radius: 2px; }
  .sum { font-size: 21px; font-weight: 600; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .sum:not(.warn) { color: #f0d99f; }
  .wallet { margin-top: 10px; padding-top: 10px; font-size: 14px; border-top: 1px solid #2b3231; overflow-wrap: anywhere; }
  .name { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 2px 12px; }
  .name b { font-weight: 600; }
  .name > span { margin-left: auto; white-space: nowrap; font-variant-numeric: tabular-nums; }
  .off b { color: #b5b0a4; }
  .do { display: flex; flex-wrap: wrap; gap: 0 16px; }
  .empty { margin-top: 12px; }
  .col .edge { margin-top: 14px; }
  @media (max-width: 900px) {
    .cols { grid-template-columns: minmax(0, 1fr); }
    .col, .col:first-child, .col:last-child { padding: 18px 0; border: 0; border-top: 1px solid #3b4240; }
    .text { min-height: 40px; font-size: 14px; }
  }
</style>
