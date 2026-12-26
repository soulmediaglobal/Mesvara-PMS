<!-- Tab Profile, bagian Modal Pemilik: modal awal dari tahap 3 atau catatan di sini, dan tambahannya dari Arus Kas. Saldo dompet tidak berubah. -->
<script>
  import PhotoPicker from './PhotoPicker.svelte';
  import SaveBar from './SaveBar.svelte';
  import { capitalOf, main } from './cashStats.js';
  import { api, day, page, problem, readNumber, rupiah, thousands, today } from './shared.js';

  let { property, ed, home, open } = $props();

  let cash = $state.raw(null);
  let error = $state('');
  let names = $state({});
  let uploading = $state(false);
  let section;
  let path = $derived(`/api/property/${property.id}`);
  let stage = $derived(`/pendaftaran-property/${property.villaId}`);
  let busy = $derived(ed.saving || !!ed.form);
  let editing = $derived(ed.key === 'modal' && !!ed.form);
  let sharing = $derived(ed.key === 'modal-bagi' && !!ed.form);

  async function load() {
    error = '';
    const { status, data } = await api('GET', `${path}/arus-kas`);
    if (status === 200) cash = data.cash;
    else error = problem(status);
  }
  $effect(() => {
    property; // yang baru disimpan mengubah property
    load();
  });
  // Dibuka dari link di Intisari.
  $effect(() => {
    if (!cash || page.jump !== 'modal') return;
    page.jump = '';
    requestAnimationFrame(() => section?.scrollIntoView({ block: 'start' }));
  });

  let money = $derived(cash && capitalOf(cash));
  let ignored = $derived(money?.source === 'tahap3' && cash.investments.length > 0);
  let canAdd = $derived(money && money.source !== 'tahap3');
  const SOURCES = { tahap3: 'dari tahap 3 Pendaftaran Property', profile: 'dari catatan di bawah', kas: 'dari Arus Kas' };
  let rows = $derived(!money ? [] : [...(money.source === 'kas' ? money.first : []), ...money.later, ...money.rows.filter((r) => r.kind === 'titip_kembali' && r.category === 'Dana Pemilik')].sort((a, b) => (a.doneOn < b.doneOn ? -1 : 1)));
  const rowName = (r) => r.description || (r.kind === 'titip_kembali' ? 'Sisa dana dikembalikan' : r.kind === 'keluar' ? 'Dibayar langsung oleh pemilik' : r.category === 'Investasi Awal' ? 'Investasi awal' : 'Tambahan investasi');
  const lacks = (i) => [!i.doneOn && 'tanggal', !i.proof && 'bukti', !i.sender && 'pengirim', !(i.bank && i.number && i.holder) && 'penerima'].filter(Boolean);

  function edit(i) {
    names = i?.proofName ? { [i.proof]: i.proofName } : {};
    ed.open('modal', i ? { ...i } : { id: 0, version: 0, doneOn: '', amount: null, note: '', sender: '', bank: '', number: '', holder: '', proof: null });
  }
  function save(event) {
    event.preventDefault();
    const { id, amount } = ed.form;
    ed.send(id ? 'PUT' : 'POST', `${path}/modal${id ? `/${id}` : ''}`, { ...ed.form, amount: amount ?? 0 }, 'Modal pemilik tersimpan.');
  }
  function remove(i) {
    if (!confirm(`Hapus catatan modal ${rupiah.format(i.amount)}${i.doneOn ? ` tanggal ${day(i.doneOn)}` : ''}?`)) return;
    ed.send('DELETE', `${path}/modal/${i.id}`, { version: i.version }, 'Catatan modal dihapus.', 'modal');
  }
  function saveShared(event) {
    event.preventDefault();
    ed.send('PUT', `${path}/bagi-hasil-awal`, { openingShared: ed.form.amount, version: cash.version }, 'Bagi hasil sebelum pencatatan tersimpan.');
  }
</script>

