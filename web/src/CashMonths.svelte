<!-- Tab Pencatatan Arus Kas, grafik per bulan: uang masuk ke atas, keluar ke bawah, lalu isi dompet dan duit gantung di akhir bulan itu. -->
<script>
  import { rupiah } from './shared.js';

  // bars: { month, masuk, keluar, money, ota }, money null kalau pencatatan belum dimulai atau bulannya belum tiba. selected kosong berarti seluruh periode. ota: tampilkan duit gantung.
  let { bars, selected, ota, onChoose } = $props();

  const short = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 1 });
  /** Dalam juta, satu angka di belakang koma. Angka lengkapnya ada di title dan di bawah grafik. */
  const juta = (n) => (n === null ? '-' : short.format(n / 1e6));
  const name = (m, options) => new Date(`${m}-01T00:00:00Z`).toLocaleDateString('id-ID', { ...options, timeZone: 'UTC' });
  let top = $derived(Math.max(1, ...bars.flatMap((b) => [b.masuk, b.keluar])));
  const tall = (n) => `${n > 0 ? Math.max(2, Math.round((n / top) * 64)) : 0}px`;
  let all = $derived({ masuk: bars.reduce((n, b) => n + b.masuk, 0), keluar: bars.reduce((n, b) => n + b.keluar, 0), last: bars.findLast((b) => b.money !== null) });
  const say = (label, b) => `${label}: masuk ${rupiah.format(b.masuk)}, keluar ${rupiah.format(b.keluar)}, dompet ${b.money === null ? 'belum ada' : rupiah.format(b.money)}${ota && b.ota !== null ? `, duit gantung ${rupiah.format(b.ota)}` : ''}`;
</script>

<p class="soft unit">Dalam juta rupiah. Klik bulan untuk melihat isinya.</p>
<div class="scroll">
  <div class="chart" role="group" aria-label="Arus kas per bulan">
    <div class="labels" aria-hidden="true"><span></span><span class="up">Masuk</span><span class="down">Keluar</span><span>Dompet</span>{#if ota}<span>Gantung</span>{/if}</div>
    {#each bars as b (b.month)}
      <button type="button" class={selected === b.month ? 'on' : ''} aria-pressed={selected === b.month} aria-label={say(name(b.month, { month: 'long', year: 'numeric' }), b)} title={say(name(b.month, { month: 'long' }), b)} onclick={() => onChoose(b.month)}>
        <span class="name">{name(b.month, { month: 'short' })}</span>
        <span class="up"><small>{b.money === null ? '' : juta(b.masuk)}</small><i style:height={tall(b.masuk)}></i></span>
        <span class="down"><i style:height={tall(b.keluar)}></i><small>{b.money === null ? '' : juta(b.keluar)}</small></span>
        <span class="money">{juta(b.money)}</span>
        {#if ota}<span class="ota">{juta(b.ota)}</span>{/if}
      </button>
    {/each}
    <button type="button" class={['all', selected === '' && 'on']} aria-pressed={selected === ''} onclick={() => onChoose('')}>
      <span class="name">Total</span><span class="up"><small>{juta(all.masuk)}</small></span><span class="down"><small>{juta(all.keluar)}</small></span><span class="money">{juta(all.last?.money ?? null)}</span>{#if ota}<span class="ota">{juta(all.last?.ota ?? null)}</span>{/if}
    </button>
  </div>
</div>

<style>
  .unit { margin: 16px 0 6px; }
  .scroll { overflow-x: auto; }
  .chart { display: flex; min-width: min-content; font-size: 14px; font-variant-numeric: tabular-nums; }
  .chart > * { display: flex; flex-direction: column; }
  .labels { position: sticky; left: 0; z-index: 1; flex: 0 0 66px; background: #0b1011; font-size: 13px; color: #b5b0a4; }
  button { flex: 1 1 0; min-width: 48px; padding: 0; text-align: center; color: inherit; }
  button:hover { background: rgb(216 174 82 / 0.06); }
  .on { background: #211d11; box-shadow: inset 0 3px #cfa953; }
  .chart > * > span:not(.up, .down) { height: 32px; line-height: 32px; border-top: 1px solid #1f2625; }
  .chart > * > span:first-child { border: 0; }
  .name { font-weight: 600; }
  .up, .down { display: flex; flex-direction: column; align-items: center; height: 86px; }
  .up { justify-content: flex-end; border-bottom: 1px solid #55502f; }
  .labels :is(.up, .down) { align-items: flex-start; }
  i { display: block; width: min(34px, 60%); }
  .up i { background: #5f9d6b; border-radius: 3px 3px 0 0; }
  .down i { background: #cf6549; border-radius: 0 0 3px 3px; }
  small { font-size: 13px; line-height: 20px; }
  .up small { color: #a9d6a5; }
  .down small { color: #f0a58a; }
  .money { font-weight: 600; }
  .ota { color: #e9b98a; }
  .all { border-left: 1px solid #3b4240; }
  @media (max-width: 760px) { .labels { flex-basis: 58px; } }
</style>
