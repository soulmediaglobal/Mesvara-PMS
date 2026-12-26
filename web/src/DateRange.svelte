<!-- Tab Booking, pilihan tanggal di form booking dan blokir. Tanggal yang sudah terisi tidak bisa dipilih. Dipakai di dalam .grid.
     end selalu hari check-out. Untuk blokir (inclusive), yang tampil adalah hari terakhirnya, yaitu sehari sebelum end. -->
<script>
  import { addMonths, between, monthOf, shift } from './bookingStats.js';
  import { api, day, today } from './shared.js';

  // self: nomor booking yang sedang diubah. seen: berubah kalau datanya perlu diambil lagi. onChange(start, end, otomatis).
  let { property, roomId, self = 0, start, end, inclusive = false, seen = '', errors = {}, onChange } = $props();

  const now = today();
  const DAYS = ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min'];
  const MONTHS = Array.from({ length: 12 }, (_, i) => new Date(Date.UTC(2026, i, 1)).toLocaleDateString('id-ID', { month: 'long', timeZone: 'UTC' }));
  let labels = $derived(inclusive ? ['Dari', 'Sampai'] : ['Check-in', 'Check-out']);

  let side = $state(''); // isian yang sedang dipilih: start, end, atau kosong kalau kalendernya tertutup
  let first = $state(monthOf(now)); // bulan paling kiri
  let list = $state.raw([]);
  let range = $state.raw(['', '']); // rentang booking yang sudah diambil
  let failed = $state(false);
  let note = $state('');
  let hint = $state('');

  let need = $derived([first, addMonths(first, 2), ...(start ? [start] : []), ...(end ? [end] : [])].sort());
  let ready = $derived(!!range[0] && range[0] <= need[0] && need.at(-1) <= range[1]);
  let asked = 0;
  async function load(from, to) {
    const mine = ++asked;
    failed = false;
    const { status, data } = await api('GET', `/api/property/${property.id}/booking?dari=${from}&sampai=${to}`);
    if (mine !== asked) return;
    if (status === 200) {
      list = data.bookings.filter((b) => !b.cancelled && b.id !== self);
      range = [from, to];
    } else failed = true;
  }
  const again = () => load(addMonths(monthOf(need[0]), -1), addMonths(monthOf(need.at(-1)), 3));
  $effect(() => {
    if (!ready) again();
  });
  let last = '';
  $effect(() => {
    if (seen && seen !== last) again(); // ditolak server, mungkin baru saja diisi staf lain
    last = seen;
  });

  // Utuh bertabrakan dengan semua kamar, satu kamar hanya dengan kamar itu dan utuh.
  let busy = $derived(list.filter((b) => roomId === null || b.roomId === null || b.roomId === roomId).sort((a, b) => (a.startOn < b.startOn ? -1 : 1)));
  const why = (b) => (b.kind === 'blokir' ? `Diblokir: ${b.reason}` : `Terisi: ${b.guestName}`);
  const at = (date) => busy.find((b) => b.startOn <= date && date < b.endOn);
  let next = $derived(start ? busy.find((b) => b.startOn >= start) : undefined); // yang masuk berikutnya, jadi batas check-out

  // Yang disewa atau lamanya berubah sampai menabrak: yang tidak berlaku lagi dikosongkan.
  $effect(() => {
    if (!ready || !start) return;
    const here = at(start);
    if (here) {
      note = `${day(start)} tidak bisa dipakai. ${why(here)}. Pilih tanggal lain.`;
      onChange('', '', true);
      openAt('start');
    } else if (end && next && next.startOn < end) {
      note = `Tidak bisa sampai ${day(inclusive ? shift(end, -1) : end)}, karena mulai ${day(next.startOn)} sudah dipakai. ${why(next)}. Pilih lagi.`;
      onChange(start, '', true);
      openAt('end');
    }
  });

  function openAt(key) {
    side = key === 'end' && !start ? 'start' : key;
    hint = '';
    const date = (side === 'end' ? end || start : start) || now;
    if (date < first || date >= addMonths(first, 2)) first = monthOf(date);
  }
  /** Alasan tanggal ini tidak bisa dipilih, kosong kalau bisa. */
  function blocked(date) {
    if (!ready) return 'Memuat booking';
    const here = at(date);
    if (side === 'start') return here ? why(here) : '';
    if (inclusive ? date < start : date <= start) return `Harus setelah ${labels[0].toLowerCase()}`;
    if (next && (inclusive ? date >= next.startOn : date > next.startOn)) return here ? why(here) : `Melewati ${day(next.startOn)}. ${why(next)}`;
    return '';
  }
  function pick(date, reason) {
    if (reason) {
      hint = `${day(date)}: ${reason}`;
      return;
    }
    note = hint = '';
    if (side === 'end') {
      onChange(start, inclusive ? shift(date, 1) : date);
      side = '';
      return;
    }
    const limit = busy.find((b) => b.startOn >= date)?.startOn;
    onChange(date, end && end > date && (!limit || end <= limit) ? end : shift(date, 1));
    side = 'end';
  }
  let shown = $derived(inclusive && end ? shift(end, -1) : end);
  let months = $derived([0, 1].map((n) => {
    const from = addMonths(first, n);
    const to = addMonths(from, 1);
    const days = [];
    for (let date = from; date < to; date = shift(date, 1)) days.push({ date, reason: blocked(date), taken: ready && !!at(date), inside: !!start && !!shown && date >= start && date <= shown });
    return { from, days, lead: (new Date(`${from}T00:00:00Z`).getUTCDay() + 6) % 7 };
  }));
  const thisYear = Number(now.slice(0, 4));
  let years = $derived([...new Set([...Array.from({ length: 9 }, (_, i) => thisYear - 5 + i), Number(first.slice(0, 4))])].sort());