{#snippet wrong(key)}{#if ed.errors[key]}<small class="wrong">{ed.errors[key]}</small>{/if}{/snippet}
{#snippet text(key, label, attrs = {})}
  <label class="field"><span>{label}<em>&nbsp;(opsional)</em></span><input bind:value={ed.form[key]} maxlength="120" autocomplete="off" aria-invalid={ed.errors[key] ? 'true' : undefined} {...attrs} />{@render wrong(key)}</label>
{/snippet}
{#snippet failed(key)}{#if ed.key === key && !ed.form && ed.failure}<p class="warn fail" role="alert">{ed.failure} {#if ed.stale}<button type="button" class="link" onclick={ed.reload}>Muat data terbaru</button>{/if}</p>{/if}{/snippet}

<div class="top head" bind:this={section}>
  <div><h3>Modal Pemilik</h3><p class="soft">Modal operasional villa, tanpa tanah dan bangunan. Dipakai kurva balik modal di Intisari, saldo dompet tidak berubah.</p></div>
  {#if canAdd && !editing}<button type="button" class="edge" disabled={busy} onclick={() => edit(null)}>Tambah modal awal</button>{/if}
</div>
{#if error}
  <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
{:else if money}
  <div class="line"><span>Modal awal {#if money.source}<span class="soft">{SOURCES[money.source]}</span>{/if}</span>{#if money.initial === null}<span class="warn">Belum diisi</span>{:else}<b>{rupiah.format(money.initial)}</b>{/if}</div>
  {#if money.added}<div class="line"><span>Tambahan setelah pencatatan dimulai</span><b>{rupiah.format(money.added)}</b></div>{/if}
  {#if money.returned}<div class="line"><span>Sisa dana dikembalikan</span><b>− {rupiah.format(money.returned)}</b></div>{/if}
  {#if money.initial !== null && (money.added || money.returned)}<div class="line all"><span>Total modal</span><b>{rupiah.format(money.total)}</b></div>{/if}
  {#if cash.capital > 0}
    <p class="soft say">{#if money.mustSplit}Tahap 3 mencatat {rupiah.format(cash.capital)} untuk {cash.siblings + 1} property. Property lain sudah diisi {rupiah.format(cash.siblingInvest)}, jadi bagian property ini {rupiah.format(Math.max(0, cash.capital - cash.siblingInvest))}.{:else}Rinciannya ada di tahap 3.{/if} <a class="link" href={stage} onclick={(e) => open(e, stage)}>Buka pendaftaran</a></p>
  {/if}

  {#if editing}
    {@const f = ed.form}
    <form class="vf box gap" novalidate onsubmit={save}>
      <h3>{f.id ? 'Ubah modal awal' : 'Modal awal sebelum pencatatan'}</h3>
      <p class="hint">Cukup jumlah dan tanggal. Data lain bisa dilengkapi kapan saja.{cash.startedOn ? ` Modal sejak ${day(cash.startedOn)} dicatat di Arus Kas.` : ''}</p>
      <div class="grid three date">
        <label class="field"><span>Jumlah (Rp)</span><input value={f.amount ? thousands.format(f.amount) : ''} inputmode="numeric" autocomplete="off" aria-invalid={ed.errors.amount ? 'true' : undefined} oninput={(e) => (f.amount = readNumber(e.currentTarget))} />{@render wrong('amount')}</label>
        <label class="field"><span>Tanggal investasi</span><input type="date" bind:value={f.doneOn} max={today()} aria-invalid={ed.errors.doneOn ? 'true' : undefined} />{@render wrong('doneOn')}</label>
        {@render text('sender', 'Nama pengirim')}
      </div>
      <div class="grid three date">
        <label class="field"><span>Bank penerima<em>&nbsp;(opsional)</em></span><select bind:value={f.bank} aria-invalid={ed.errors.bank ? 'true' : undefined}><option value="">Pilih bank</option>{#each cash.banks as b (b)}<option>{b}</option>{/each}</select>{@render wrong('bank')}</label>
        {@render text('number', 'Nomor rekening penerima', { inputmode: 'numeric', maxlength: 40 })}
        {@render text('holder', 'Nama penerima')}
      </div>
      <div class="grid three date">
        {@render text('note', 'Keterangan', { maxlength: 500, placeholder: 'Misalnya Perabot dan deposit' })}
        <div class="field"><span>Bukti transaksi<em>&nbsp;(opsional)</em></span><PhotoPicker villaId={property.villaId} photos={f.proof ? [f.proof] : []} max={1} pdf {names} bind:busy={uploading} label="bukti transaksi" text="Unggah bukti" onNamed={(id, name) => (names[id] = name)} onChange={(files) => (f.proof = files[0] ?? null)} />{@render wrong('proof')}</div>
      </div>
      <SaveBar label="Simpan modal" saving={ed.saving} busy={uploading} changed={ed.changed} failure={ed.failure} stale={ed.stale} onReload={ed.reload} onCancel={ed.close} />
    </form>
  {/if}
  {@render failed('modal')}
  {#if ignored}<p class="warn fail">Catatan di bawah tidak dihitung, karena tahap 3 sudah terisi.</p>{/if}
  {#each cash.investments as i (i.id)}
    {@const missing = lacks(i)}
    <div class="item">
      <div class="what"><b>{rupiah.format(i.amount)}</b>{#if missing.length}<span class="tag plain">Belum lengkap</span>{/if}
        <p class="soft">{i.doneOn ? day(i.doneOn) : 'Tanggal belum diisi'}{i.note ? `, ${i.note}` : ''}</p>
        {#if i.sender || i.bank || i.number || i.holder}<p class="soft">{i.sender ? `Dari ${i.sender}` : 'Pengirim belum diisi'}, ke {[i.bank, i.number, i.holder && `a.n. ${i.holder}`].filter(Boolean).join(' ') || 'penerima yang belum diisi'}</p>{/if}
        {#if missing.length}<p class="soft">Belum ada {missing.join(', ')}</p>{/if}</div>
      <div class="do">
        {#if i.proof}<a class="edge" href="/api/foto/{i.proof}" target="_blank" rel="noopener">Lihat bukti</a>{/if}
        <button type="button" class="edge" disabled={busy} onclick={() => edit(i)}>Ubah</button>
        <button type="button" class="edge" disabled={busy} onclick={() => remove(i)}>Hapus</button>
      </div>
    </div>
  {/each}

  {#if rows.length}
    <details>
      <summary>Dari Arus Kas, {rows.length} catatan</summary>
      {#each rows as r (`${r.source}${r.id}`)}<div class="line"><span>{rowName(r)}<br /><span class="soft">{day(r.doneOn)}{r.sender ? `, dari ${r.sender}` : ''}</span></span><b>{r.kind === 'titip_kembali' ? '− ' : ''}{rupiah.format(r.kind === 'titip_kembali' ? main(r) : r.amount)}</b></div>{/each}
    </details>
  {/if}
  {#if cash.startedOn}<p class="soft say">Tambahan modal sejak {day(cash.startedOn)} dicatat di Arus Kas, "Tambahan investasi pemilik". <a class="link" href="{home}/arus-kas" onclick={(e) => open(e, `${home}/arus-kas`)}>Buka Arus Kas</a></p>{/if}

  {#if sharing}
    <form class="vf box gap" novalidate onsubmit={saveShared}>
      <h3>Bagi hasil sebelum pencatatan</h3>
      <p class="hint">Total bagi hasil yang sudah jadi hak pemilik sebelum {day(cash.startedOn)}. Kosongkan kalau tidak ada.</p>
      <div class="grid three date"><label class="field"><span>Total bagi hasil (Rp)</span><input value={ed.form.amount ? thousands.format(ed.form.amount) : ''} inputmode="numeric" autocomplete="off" aria-invalid={ed.errors.openingShared ? 'true' : undefined} oninput={(e) => (ed.form.amount = readNumber(e.currentTarget))} />{@render wrong('openingShared')}</label></div>
      <SaveBar label="Simpan bagi hasil" saving={ed.saving} changed={ed.changed} failure={ed.failure} stale={ed.stale} onReload={ed.reload} onCancel={ed.close} />
    </form>
  {:else if cash.startedOn}
    <div class="item"><div class="what">Bagi hasil pemilik sebelum pencatatan<p class="soft">{cash.openingShared ? rupiah.format(cash.openingShared) : 'Tidak ada'}</p></div>
      <div class="do"><button type="button" class="edge" disabled={busy} onclick={() => ed.open('modal-bagi', { amount: cash.openingShared || null })}>{cash.openingShared ? 'Ubah' : 'Isi'}</button></div></div>
  {/if}
{/if}

<style>
  .head { margin-top: 30px; scroll-margin-top: 70px; }
  .head .soft { margin-top: 4px; }
  .all { color: #f0d99f; }
  .line b { white-space: nowrap; }
  .gap { margin-top: 18px; }
  .hint { margin-bottom: 16px; }
  .say { margin: 10px 0; }
  .fail { margin: 12px 0; font-size: 14px; }
  .link { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  details { margin-top: 10px; font-size: 14px; }
  summary { width: fit-content; padding: 8px 0; color: #ebcd88; cursor: pointer; }
</style>
