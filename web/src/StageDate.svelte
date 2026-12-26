<!-- Tanggal selesai tahap yang sudah ditutup. Bisa diubah, termasuk mundur. Waktu input aslinya tetap tertulis. -->
<script>
  import { api, minute, problem, today } from './shared.js';

  let { id, villa, stage, onSaved, onReload } = $props();

  let record = $derived(villa.stages.findLast((s) => s.stage === stage));
  let on = $derived(record.finishedOn); // mengikuti server sampai staf mengubahnya
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);

  async function save(event) {
    event.preventDefault();
    if (saving) return;
    saving = true;
    failure = '';
    stale = false;
    const { status, data } = await api('PUT', `/api/villa/${id}/stage-date`, { stage, finishedOn: on, version: villa.version });
    saving = false;
    if (status === 200) onSaved(data);
    else if (status === 422) failure = data.fields.finishedOn;
    else if (status === 409) {
      stale = true;
      failure = 'Belum tersimpan. Data ini sudah diubah dari tempat lain.';
    } else failure = `Belum tersimpan. ${problem(status)}`;
  }
</script>

<form class="panel" novalidate onsubmit={save}>
  <label class="field"><span>Tanggal selesai tahap ini{#if villa.form.running}<em>&nbsp;(opsional)</em>{/if}</span><input type="date" bind:value={on} max={today()} aria-invalid={failure && !stale ? 'true' : undefined} /></label>
  <button class="secondary" disabled={saving || (!on && !villa.form.running) || on === record.finishedOn}>Ubah tanggal</button>
  <p>{record.finishedOn ? '' : 'Tanggal belum diisi. '}Dicatat di aplikasi {minute(record.finishedAt)} oleh {record.finishedBy}.</p>
  {#if failure}<p class="wrong" role="alert">{failure} {#if stale}<button type="button" class="link" onclick={onReload}>Muat data terbaru</button>{/if}</p>{/if}
</form>

<style>
  form { display: flex; flex-wrap: wrap; align-items: end; gap: 12px 16px; }
  .field { flex: 0 1 240px; }
  p { flex: 1 1 240px; align-self: center; font-size: 14px; color: #bdb8ab; }
  .panel { padding: 16px 24px; }
  p.wrong { flex-basis: 100%; color: #ffb499; }
  @media (max-width: 900px) { .panel { padding: 16px; } .field { flex: 1 1 200px; } }
</style>