</script>

{#snippet field(key, label, value, error)}
  <div class="field"><span>{label}{#if key === 'end' && !inclusive && start && end}<em>&nbsp;({between(start, end)} malam)</em>{/if}</span>
    <button type="button" class={['date', side === key && 'on', !value && 'none']} aria-expanded={side === key} aria-label="{label}, {value ? day(value) : 'belum dipilih'}" data-invalid={error ? 'true' : undefined} onclick={() => (side === key ? (side = '') : openAt(key))}>{value ? day(value) : 'Pilih tanggal'}</button>
    {#if error}<small class="wrong">{error}</small>{/if}</div>
{/snippet}

{@render field('start', labels[0], start, errors.startOn)}
{@render field('end', labels[1], shown, errors.endOn)}
{#if note}<p class="note" role="alert">{note}</p>{/if}
{#if side}
  <div class="cal" role="group" aria-label="Pilih {labels[side === 'start' ? 0 : 1].toLowerCase()}">
    <div class="head">
      <b>Pilih {labels[side === 'start' ? 0 : 1].toLowerCase()}</b>
      <div class="nav">
        <button type="button" aria-label="Bulan sebelumnya" onclick={() => (first = addMonths(first, -1))}>‹</button>
        <select aria-label="Bulan" value={first.slice(5, 7)} onchange={(e) => (first = `${first.slice(0, 5)}${e.currentTarget.value}-01`)}>{#each MONTHS as m, i (m)}<option value={String(i + 1).padStart(2, '0')}>{m}</option>{/each}</select>
        <select aria-label="Tahun" value={first.slice(0, 4)} onchange={(e) => (first = `${e.currentTarget.value}${first.slice(4)}`)}>{#each years as y (y)}<option value={String(y)}>{y}</option>{/each}</select>
        <button type="button" aria-label="Bulan berikutnya" onclick={() => (first = addMonths(first, 1))}>›</button>
      </div>
      <button type="button" class="close" onclick={() => (side = '')}>Tutup</button>
    </div>
    {#if failed}<p class="wrong">Booking belum bisa dimuat. <button type="button" class="close" onclick={again}>Coba lagi</button></p>{/if}
    <div class="months">
      {#each months as m (m.from)}
        <div class="month">
          <p>{MONTHS[Number(m.from.slice(5, 7)) - 1]} {m.from.slice(0, 4)}</p>
          <div class="days">
            {#each DAYS as d (d)}<span>{d}</span>{/each}
            {#each m.days as d, i (d.date)}
              <button type="button" class={[d.reason && 'off', d.reason && d.taken && 'taken', d.inside && 'in', (d.date === start || d.date === shown) && 'edge', d.date === now && 'now']} style:grid-column-start={i === 0 ? m.lead + 1 : undefined}
                aria-disabled={d.reason ? 'true' : undefined} tabindex={d.reason ? -1 : 0} aria-label="{day(d.date)}{d.reason ? `, ${d.reason}` : ''}" title={d.reason || undefined} onclick={() => pick(d.date, d.reason)} onmouseenter={() => (hint = d.reason && ready ? `${day(d.date)}: ${d.reason}` : '')}>{Number(d.date.slice(8))}</button>
            {/each}
          </div>
        </div>
      {/each}
    </div>
    <p class="hint" aria-live="polite">{hint || (ready ? 'Tanggal yang dicoret sudah terisi atau diblokir.' : 'Memuat booking')}</p>
  </div>
{/if}

<style>
  .date { width: 100%; height: 46px; padding: 0 13px; font-size: 15px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; color: #f6f0e5; background: #0c1110; border: 1px solid #766b4c; border-radius: 8px; }
  .date:hover { border-color: #a4925f; }
  .date.on { border-color: #ebcd88; }
  .date.none { color: #b5b0a4; }
  .date[data-invalid] { border-color: #e08a68; }
  .note { grid-column: 1 / -1; font-size: 14px; color: #ffb499; }
  .cal { grid-column: 1 / -1; padding: 14px 16px; background: #0c1110; border: 1px solid #6b5a2b; border-radius: 12px; }
  .head { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 16px; margin-bottom: 12px; font-size: 15px; }
  .head b { font-weight: 600; color: #ebcd88; }
  .nav { display: flex; align-items: center; gap: 6px; margin: 0 auto; }
  .nav button { width: 38px; height: 38px; font-size: 22px; line-height: 1; color: #ebcd88; border-radius: 8px; }
  .nav button:hover { background: #2c2614; }
  .nav select { height: 38px; padding: 0 8px; font: inherit; font-size: 14px; color: #f6f0e5; background: #11181a; border: 1px solid #55502f; border-radius: 8px; }
  .close { min-height: 38px; font-size: 14px; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .months { display: grid; grid-template-columns: 1fr 1fr; gap: 24px; max-width: 760px; margin: 0 auto; }
  .month p { margin-bottom: 6px; font-size: 14px; font-weight: 600; text-align: center; }
  .days { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 3px; }
  .days span { font-size: 12px; text-align: center; color: #b5b0a4; }
  .days button { height: 38px; padding: 0; font-size: 14px; font-variant-numeric: tabular-nums; color: #f6f0e5; background: #1a2223; border: 1px solid transparent; border-radius: 6px; }
  .days button:not(.off):hover { border-color: #ebcd88; }
  .days .off { color: #6f716c; background: none; cursor: not-allowed; }
  .days .taken { color: #8f7b72; background: #201a17; text-decoration: line-through; }
  .days .in { background: #4d3f1c; color: #f6e7bf; }
  .days .edge { font-weight: 600; color: #211a0b; background: #cfa953; text-decoration: none; }
  .days .now { box-shadow: inset 0 -2px #f6f0e5; }
  .hint { min-height: 20px; margin-top: 10px; font-size: 13px; text-align: center; color: #c5c0b4; }
  @media (max-width: 700px) { .months { grid-template-columns: 1fr; } .month + .month { display: none; } .days button { height: 42px; } .nav select { font-size: 16px; } }
</style>
