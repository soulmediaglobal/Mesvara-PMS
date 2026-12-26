<!-- Tab Booking, kalender tiga bulan: sebelumnya, tengah, dan berikutnya. Satu kotak mewakili satu malam. -->
<script>
  import { addMonths, monthOf, nightOf, shift, summarize } from './bookingStats.js';
  import { day, today } from './shared.js';

  let { bookings, slots, center, on, since, onPick, onMove } = $props();

  const now = today();
  const name = (first) => new Date(`${first}T00:00:00Z`).toLocaleDateString('id-ID', { month: 'long', year: 'numeric', timeZone: 'UTC' });
  let split = $derived(slots.length > 1);
  let months = $derived([-1, 0, 1].map((n) => {
    const first = addMonths(center, n);
    const next = addMonths(first, 1);
    const sum = summarize(bookings, slots, first, next, since);
    const days = [];
    for (let date = first; date < next; date = shift(date, 1)) {
      const night = nightOf(bookings, slots, date);
      const state = night.guest === night.all ? 'full' : night.guest ? 'part' : night.blocked === night.all ? 'shut' : night.blocked ? 'some' : '';
      const text = split ? `${night.guest} dari ${night.all} kamar terisi${night.blocked ? `, ${night.blocked} diblokir` : ''}` : { full: 'terisi', shut: 'diblokir' }[state] ?? 'kosong';
      days.push({ date, state, night, text, weekend: [5, 6].includes(new Date(`${date}T00:00:00Z`).getUTCDay()) });
    }
    const label = first === monthOf(now) ? 'Bulan berjalan' : center === monthOf(now) ? (n < 0 ? 'Bulan sebelumnya' : 'Bulan berikutnya') : '';
    return { first, days, label, current: first === monthOf(now), lead: (new Date(`${first}T00:00:00Z`).getUTCDay() + 6) % 7, share: sum.available ? Math.round((sum.nights / sum.available) * 100) : 0 };
  }));
</script>

<div class="bar">
  <h3>3 bulan</h3>
  <div class="buttons">
    <button type="button" class="edge" onclick={() => onMove(addMonths(center, -1))}>Bulan sebelumnya</button>
    <button type="button" class="edge" disabled={center === monthOf(now) && on === now} onclick={() => onMove(monthOf(now))}>Hari ini</button>
    <button type="button" class="edge" onclick={() => onMove(addMonths(center, 1))}>Bulan berikutnya</button>
  </div>
</div>
<div class="months">
  {#each months as m (m.first)}
    <div class={['month', m.current && 'current']}>
      <p class="soft tagline">{m.label}</p>
      <div class="title"><b>{name(m.first)}</b><span class="soft">{m.share}% terisi</span></div>
      <div class="days">
        {#each ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min'] as d (d)}<span class="head">{d}</span>{/each}
        {#each m.days as d, i (d.date)}
          <button type="button" class={['day', d.state, split && 'split', d.weekend && 'weekend', d.date === now && 'now', d.date === on && 'on']} style:grid-column-start={i === 0 ? m.lead + 1 : undefined}
            aria-pressed={d.date === on} aria-label="{day(d.date)}, {d.text}" title={d.text} onclick={() => onPick(d.date)}>{Number(d.date.slice(8))}{#if split}<small>{d.night.guest || d.night.blocked ? `${d.night.guest}/${d.night.all}` : ''}</small>{/if}</button>
        {/each}
      </div>
    </div>
  {/each}
</div>
<p class="legend"><span class="a">{split ? 'Semua kamar terisi' : 'Terisi'}</span>{#if split}<span class="b">Sebagian terisi</span>{/if}<span class="c">Diblokir</span><span class="d">Hari ini</span></p>

<style>
  .bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 20px; margin: 28px 0 12px; }
  .buttons { display: flex; flex-wrap: wrap; gap: 8px; }
  .months { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 270px), 1fr)); gap: 12px; }
  .month { min-width: 0; padding: 12px 14px 14px; background: #11181a; border: 1px solid #2f3735; border-radius: 12px; }
  .month.current { border-color: #cfa953; }
  .tagline { min-height: 20px; }
  .title { display: flex; align-items: baseline; justify-content: space-between; gap: 10px; margin-bottom: 8px; font-size: 15px; }
  .title b { font-weight: 600; }
  .days { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 4px; }
  .head { padding-bottom: 2px; font-size: 12px; text-align: center; color: #b5b0a4; }
  .day { display: grid; place-content: center; justify-items: center; height: 34px; padding: 0; font-size: 14px; line-height: 1.15; font-variant-numeric: tabular-nums; color: #dcd6c9; background: #1a2223; border: 1px solid transparent; border-radius: 6px; }
  .day.split { height: 42px; }
  .day small { min-height: 13px; font-size: 11px; }
  .day.weekend { color: #ebcd88; }
  .day:hover { border-color: #8b7a4e; }
  .day.full { font-weight: 600; color: #211a0b; background: #cfa953; }
  .day.part { color: #f6e7bf; background: #5c4a1f; }
  .day.shut { color: #ffd9c4; background: #4a3524; border-color: #e0a27f; }
  .day.some { border-color: #e0a27f; }
  .day.now { box-shadow: inset 0 -3px #f6f0e5; }
  .day.on { outline: 2px solid #f6f0e5; outline-offset: 1px; }
  .legend { display: flex; flex-wrap: wrap; gap: 8px 20px; margin-top: 10px; font-size: 13px; color: #c5c0b4; }
  .legend span::before { content: ''; display: inline-block; width: 14px; height: 14px; margin-right: 8px; vertical-align: -2px; background: #cfa953; border-radius: 3px; }
  .legend .b::before { background: #5c4a1f; }
  .legend .c::before { background: #4a3524; outline: 1px solid #e0a27f; }
  .legend .d::before { background: #1a2223; box-shadow: inset 0 -3px #f6f0e5; }
</style>
