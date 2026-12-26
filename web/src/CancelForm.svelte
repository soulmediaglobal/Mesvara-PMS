<!-- Membatalkan booking tamu: berapa yang tetap diterima, dan pengembaliannya dibayar dari pocket mana. -->
<script>
  import './form.css';
  import SaveBar from './SaveBar.svelte';
  import { api, otaNet, readNumber, rupiah, thousands, today } from './shared.js';

  let { booking: b, property, saving, failure, stale, errors, onSubmit, onReload, onCancel } = $props();

  let cash = $state.raw(null);
  let refund = $state('penuh'); // penuh, sebagian, tidak
  let part = $state(null);
  let pocketId = $state(null);
  let ownerSide = $state(false); // dikembalikan pemilik dari uang yang dia terima
  let reason = $state('');
  api('GET', `/api/property/${property.id}/arus-kas`).then(({ status, data }) => {
    if (status !== 200) return;
    cash = data.cash;
    pocketId = cash.pockets.find((p) => (direct || b.paidOut ? p.party === 'manajemen' && p.kind === 'bank' && !p.forShare : p.ota === b.source) && p.active)?.id ?? null;
  });

  let direct = $derived(!b.source || b.source === 'Langsung');
  // Uang yang jadi dasar: pembayaran yang tercatat, atau total setelah komisi OTA.
  let base = $derived(direct ? b.paid : b.commission === null ? b.total : otaNet(b.total, b.commission));
  let kept = $derived(refund === 'penuh' ? 0 : refund === 'tidak' ? base : (part ?? 0));
  let arrived = $derived(direct ? b.paid > 0 : b.paidOut || b.startOn <= today());
  let paying = $derived(!!cash?.startedOn && !b.payOwner && arrived && base - kept > 0);
  let early = $derived(!direct && !!cash?.startedOn && b.startOn < cash.startedOn);
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}

<form class="vf box" novalidate onsubmit={(e) => { e.preventDefault(); onSubmit({ cancelReason: reason, kept, pocketId: paying ? pocketId : null, ownerSide: paying && ownerSide }); }}>
  <h3>Batalkan booking {b.guestName}?</h3>
  <p class="hint">Catatannya tetap tersimpan. {base ? `${direct ? 'Yang sudah dibayar tamu' : 'Uangnya setelah komisi'} ${rupiah.format(base)}.` : 'Belum ada pembayaran yang tercatat.'}</p>
  <div class="grid three gap">
    {#if base}
      <label class="field"><span>Uang tamu</span><select bind:value={refund}><option value="penuh">Kembali penuh</option><option value="sebagian">Kembali sebagian</option><option value="tidak">Tidak kembali</option></select></label>
      {#if refund === 'sebagian'}<label class="field"><span>Yang tetap diterima (Rp)</span><input value={part ? thousands.format(part) : ''} inputmode="numeric" autocomplete="off" aria-invalid={errors.kept ? 'true' : undefined} oninput={(e) => (part = readNumber(e.currentTarget))} />{@render wrong('kept')}</label>{/if}
      {#if paying}<label class="field"><span>Dikembalikan dari</span><select value={ownerSide ? 'pemilik' : pocketId} onchange={(e) => { const list = cash.pockets.filter((p) => p.active); const n = e.currentTarget.selectedIndex; pocketId = list[n - 1]?.id ?? null; ownerSide = n > list.length; }} aria-invalid={errors.pocketId ? 'true' : undefined}><option value={null}>{early ? 'Tidak dicatat, sebelum mulai pencatatan' : 'Pilih dompet'}</option>{#each cash.pockets.filter((p) => p.active) as p (p.id)}<option value={p.id}>{p.name}</option>{/each}{#if direct}<option value="pemilik">Rekening pemilik</option>{/if}</select>{@render wrong('pocketId')}</label>{/if}
    {/if}
    <label class="field"><span>Alasan</span><input bind:value={reason} maxlength="300" autocomplete="off" placeholder="Misalnya Tamu sakit" aria-invalid={errors.cancelReason ? 'true' : undefined} />{@render wrong('cancelReason')}</label>
  </div>
  {#if base - kept > 0 && base}<p class="hint">Dikembalikan ke tamu {rupiah.format(base - kept)}.{b.payOwner ? ' Uang OTA-nya di pemilik, jadi yang berubah hanya tagihannya.' : arrived ? '' : ' Uangnya belum masuk, jadi tidak ada yang keluar dari dompet.'}</p>{/if}
  <SaveBar label="Batalkan booking" {saving} {failure} {stale} {onReload} {onCancel} />
</form>

<style>
  h3 { margin-bottom: 8px; font-size: 18px; }
  .gap { margin-top: 16px; }
</style>
