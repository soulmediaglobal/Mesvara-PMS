<!-- Tab Booking, ringkasan: empat angka utama, pendapatan per bulan, dan asal booking. Periodenya mengikuti tanggal yang dipilih di kalender. -->
<script>
  import { addMonths, monthOf, periodOf, PERIODS, shift, summarize } from './bookingStats.js';
  import { day, rupiah } from './shared.js';

  let { bookings, slots, on, since } = $props();
  let kind = $state('Bulanan');

  const COLORS = { Langsung: '#cfa953', Airbnb: '#d9756b', 'Booking.com': '#5b7fd6', Agoda: '#5f9f97', Traveloka: '#8cc3ea', 'Tiket.com': '#9a86d8', 'Trip.com': '#d58ab5', Vilacation: '#93b765', Lainnya: '#9aa19d' };
  const short = new Intl.NumberFormat('id-ID', { notation: 'compact', maximumFractionDigits: 1 });
  const month = (date, options) => new Date(`${date}T00:00:00Z`).toLocaleDateString('id-ID', { ...options, timeZone: 'UTC' });
  const unit = $derived(slots.length > 1 ? 'malam kamar' : 'malam');

  let range = $derived(periodOf(kind, on));
  let sum = $derived(summarize(bookings, slots, ...range, since));
  let label = $derived({
    Harian: day(on),
    Mingguan: `${day(range[0])} sampai ${day(shift(range[1], -1))}`,
    Bulanan: month(on, { month: 'long', year: 'numeric' }),
    Tahunan: `Tahun ${on.slice(0, 4)}`,
  }[kind]);
  let tiles = $derived([
    ['Malam terisi', sum.available ? `${Math.round((sum.nights / sum.available) * 100)}%` : '-', `${sum.nights} dari ${sum.available} ${unit}`],
    ['Pendapatan', rupiah.format(sum.gross), 'Sebelum komisi'],
    ['Komisi OTA', rupiah.format(sum.commission), sum.gross ? `${Math.round((sum.commission / sum.gross) * 100)}% dari pendapatan` : 'Belum ada pendapatan'],
    ['Uang bersih', rupiah.format(sum.net), 'Setelah komisi OTA'],
  ]);

  // Tahunan menampilkan 12 bulan di tahun itu, selain itu 4 bulan ke belakang sampai 1 bulan ke depan.
  let months = $derived(Array.from({ length: kind === 'Tahunan' ? 12 : 6 }, (_, i) => {
    const first = kind === 'Tahunan' ? addMonths(range[0], i) : addMonths(monthOf(on), i - 4);
    const { gross, commission, net } = summarize(bookings, slots, first, addMonths(first, 1));
    return { first, gross, commission, net };
  }));
  let top = $derived(Math.max(...months.map((m) => m.gross), 1));

  let slices = $derived.by(() => {
    const all = sum.sources.reduce((n, s) => n + s.nights, 0);
    let from = 0;
    return sum.sources.map((s) => {
      const start = from / all;
      from += s.nights;
      return { ...s, start, end: from / all, color: COLORS[s.name] ?? COLORS.Lainnya };
    });
  });
  const point = (share) => `${50 + 48 * Math.sin(2 * Math.PI * share)} ${50 - 48 * Math.cos(2 * Math.PI * share)}`;
  const slice = (s) => `M50 50L${point(s.start)}A48 48 0 ${s.end - s.start > 0.5 ? 1 : 0} 1 ${point(s.end)}Z`;
</script>

