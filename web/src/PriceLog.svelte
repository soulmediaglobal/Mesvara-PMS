<!-- Tab Pengaturan Harga Sewa, riwayat perubahan harga dan komisi. Terbaru dulu, maksimal 50. -->
<script>
  import { minute, percent, rupiah } from './shared.js';

  let { list } = $props();

  const FIELDS = { weekday: 'base price weekday', weekend: 'base price weekend', weekly: 'base price mingguan', monthly: 'base price bulanan', yearly: 'base price tahunan',
    commission: 'komisi', setWeekday: 'harga weekday', setWeekend: 'harga weekend' };
  function text(l) {
    const show = (v) => (l.field === 'commission' ? `${percent(v)}%` : rupiah.format(v));
    const side = (v) => (v === null ? 'kosong' : show(v));
    return `${l.ota ? `${l.ota}, ` : ''}${l.sold}: ${FIELDS[l.field]} dari ${side(l.previous)} menjadi ${side(l.value)}`;
  }
</script>

{#snippet lines(items)}
  {#each items as l}<p class="log"><span>{text(l)}</span><span class="soft">{minute(l.at)}, {l.by}</span></p>{/each}
{/snippet}

<h2>Riwayat perubahan</h2>
{@render lines(list.slice(0, 5))}
{#if !list.length}<p class="soft pad">Belum ada perubahan yang tercatat.</p>{/if}
{#if list.length > 5}
  <details><summary>Lihat {list.length - 5} perubahan sebelumnya</summary>{@render lines(list.slice(5))}</details>
{/if}

<style>
  h2 { margin: 32px 0 6px; }
  .log { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 2px 18px; padding: 8px 0; font-size: 14px; border-bottom: 1px solid #2b3231; overflow-wrap: anywhere; }
  summary { width: fit-content; padding: 10px 0; font-size: 14px; color: #ebcd88; cursor: pointer; }
</style>
