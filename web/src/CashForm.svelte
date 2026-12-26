<!-- Menyesuaikan saldo satu dompet dengan saldo sebenarnya, di Pencatatan Arus Kas. -->
<script>
  import { untrack } from 'svelte';
  import './form.css';
  import SaveBar from './SaveBar.svelte';
  import { api, explain, page, readNumber, rupiah } from './shared.js';

  let { subject, property, onSaved, onReload, onCancel } = $props();

  let form = $state(untrack(() => ({ kind: 'penyesuaian', toId: subject.id, actual: null, description: '' })));
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let changed = $derived(form.actual !== null || !!form.description);
  let diff = $derived(form.actual !== null ? form.actual - subject.balance : 0);

  $effect(() => {
    page.unsaved = changed;
    return () => (page.unsaved = false);
  });
  async function save(event) {
    event.preventDefault();
    if (saving) return;
    saving = true;
    failure = '';
    const { status, data } = await api('POST', `/api/property/${property.id}/transaksi`, form);
    saving = false;
    if (status === 200) return onSaved(data.cash, 'Saldo disesuaikan.');
    ({ failure, stale, errors } = explain(status, data));
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}

<form class="vf box" novalidate onsubmit={save}>
  <h3>Sesuaikan saldo {subject.name}</h3>
  <p class="hint">Saldo di catatan {rupiah.format(subject.balance)}. Isi saldo sebenarnya hari ini, dan selisihnya dicatat sebagai Penyesuaian. Catatan ini tidak bisa dihapus.</p>
  <div class="grid pair gap">
    <label class="field"><span>Saldo sebenarnya (Rp)</span><input inputmode="numeric" autocomplete="off" aria-invalid={errors.actual ? 'true' : undefined} oninput={(e) => { const typed = /\d/.test(e.currentTarget.value); const value = readNumber(e.currentTarget) ?? (typed ? 0 : null); if (value === 0) e.currentTarget.value = '0'; form.actual = value; }} />
      {#if diff}<small class="ok">{diff > 0 ? 'Bertambah' : 'Berkurang'} {rupiah.format(Math.abs(diff))}</small>{/if}{@render wrong('actual')}</label>
    <label class="field"><span>Alasan</span><input bind:value={form.description} maxlength="500" autocomplete="off" placeholder="Misalnya Hasil hitung kas 25 Des" aria-invalid={errors.description ? 'true' : undefined} />{@render wrong('description')}</label>
  </div>
  <SaveBar label="Sesuaikan saldo" {saving} {changed} {failure} {stale} {onReload} {onCancel} />
</form>

<style>
  h3 { margin-bottom: 12px; font-size: 18px; }
  .gap { margin-top: 16px; }
</style>
