<!-- Papan villa di Beranda: keadaan tiap villa hari ini, dan isi 7 malam ke depan. Hanya dibaca. -->
<script>
  import { between, nightOf, shift, slotsOf } from './bookingStats.js';
  import { api, day, problem } from './shared.js';

  let { date, open } = $props();

  const NIGHTS = 7;
  const AHEAD = 60; // sejauh ini tamu berikutnya dicari
  const FIRST = 6; // sisanya di balik "Tampilkan semua"
  let villas = $state.raw(null);
  let error = $state('');
  let all = $state(false);

  async function load() {
    error = '';
    const on = date;
    const list = await api('GET', '/api/property');
    if (list.status !== 200) return void (error = problem(list.status));
    const parts = await Promise.all(list.data.properties.filter((u) => u.operationalOn <= shift(on, NIGHTS)).map(async (u) => {
      const base = `/api/property/${u.id}`;
      const [detail, booked] = await Promise.all([api('GET', base), api('GET', `${base}/booking?dari=${shift(on, -1)}&sampai=${shift(on, AHEAD)}`)]);
      const bad = [detail, booked].find((p) => p.status !== 200);
      return bad ? { bad: bad.status } : { id: u.id, name: u.name, to: `/management-property/${u.slug || u.id}/booking`, property: detail.data.property, bookings: booked.data.bookings.filter((b) => !b.cancelled) };
    }));
    const bad = parts.find((p) => p.bad);
    if (bad) error = problem(bad.bad);
    else villas = parts;
  }
  $effect(() => {
    date;
    load();
  });

  const names = (list) => list.slice(0, 2).map((b) => b.guestName || 'Tanpa nama').join(', ') + (list.length > 2 ? `, dan ${list.length - 2} lainnya` : '');
  const at = (time) => (time ? ` ${time}` : '');
  /** Keadaan hari ini. rank: yang ada kegiatan hari ini tampil lebih dulu. */
  function stateOf({ bookings, property }, on) {
    const guests = bookings.filter((b) => b.kind === 'tamu');
    const arrive = guests.filter((b) => b.startOn === on);
    const leave = guests.filter((b) => b.endOn === on);
    const stay = guests.filter((b) => b.startOn < on && on < b.endOn);
    const shut = bookings.find((b) => b.kind === 'blokir' && b.startOn <= on && on < b.endOn);
    const next = guests.filter((b) => b.startOn > on).sort((a, b) => a.startOn.localeCompare(b.startOn))[0];
    const { checkIn, checkOut } = property.info;
    if (arrive.length && leave.length) return { rank: 0, tone: 'busy', title: 'Ganti tamu hari ini', lines: [`Pulang${at(checkOut)}: ${names(leave)}`, `Datang${at(checkIn)}: ${names(arrive)}`] };
    if (arrive.length) return { rank: 1, tone: 'busy', title: `Tamu datang${at(checkIn)}`, lines: [names(arrive), arrive.length === 1 ? `${between(arrive[0].startOn, arrive[0].endOn)} malam` : ''] };
    if (leave.length) return { rank: 2, tone: 'busy', title: `Tamu pulang${at(checkOut)}`, lines: [names(leave), next ? `Berikutnya ${day(next.startOn)}` : 'Belum ada tamu berikutnya'] };
    if (stay.length) return { rank: 3, tone: 'full', title: 'Terisi', lines: [names(stay), `Sampai ${day(stay.map((b) => b.endOn).sort()[0])}`] };
    if (shut) return { rank: 4, tone: 'shut', title: 'Diblokir', lines: [shut.reason, `Sampai ${day(shift(shut.endOn, -1))}`] };
    return { rank: 5, tone: 'free', title: 'Kosong', lines: [next ? `Tamu berikutnya ${day(next.startOn)}` : `Belum ada booking ${AHEAD} hari ke depan`] };
  }
  let days = $derived(Array.from({ length: NIGHTS }, (_, i) => shift(date, i)));
  let board = $derived((villas ?? []).map((v) => {
    const slots = slotsOf(v.property);
    return { ...v, now: stateOf(v, date), nights: days.map((on) => {
      const n = nightOf(v.bookings, slots, on);
      const kind = n.guest === n.all ? 'full' : n.guest ? 'part' : n.blocked ? 'shut' : 'free';
      return { on, kind, text: n.guest && n.all > 1 ? `${n.guest}/${n.all}` : '', name: { full: 'Terisi', part: `${n.guest} dari ${n.all} kamar terisi`, shut: 'Diblokir', free: 'Kosong' }[kind] };
    }) };
  }).sort((a, b) => a.now.rank - b.now.rank || a.name.localeCompare(b.name)));
  let shown = $derived(all ? board : board.slice(0, FIRST));
  let empty = $derived(board.reduce((n, v) => n + v.nights.filter((x) => x.kind === 'free').length, 0));
  const week = (on) => new Date(`${on}T00:00:00Z`).toLocaleDateString('id-ID', { weekday: 'short', timeZone: 'UTC' });
