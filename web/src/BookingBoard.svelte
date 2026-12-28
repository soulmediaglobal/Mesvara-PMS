<!-- Tab Booking, kalender 2 mingguan: satu baris per yang disewa, nama tamu di batangnya. Satu kotak mewakili satu malam. -->
<script>
  import { between, shift } from './bookingStats.js';
  import { day, today } from './shared.js';

  // bookings: yang tidak dibatalkan. units: yang bisa disewa sesuai cara sewa, null berarti utuh. onAdd kosong: hanya dilihat.
  let { bookings, units, from, on, picked, roomName, title, onAdd, onOpen, onMove } = $props();

  const DAYS = 14;
  let days = $derived(Array.from({ length: DAYS }, (_, i) => {
    const date = shift(from, i);
    const at = new Date(`${date}T00:00:00Z`);
    const text = (options) => at.toLocaleDateString('id-ID', { ...options, timeZone: 'UTC' });
    return { date, col: i + 2, week: text({ weekday: 'short' }), number: at.getUTCDate(), month: i === 0 || at.getUTCDate() === 1 ? text({ month: 'short' }) : '', weekend: [5, 6].includes(at.getUTCDay()) };
  }));
  let shown = $derived(bookings.filter((b) => b.startOn < shift(from, DAYS) && b.endOn > from));
  // Ditambah baris yang masih punya booking dari cara sewa sebelumnya.
  let ids = $derived.by(() => {
    const list = [...units];
    for (const b of shown) if (!list.includes(b.roomId)) b.roomId === null ? list.unshift(null) : list.push(b.roomId);
    return list;
  });
  const span = (a, b) => `${a + 2} / ${b + 3}`;
  const place = (b) => [Math.max(0, between(from, b.startOn)), Math.min(DAYS - 1, between(from, b.endOn) - 1)];
  let lanes = $derived(ids.map((id) => {
    const shut = Array(DAYS).fill(false);
    for (const b of shown) if (b.roomId !== id && (id === null || b.roomId === null)) for (let i = place(b)[0]; i <= place(b)[1]; i++) shut[i] = true;
    const runs = [];
    shut.forEach((closed, i) => {
      if (!closed) return;
      if (runs.length && runs.at(-1)[1] === i - 1) runs.at(-1)[1] = i;
      else runs.push([i, i]);
    });
    return { id, name: roomName(id), runs, bars: shown.filter((b) => b.roomId === id).map((b) => ({ b, at: span(...place(b)) })) };
  }));
</script>

<h3>2 mingguan</h3>
<div class="move">
  <button type="button" class="edge" onclick={() => onMove(shift(from, -DAYS))}>14 hari sebelumnya</button>
  <button type="button" class="edge" disabled={from === today() && on === from} onclick={() => onMove(today())}>Hari ini</button>
  <button type="button" class="edge" onclick={() => onMove(shift(from, DAYS))}>14 hari berikutnya</button>
  <label>Mulai tanggal <input type="date" value={from} onchange={(e) => e.currentTarget.value && onMove(e.currentTarget.value)} /></label>