<div class="period">
  <div class="pick" role="group" aria-label="Periode ringkasan">{#each PERIODS as p (p)}<button type="button" class={p === kind && 'on'} aria-pressed={p === kind} onclick={() => (kind = p)}>{p}</button>{/each}</div>
  <p>{label}</p>
</div>
<div class="tiles">
  {#each tiles as [name, value, note] (name)}<div class="tile"><p class="soft">{name}</p><b>{value}</b><p class="soft">{note}</p></div>{/each}
</div>
{#if sum.missing}<p class="warn missing">{sum.missing} booking dari OTA belum ada komisinya, jadi uang bersihnya masih terlalu besar.</p>{/if}
<div class="charts">
  <div class="tile">
    <h3>Pendapatan per bulan</h3>
    <p class="soft key"><span style:--c="#cfa953">Uang bersih</span><span style:--c="#5f9f97">Komisi OTA</span></p>
    <div class="bars">
      {#each months as m (m.first)}
        <div class={['column', m.first === monthOf(on) && 'now']} title="{month(m.first, { month: 'long', year: 'numeric' })}: pendapatan {rupiah.format(m.gross)}, komisi {rupiah.format(m.commission)}, bersih {rupiah.format(m.net)}">
          <span class="amount">{m.gross ? short.format(m.gross) : '-'}</span>
          {#if m.commission > 0}<i class="fee" style:height="{(m.commission / top) * 120}px"></i>{/if}
          <i class={['net', !m.commission && 'cap']} style:height="{(m.net / top) * 120}px"></i>
          <span class="name">{month(m.first, { month: 'short' })}</span>
        </div>
      {/each}
    </div>
  </div>
  <div class="tile">
    <h3>Asal booking</h3>
    <p class="soft key">Menurut jumlah malam, {label}</p>
    {#if slices.length}
      <div class="origin">
        <svg viewBox="0 0 100 100" width="150" height="150" role="img" aria-label="Asal booking: {slices.map((s) => `${s.name} ${s.percent} persen`).join(', ')}">
          {#if slices.length === 1}<circle cx="50" cy="50" r="48" fill={slices[0].color} />
          {:else}{#each slices as s (s.name)}<path d={slice(s)} fill={s.color} stroke="#11181a" stroke-width="1.5" stroke-linejoin="round" />{/each}{/if}
        </svg>
        <ul>{#each slices as s (s.name)}<li><i style:background={s.color}></i><div><span>{s.name}</span><p class="soft">{s.nights} {unit}, bersih {rupiah.format(s.net)}</p></div><b>{s.percent}%</b></li>{/each}</ul>
      </div>
    {:else}<p class="soft none">Belum ada booking tamu di periode ini.</p>{/if}
  </div>
</div>

<style>
  .period { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; margin-bottom: 12px; font-size: 14px; color: #ebcd88; }
  .pick { display: flex; flex-wrap: wrap; gap: 6px; }
  .pick button { min-height: 36px; padding: 0 14px; font-size: 14px; font-weight: 600; color: #e7e1d5; border: 1px solid #55502f; border-radius: 8px; }
  .pick button:hover { background: #2c2614; }
  .pick button.on { color: #211a0b; background: #cfa953; border-color: #cfa953; }
  .tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 12px; }
  .tile { min-width: 0; padding: 14px 16px; background: #11181a; border: 1px solid #2f3735; border-radius: 12px; }
  .tiles b { display: block; margin: 2px 0; font-size: 20px; font-weight: 600; font-variant-numeric: tabular-nums; color: #f0d99f; overflow-wrap: anywhere; }
  .missing { margin-top: 10px; font-size: 13px; }
  .charts { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 340px), 1fr)); gap: 12px; margin-top: 12px; }
  .key { margin: 4px 0 12px; }
  .key span { margin-right: 16px; }
  .key span::before { content: ''; display: inline-block; width: 10px; height: 10px; margin-right: 6px; background: var(--c); border-radius: 2px; }
  .bars { display: flex; gap: 4px; }
  .column { flex: 1 1 0; min-width: 0; display: flex; flex-direction: column; align-items: center; justify-content: flex-end; height: 172px; }
  .column i { width: min(26px, 70%); }
  .fee { margin-bottom: 2px; background: #5f9f97; border-radius: 4px 4px 0 0; }
  .net { background: #cfa953; }
  .net.cap { border-radius: 4px 4px 0 0; }
  .amount { margin-bottom: 4px; font-size: 12px; white-space: nowrap; color: #c5c0b4; }
  .name { width: 100%; margin-top: 6px; padding-top: 4px; font-size: 13px; text-align: center; color: #b5b0a4; border-top: 1px solid #3b4240; }
  .now .name { font-weight: 600; color: #ebcd88; }
  .origin { display: flex; flex-wrap: wrap; align-items: center; gap: 12px 20px; }
  .origin svg { flex: none; }
  ul { flex: 1 1 200px; min-width: 0; margin: 0; padding: 0; list-style: none; }
  li { display: flex; align-items: flex-start; gap: 10px; padding: 6px 0; font-size: 14px; border-bottom: 1px solid #2b3231; }
  li:last-child { border-bottom: 0; }
  li i { flex: none; width: 10px; height: 10px; margin-top: 6px; border-radius: 2px; }
  li div { flex: 1; min-width: 0; }
  li b { font-weight: 600; font-variant-numeric: tabular-nums; color: #f0d99f; }
  .none { padding: 24px 0; }
  @media (max-width: 640px) {
    .tiles { grid-template-columns: 1fr 1fr; gap: 8px; }
    .tiles .tile { padding: 12px; }
    .tiles b { font-size: 16px; }
    .column .amount { font-size: 11px; }
  }
</style>
