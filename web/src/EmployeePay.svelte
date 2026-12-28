<!-- Tab Gaji di halaman karyawan. -->
<script>
  import { untrack } from 'svelte';
  import './form.css';
  import SaveBar from './SaveBar.svelte';
  import { edits } from './access.svelte.js';
  import { api, explain, page, problem, readNumber, rupiah, thousands } from './shared.js';

  let { employee, onSaved } = $props();

  let pay = $state.raw(null); // dari server
  let banks = $state.raw([]);
  let form = $state(null);
  let error = $state('');
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let saving = $state(false);
  let changed = $derived(!!form && JSON.stringify(form) !== JSON.stringify(pay));

  $effect(() => {
    page.unsaved = changed;
    return () => (page.unsaved = false);
  });
  async function load() {
    form = null;
    error = failure = '';
    errors = {};
    const { status, data } = await api('GET', `/api/karyawan/${employee.id}/gaji`);
    if (status === 200) ({ pay, banks } = data);
    else error = problem(status);
  }
  untrack(load);

  async function save(event) {
    event.preventDefault();
    if (saving) return;
    saving = true;
    failure = '';
    const { status, data } = await api('PUT', `/api/karyawan/${employee.id}/gaji`, form);
    saving = false;
    if (status !== 200) return void ({ failure, stale, errors } = explain(status, data));
    await load();
    onSaved(data, 'Gaji tersimpan.');
  }
  const bad = (key) => (errors[key] ? 'true' : undefined);
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}
{#snippet line(label, value)}<p class="line"><span class="soft">{label}</span><b class={!value && 'none'}>{value || 'Belum diisi'}</b></p>{/snippet}

{#if error}
  <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
{:else if form}
  <form class="vf box" novalidate onsubmit={save}>
    <h2>Ubah gaji</h2>
    <div class="grid three">
      <label class="field"><span>Gaji atau tarif (Rp)<em>&nbsp;(opsional)</em></span><input value={form.pay === null ? '' : thousands.format(form.pay)} inputmode="numeric" autocomplete="off" aria-invalid={bad('pay')} oninput={(e) => (form.pay = readNumber(e.currentTarget))} />{@render wrong('pay')}</label>
      <label class="field"><span>Dibayar per</span><select bind:value={form.payPer} aria-invalid={bad('payPer')}><option value="">Pilih satuan</option><option value="bulan">Bulan</option><option value="hari">Hari</option><option value="kunjungan">Kunjungan</option></select>{@render wrong('payPer')}</label>
    </div>
    <h3>Rekening</h3>
    <div class="grid three">
      <label class="field"><span>Bank<em>&nbsp;(opsional)</em></span><select bind:value={form.bank} aria-invalid={bad('bank')}><option value="">Pilih bank</option>{#each banks as b (b)}<option>{b}</option>{/each}</select>{@render wrong('bank')}</label>
      <label class="field"><span>Nomor rekening<em>&nbsp;(opsional)</em></span><input bind:value={form.accountNumber} inputmode="numeric" maxlength="30" autocomplete="off" aria-invalid={bad('accountNumber')} />{@render wrong('accountNumber')}</label>
      <label class="field"><span>Nama pemilik rekening<em>&nbsp;(opsional)</em></span><input bind:value={form.accountHolder} maxlength="80" autocomplete="off" aria-invalid={bad('accountHolder')} />{@render wrong('accountHolder')}</label>
    </div>
    <SaveBar label="Simpan" {saving} {changed} {failure} {stale} onReload={load} onCancel={() => { form = null; errors = {}; failure = ''; }} />
  </form>
{:else if pay}
  <div class="top"><h2>Gaji</h2>{#if edits('gaji')}<button type="button" class="edge" onclick={() => (form = { ...pay })}>Ubah gaji</button>{/if}</div>
  {@render line('Gaji atau tarif', pay.pay && `${rupiah.format(pay.pay)} per ${pay.payPer}`)}
  {@render line('Rekening', pay.accountNumber && `${pay.bank} ${pay.accountNumber}`)}
  {@render line('Nama pemilik rekening', pay.accountHolder)}
{/if}

<style>
  .box h2 { margin-bottom: 14px; font-size: 18px; }
  .box h3 { margin: 22px 0 12px; font-size: 17px; }
  .none { font-weight: 400; color: #9d9a91; }
</style>
