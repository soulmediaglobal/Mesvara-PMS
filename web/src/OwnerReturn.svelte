<!-- Intisari, bagian Pemilik: hak bagi hasil yang terkumpul dibandingkan dengan investasinya. Dihitung sejak awal, tidak ikut periode. -->
<script>
  import { returnOf } from './cashStats.js';
  import { day, page, rupiah } from './shared.js';

  let { cash, otaOf, property, home, open } = $props();

  let data = $derived(returnOf(cash, otaOf));
  let noted = $derived(cash.investments.reduce((n, i) => n + i.amount, 0));
  let hover = $state(-1);
  const label = (m, month = 'long') => (m ? new Date(`${m}-01T00:00:00Z`).toLocaleDateString('id-ID', { month, year: 'numeric', timeZone: 'UTC' }) : 'Sebelum pencatatan');
  const SOURCES = { profile: 'Modal awal dari catatan di Profile.', tahap3: 'Modal awal dari tahap 3 Pendaftaran Property.', kas: 'Modal awal dari Arus Kas.' };
  // Dibulatkan ke bawah, supaya tidak tertulis 100% sebelum benar-benar balik modal.
  let percent = $derived(data?.invest > 0 ? (Math.floor((data.earned / data.invest) * 1000) / 10).toLocaleString('id-ID') : '0');

  const W = 1000;
  const H = 230;
  const PAD = 14;
  const BASE = H - 30;
  let top = $derived(Math.max(1, ...(data?.points ?? []).map((p) => Math.max(p.earned, p.invest ?? 0))) * 1.12);
  const x = (i) => PAD + (i / (data.points.length - 1)) * (W - 2 * PAD);
  const y = (n) => BASE - (Math.max(0, n) / top) * (BASE - 12);
  let curve = $derived(data?.points.map((p, i) => `${x(i)},${y(p.earned)}`).join(' '));
  // Investasi berubah di bulan transaksinya, jadi garisnya bertangga.
  let goal = $derived(!data || data.invest === null ? '' : data.points.map((p, i) => (i ? `H${x(i)}V${y(p.invest)}` : `M${x(0)} ${y(p.invest)}`)).join(''));
  let hit = $derived(!data?.bep ? -1 : data.bep === 'awal' ? 0 : data.points.findIndex((p) => p.month === data.bep));
  let marks = $derived.by(() => {
    const last = (data?.points.length ?? 1) - 1;
    const step = Math.max(1, Math.ceil(last / 5));
    return Array.from({ length: last }, (_, i) => i + 1).filter((i) => i === last || ((i - 1) % step === 0 && last - i >= step * 0.7));
  });
  let shown = $derived(data?.points[hover] ?? data?.points.at(-1));
</script>