</script>

<section>
  <h2>Villa hari ini</h2>
  {#if error}<p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if !villas}<p class="soft">Memuat…</p>
  {:else if !board.length}<p class="soft">Belum ada villa yang beroperasi.</p>
  {:else}
    <div class="cards">
      {#each shown as v (v.id)}
        <a class={['card', v.now.tone]} href={v.to} onclick={(e) => open(e, v.to)}><b>{v.name}</b><span class="what">{v.now.title}</span>{#each v.now.lines.filter(Boolean) as line (line)}<span class="soft">{line}</span>{/each}</a>
      {/each}
    </div>

    <div class="head"><h2>{NIGHTS} malam ke depan</h2><p class="soft">{empty ? `${empty} malam masih kosong` : 'Semua malam terisi'}</p></div>
    <table>
      <thead><tr><th><span class="hide">Villa</span></th>{#each days as on (on)}<th class={on === date && 'today'}>{week(on)}<b>{Number(on.slice(8))}</b></th>{/each}</tr></thead>
      <tbody>
        {#each shown as v (v.id)}
          <tr><th><a href={v.to} onclick={(e) => open(e, v.to)}>{v.name}</a></th>
            {#each v.nights as n (n.on)}<td><span class={['night', n.kind]} title="{v.name}, {day(n.on)}: {n.name}">{n.text}<span class="hide">{n.name}</span></span></td>{/each}</tr>
        {/each}
      </tbody>
    </table>
    <p class="keys soft"><span><i class="full"></i>Terisi</span><span><i class="part"></i>Sebagian kamar</span><span><i class="shut"></i>Diblokir</span><span><i class="free"></i>Kosong</span></p>
    {#if board.length > FIRST}<button type="button" class="edge" onclick={() => (all = !all)}>{all ? 'Ringkas' : `Tampilkan semua (${board.length} villa)`}</button>{/if}
  {/if}
</section>

<style>
  h2 { margin-bottom: 14px; }
  .cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); gap: 12px; }
  .card { display: grid; align-content: start; gap: 2px; min-height: 104px; box-sizing: border-box; padding: 14px 16px; background: #11181a; border: 1px solid #3b4240; border-radius: 12px; overflow-wrap: anywhere; }
  .card:hover { border-color: #8b7a4e; background: #171f20; }
  .card b { font-size: 15px; font-weight: 600; }
  .what { margin: 3px 0 2px; font-size: 14px; font-weight: 600; }
  .busy { border-color: #8b7a4e; }
  .busy .what { color: #ebcd88; }
  .full .what { color: #a9cba8; }
  .shut .what { color: #ffb499; }
  .free .what { color: #dcd6c8; }

  .head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 4px 20px; margin-top: 34px; }
  table { width: calc(100% + 10px); border-collapse: separate; border-spacing: 5px; margin: 0 -5px; table-layout: fixed; }
  th { padding: 0; font-size: 13px; font-weight: 400; color: #b5b0a4; }
  th:first-child { width: 24%; }
  thead b { display: block; font-size: 14px; font-weight: 500; color: #dcd6c8; }
  thead .today, thead .today b { color: #ebcd88; }
  tbody th { text-align: left; font-size: 14px; color: #f6f0e5; overflow-wrap: anywhere; }
  tbody a:hover { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .night { display: grid; place-items: center; height: 32px; font-size: 13px; font-weight: 600; border-radius: 7px; }
  .night, i { box-sizing: border-box; border: 1px solid transparent; }
  :is(.night, i).full { color: #211a0b; background: #cfa953; }
  :is(.night, i).part { color: #f3e3bb; background: #57481f; }
  :is(.night, i).shut { background: repeating-linear-gradient(135deg, #3a2a26 0 5px, #221a19 5px 10px); }
  :is(.night, i).free { background: #0f1617; border-color: #333b39; }
  .keys { display: flex; flex-wrap: wrap; gap: 6px 18px; margin: 10px 0 14px; }
  .keys span { display: flex; align-items: center; gap: 7px; }
  i { width: 14px; height: 14px; border-radius: 4px; }
  .hide { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  @media (max-width: 900px) {
    .cards { grid-template-columns: minmax(0, 1fr); gap: 8px; }
    .card { grid-template-columns: minmax(0, 1fr) auto; gap: 2px 14px; min-height: 0; padding: 12px 14px; }
    .what { margin: 0; text-align: right; }
    .card .soft { grid-column: 1 / -1; }
    .head { margin-top: 28px; }
    table { border-spacing: 3px; margin: 0 -3px; width: calc(100% + 6px); }
    th:first-child { width: 27%; }
    tbody th { font-size: 13px; }
    .night { height: 30px; border-radius: 6px; font-size: 12px; }
    .edge { width: 100%; min-height: 46px; }
  }
</style>