</div>
<p class="soft hint">{onAdd ? 'Klik kotak kosong untuk mencatat booking, atau klik nama tamu untuk melihat datanya.' : 'Klik nama tamu untuk melihat datanya.'}</p>
<div class="scroll">
  <div class="calendar">
    <div class="lane">{#each days as d (d.date)}<div class={['day', d.weekend && 'weekend', d.date === today() && 'today', d.date === on && 'on']} style:grid-column={d.col}><span>{d.week}</span><b>{d.number}</b><small>{d.month}</small></div>{/each}</div>
    {#each lanes as u (u.id)}
      <div class="lane">
        <p class="unit">{u.name}</p>
        {#each days as d (d.date)}{#if onAdd}<button type="button" class="cell" style:grid-column={d.col} aria-label="Catat booking {u.name}, {day(d.date)}" onclick={() => onAdd(u.id, d.date)}></button>{:else}<span class="cell" style:grid-column={d.col}></span>{/if}{/each}
        {#each u.runs as r (r[0])}<div class="shut" style:grid-column={span(...r)} title="Tertutup otomatis">{r[1] > r[0] ? 'Tertutup' : ''}</div>{/each}
        {#each u.bars as { b, at } (b.id)}<button type="button" class={['bar', b.kind, b.id === picked && 'picked']} style:grid-column={at} title={title(b)} aria-pressed={b.id === picked} onclick={() => onOpen(b.id)}>{title(b)}</button>{/each}
      </div>
    {/each}
  </div>
</div>
<p class="legend"><span class="a">Terisi tamu</span><span class="b">Diblokir</span><span class="c">Tertutup otomatis</span></p>

<style>
  h3 { margin: 28px 0 12px; }
  .move { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
  .move label { display: flex; align-items: center; gap: 10px; margin-left: auto; font-size: 14px; color: #b5b0a4; }
  .move input { height: 40px; padding: 0 12px; font: inherit; color: #f6f0e5; background: #0c1110; border: 1px solid #766b4c; border-radius: 8px; }
  .hint { margin: 8px 0; }
  .scroll { overflow-x: auto; padding: 2px 2px 8px; }
  .calendar { display: grid; gap: 5px; min-width: 800px; }
  .lane { display: grid; grid-template-columns: 112px repeat(14, minmax(0, 1fr)); gap: 3px; align-items: center; }
  .lane > * { grid-row: 1; }
  .day { display: grid; justify-items: center; align-self: start; padding: 4px 0; font-size: 13px; line-height: 1.35; color: #c5c0b4; border-radius: 6px; }
  .day b { font-size: 15px; font-weight: 600; }
  .day small { min-height: 16px; font-size: 12px; }
  .day.weekend { color: #ebcd88; }
  .day.today { background: #2c2614; }
  .day.on b { text-decoration: underline; text-decoration-thickness: 2px; text-underline-offset: 3px; }
  .unit { grid-column: 1; padding-right: 8px; font-size: 14px; font-weight: 600; line-height: 1.25; overflow-wrap: anywhere; }
  .cell { height: 40px; background: #12191a; border-radius: 6px; }
  .cell:hover { background: #2c2614; }
  .shut { z-index: 1; display: flex; align-items: center; height: 40px; padding: 0 10px; overflow: hidden; font-size: 13px; white-space: nowrap; color: #c5c0b4; background: #2a3231; border-radius: 6px; }
  .bar { z-index: 1; min-width: 0; height: 40px; padding: 0 10px; overflow: hidden; font-size: 14px; font-weight: 600; text-align: left; text-overflow: ellipsis; white-space: nowrap; color: #211a0b; background: #cfa953; border: 2px solid #cfa953; border-radius: 6px; }
  .bar.blokir { color: #ffd9c4; background: #4a3524; border-color: #e0a27f; }
  .bar.picked { border-color: #f6f0e5; }
  .legend { display: flex; flex-wrap: wrap; gap: 8px 20px; margin-top: 10px; font-size: 13px; color: #c5c0b4; }
  .legend span::before { content: ''; display: inline-block; width: 14px; height: 14px; margin-right: 8px; vertical-align: -2px; background: #cfa953; border-radius: 3px; }
  .legend .b::before { background: #4a3524; outline: 1px solid #e0a27f; }
  .legend .c::before { background: #2a3231; outline: 1px solid #66706d; }
  @media (max-width: 640px) {
    .move label { margin: 0; }
    .move input { font-size: 16px; }
    .lane { grid-template-columns: 84px repeat(14, minmax(0, 1fr)); }
    .unit { position: sticky; left: 0; z-index: 2; align-self: stretch; display: flex; align-items: center; background: #0b1011; }
  }
</style>
