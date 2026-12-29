<!-- Form karyawan, dipakai untuk karyawan baru, mengubah data, dan menonaktifkan (leaving). -->
<script>
  import { untrack } from 'svelte';
  import './form.css';
  import SaveBar from './SaveBar.svelte';
  import { EMPLOYEE_STATUSES, addMonths, api, explain, page, today } from './shared.js';

  let { employee = null, positions, leaving = false, onSaved, onReload, onCancel } = $props();

  let form = $state(untrack(() => ({
    id: employee?.id, version: employee?.version ?? 0, name: employee?.name ?? '', phone: employee?.phone ?? '', email: employee?.email ?? '', positionId: employee?.positionId ?? null,
    status: employee?.status ?? '', joinedOn: employee?.joinedOn ?? '', leftOn: leaving ? today() : (employee?.leftOn ?? ''), owner: employee?.owner ?? false,
    address: employee?.address ?? '', emergencyName: employee?.emergencyName ?? '', emergencyPhone: employee?.emergencyPhone ?? '',
    contractFrom: employee?.contractFrom ?? '', contractUntil: employee?.contractUntil ?? '', probationUntil: employee?.probationUntil ?? '', active: !leaving && (employee?.active ?? true),
  })));
  const before = JSON.stringify(untrack(() => form));
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let changed = $derived(JSON.stringify(form) !== before);
  let running = $derived((employee?.assignments ?? []).filter((a) => !a.endedOn));

  $effect(() => {
    page.unsaved = changed;
    return () => (page.unsaved = false);
  });

  async function save(event) {
    event.preventDefault();
    if (saving) return;
    saving = true;
    failure = '';
    const { status, data } = await api(form.id ? 'PUT' : 'POST', `/api/karyawan${form.id ? `/${form.id}` : ''}`, form);
    saving = false;
    if (status === 200) return onSaved(data, leaving ? `${form.name} dinonaktifkan.` : form.owner ? 'Owner Mesvara tersimpan.' : 'Karyawan tersimpan.');
    ({ failure, stale, errors } = explain(status, data));
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}
{#snippet left()}<label class="field"><span>Tanggal keluar<em>&nbsp;(opsional)</em></span><input type="date" bind:value={form.leftOn} aria-invalid={errors.leftOn ? 'true' : undefined} />{@render wrong('leftOn')}</label>{/snippet}
{#snippet date(key, label)}<label class="field"><span>{label}<em>&nbsp;(opsional)</em></span><input type="date" bind:value={form[key]} aria-invalid={errors[key] ? 'true' : undefined} />{@render wrong(key)}</label>{/snippet}

<form class="vf box" novalidate onsubmit={save}>
  {#if leaving}
    <h2>Nonaktifkan {employee.name}?</h2>
    <p class="about">Data dan riwayatnya tetap ada.{#if running.length}&nbsp;Masih bertugas di {[...new Set(running.map((a) => a.property))].join(', ')}, jadi penggantinya perlu dipilih di tab Tim Pengelola.{/if}{#if employee.username}&nbsp;Akun login {employee.username} ikut nonaktif.{/if}</p>
    <div class="grid three">{@render left()}</div>
  {:else}
    <h2>{form.id ? 'Ubah data' : 'Karyawan yang sudah bekerja'}</h2>
    {#if !employee?.super}<label class="same"><input type="checkbox" bind:checked={form.owner} />Owner Mesvara, bukan karyawan</label>{/if}
    <h3>Pribadi</h3>
    <div class="grid three">
      <label class="field"><span>Nama</span><input bind:value={form.name} maxlength="80" autocomplete="off" aria-invalid={errors.name ? 'true' : undefined} />{@render wrong('name')}</label>
      <label class="field"><span>Nomor HP<em>&nbsp;(opsional)</em></span><input bind:value={form.phone} inputmode="tel" maxlength="30" autocomplete="off" placeholder="0812 3456 7890" aria-invalid={errors.phone ? 'true' : undefined} />{@render wrong('phone')}</label>
      <label class="field"><span>Email<em>&nbsp;(opsional)</em></span><input bind:value={form.email} type="email" maxlength="200" autocomplete="off" aria-invalid={errors.email ? 'true' : undefined} />{#if employee?.username}<small class="ok">Dipakai juga untuk login</small>{/if}{@render wrong('email')}</label>
      <label class="field wide"><span>Alamat<em>&nbsp;(opsional)</em></span><input bind:value={form.address} maxlength="300" autocomplete="off" aria-invalid={errors.address ? 'true' : undefined} />{@render wrong('address')}</label>
    </div>
    {#if !form.owner || !form.active}
    <h3>Pekerjaan</h3>
    <div class="grid three">
      {#if !form.owner}
      <label class="field"><span>Posisi<em>&nbsp;(opsional)</em></span>
        <select bind:value={form.positionId} aria-invalid={errors.positionId ? 'true' : undefined}><option value={null}>Pilih posisi</option>{#each positions as p (p.id)}<option value={p.id}>{p.name}</option>{/each}</select>{@render wrong('positionId')}</label>
      <label class="field"><span>Status kerja<em>&nbsp;(opsional)</em></span>
        <select bind:value={form.status} aria-invalid={errors.status ? 'true' : undefined}><option value="">Pilih status kerja</option>{#each EMPLOYEE_STATUSES as s (s.key)}<option value={s.key}>{s.key} ({s.about})</option>{/each}</select>{@render wrong('status')}</label>
      {@render date('joinedOn', 'Tanggal masuk')}
      {#if form.status}{@render date('contractFrom', 'Kontrak mulai')}{/if}
      {#if form.status === 'Kontrak'}{@render date('contractUntil', 'Kontrak berakhir')}{/if}
      {#if form.status === 'Tetap'}{@render date('probationUntil', 'Masa percobaan sampai')}{/if}
      {/if}
      {#if !form.active}{@render left()}{/if}
    </div>
    {/if}
    {#if form.status === 'Tetap' && form.probationUntil && (form.contractFrom || form.joinedOn) && form.probationUntil > addMonths(form.contractFrom || form.joinedOn, 3)}<p class="hint warn">Masa percobaan lebih dari 3 bulan. Batas di UU 27/2026 adalah 3 bulan.</p>{/if}
    <h3>Kontak Darurat</h3>
    <div class="grid three">
      <label class="field"><span>Nama<em>&nbsp;(opsional)</em></span><input bind:value={form.emergencyName} maxlength="80" autocomplete="off" aria-invalid={errors.emergencyName ? 'true' : undefined} />{@render wrong('emergencyName')}</label>
      <label class="field"><span>Nomor HP<em>&nbsp;(opsional)</em></span><input bind:value={form.emergencyPhone} inputmode="tel" maxlength="30" autocomplete="off" placeholder="0812 3456 7890" aria-invalid={errors.emergencyPhone ? 'true' : undefined} />{@render wrong('emergencyPhone')}</label>
    </div>
  {/if}
  <SaveBar label={leaving ? 'Nonaktifkan' : 'Simpan'} {saving} changed={changed || leaving} {failure} {stale} {onReload} {onCancel} />
</form>

<style>
  h2 { margin-bottom: 14px; font-size: 18px; }
  h3 { margin: 22px 0 12px; font-size: 17px; }
  .same + h3 { margin-top: 0; }
  .wide { grid-column: 1 / -1; }
  .hint.warn { color: #ffb499; }
  .about { margin: -6px 0 16px; font-size: 14px; color: #d4cfc3; }
</style>