<h3>Pemilik</h3>
{#if !data}
  <p class="soft">Muncul setelah Pencatatan Arus Kas dimulai dan persentase bagi hasil di PKS terisi.</p>
{:else}
  <p class="soft">Sejak mulai pencatatan {day(cash.startedOn)}, tidak mengikuti periode di atas.</p>
  <dl>
    <div><dt>Nilai investasi</dt><dd class={data.invest === null ? 'none' : ''}>{data.invest === null ? 'Belum diisi' : rupiah.format(data.invest)}</dd></div>
    <div><dt>Hak bagi hasil</dt><dd>{rupiah.format(data.earned)}</dd></div>
    <div><dt>Keuntungan</dt><dd class={data.bep ? '' : 'none'}>{data.bep ? rupiah.format(data.profit) : data.invest === null ? '-' : 'Belum ada'}</dd></div>
  </dl>
  {#if data.invest === null}
    <p class="warn">{data.mustSplit ? `Investasi tahap 3 dipakai bersama ${cash.siblings + 1} property, jadi bagian property ini perlu diisi.` : 'Nilai investasi belum diisi, jadi BEP belum bisa dihitung.'} <a href={home} onclick={(e) => { page.jump = 'modal'; open(e, home); }}>Isi Modal Pemilik di Profile</a></p>
  {:else if data.bep}
    <p class="good">{data.bep === 'awal' ? 'Sudah BEP sebelum pencatatan dimulai' : `Sudah BEP sejak ${label(data.bep)}`}</p>
  {:else if data.invest > 0}
    <p class="warn">Belum BEP, baru {percent}%. Kurang {rupiah.format(data.invest - data.earned)}</p>
  {/if}
  {#if data.invest !== null && cash.siblings && cash.capital && cash.siblingInvest + noted !== cash.capital}
    <p class="warn">Investasi semua property di pendaftaran ini baru {rupiah.format(cash.siblingInvest + noted)}, sedangkan tahap 3 mencatat {rupiah.format(cash.capital)}.</p>
  {/if}

  <p class="read" aria-hidden="true"><b>{label(shown.month)}</b> hak terkumpul {rupiah.format(shown.earned)}{shown.invest === null ? '' : `, investasi ${rupiah.format(shown.invest)}`}</p>
  <svg viewBox="0 0 {W} {H}" role="img" aria-label="Kurva balik modal {property.name}. Hak bagi hasil terkumpul {rupiah.format(data.earned)}{data.invest === null ? '' : ` dari investasi ${rupiah.format(data.invest)}`}." onmouseleave={() => (hover = -1)}>
    <line x1={PAD} y1={BASE} x2={W - PAD} y2={BASE} stroke="#3b4240" />
    <polygon points="{x(0)},{BASE} {curve} {x(data.points.length - 1)},{BASE}" fill="#c2922e" fill-opacity="0.14" />
    {#if goal}<path d={goal} fill="none" stroke="#f6f0e5" stroke-width="2" stroke-dasharray="7 6" />{/if}
    <polyline points={curve} fill="none" stroke="#c2922e" stroke-width="3" stroke-linejoin="round" />
    {#if hit >= 0}<line x1={x(hit)} y1={y(data.points[hit].earned)} x2={x(hit)} y2={BASE} stroke="#8fd0a5" stroke-width="1.5" /><circle cx={x(hit)} cy={y(data.points[hit].earned)} r="7" fill="#8fd0a5" stroke="#11181a" stroke-width="2" />{/if}
    {#if hover >= 0}<circle cx={x(hover)} cy={y(data.points[hover].earned)} r="5" fill="#f0d99f" />{/if}
    {#each marks as i, n (i)}<text class={n % 2 && i !== data.points.length - 1 ? 'less' : ''} x={x(i)} y={H - 8} text-anchor={i === data.points.length - 1 ? 'end' : i === 1 && x(1) < 60 ? 'start' : 'middle'}>{label(data.points[i].month, 'short')}</text>{/each}
    {#each data.points as p, i (p.month)}{@const wide = (W - 2 * PAD) / (data.points.length - 1)}<rect role="presentation" x={x(i) - wide / 2} y="0" width={wide} height={H} fill="transparent" onmouseenter={() => (hover = i)} />{/each}
  </svg>
  <p class="key"><span><i class="earned"></i>Hak bagi hasil terkumpul</span>{#if goal}<span><i class="dash"></i>Nilai investasi</span>{/if}{#if hit >= 0}<span><i class="dot"></i>BEP</span>{/if}</p>
  <p class="soft">Modal operasional villa, tanpa tanah dan bangunan. {SOURCES[data.source] ?? ''}</p>
{/if}

<style>
  h3 { margin-bottom: 10px; }
  dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 170px), 1fr)); gap: 8px 24px; margin: 12px 0 8px; }
  dt { font-size: 13px; color: #b5b0a4; }
  dd { margin: 0; font-size: 20px; font-weight: 600; font-variant-numeric: tabular-nums; color: #f0d99f; }
  dd.none { color: #c5c0b4; }
  a { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .good, .warn { font-size: 14px; }
  .read { margin-top: 12px; font-size: 13px; color: #c5c0b4; }
  .read b { font-weight: 600; color: #ebcd88; }
  svg { display: block; width: 100%; height: auto; margin-top: 4px; }
  text { font-family: inherit; font-size: 14px; fill: #b5b0a4; }
  .key { display: flex; flex-wrap: wrap; gap: 4px 16px; margin: 6px 0; font-size: 13px; color: #c5c0b4; }
  .key span { display: flex; align-items: center; gap: 7px; }
  .key i { width: 16px; height: 3px; background: #c2922e; }
  .key .dash { height: 0; background: none; border-top: 2px dashed #f6f0e5; }
  .key .dot { width: 10px; height: 10px; background: #8fd0a5; border-radius: 50%; }
  @media (max-width: 640px) { text { font-size: 30px; } .less { display: none; } }
</style>
