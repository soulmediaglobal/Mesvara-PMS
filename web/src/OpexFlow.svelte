<!-- Sankey OPEX: dari villa ke kategori. Tebal pita sesuai nominalnya. -->
<script>
  import { rupiah } from './shared.js';

  // villas: { id, name, color, categories: [{ name, amount }] }. categories: total per kategori, dari yang terbesar.
  let { villas, categories } = $props();

  const TALL = 210; // tinggi semua pita kalau dijumlahkan
  const LEFT = 98;
  const RIGHT = 158;
  const NODE = 9;
  let width = $state(440);

  let total = $derived(categories.reduce((n, c) => n + c.amount, 0));
  let chart = $derived.by(() => {
    const thick = (n) => (n / total) * TALL;
    // Tiap label butuh ruang sendiri, jadi yang kecil tetap diberi jarak.
    const place = (list, least) => {
      let y = 0;
      return list.map((item) => {
        const size = thick(item.amount);
        const slot = Math.max(least, size + 8);
        const out = { ...item, size, y: y + (slot - size) / 2, slot, next: y + (slot - size) / 2 };
        y += slot;
        return out;
      });
    };
    const right = place(categories, 41);
    const left = place(villas.map((v) => ({ ...v, amount: v.categories.reduce((n, c) => n + c.amount, 0) })).filter((v) => v.amount > 0).sort((a, b) => b.amount - a.amount), 44);
    const [high, low] = [right, left].map((list) => list.reduce((n, x) => n + x.slot, 0));
    const height = Math.max(high, low);
    for (const [list, all] of [[right, high], [left, low]]) for (const x of list) for (const key of ['y', 'next']) x[key] += (height - all) / 2;
    const x1 = LEFT + NODE;
    const x2 = Math.max(x1 + 60, width - RIGHT);
    const bend = (x1 + x2) / 2;
    const ribbons = left.flatMap((v) => right.map((c) => {
      const amount = v.categories.find((x) => x.name === c.name)?.amount ?? 0;
      if (amount <= 0) return null;
      const size = thick(amount);
      const [a, b] = [v.next, c.next];
      v.next += size;
      c.next += size;
      const line = Math.max(1, size); // yang sangat kecil tetap kelihatan
      return { key: `${v.id}-${c.name}`, color: v.color, text: `${v.name}, ${c.name}: ${rupiah.format(amount)}`, d: `M${x1} ${a}C${bend} ${a} ${bend} ${b} ${x2} ${b}V${b + line}C${bend} ${b + line} ${bend} ${a + line} ${x1} ${a + line}Z` };
    })).filter(Boolean);
    return { height, left, right, ribbons, x2 };
  });
  const pct = (n) => (Math.round((n / total) * 1000) / 10).toLocaleString('id-ID');
</script>

<div bind:clientWidth={width}>
  <svg {width} height={chart.height} role="img" aria-label="OPEX dari villa ke kategori. {categories.map((c) => `${c.name} ${rupiah.format(c.amount)}`).join(', ')}">
    {#each chart.ribbons as r (r.key)}<path d={r.d} fill={r.color}><title>{r.text}</title></path>{/each}
    {#each chart.left as v (v.id)}<rect x={LEFT} y={v.y} width={NODE} height={Math.max(2, v.size)} rx="2" fill={v.color} /><text x={LEFT - 10} y={v.y + v.size / 2 - 3} text-anchor="end" class="name">{v.name.length > 13 ? `${v.name.slice(0, 12)}…` : v.name}<title>{v.name}</title></text><text x={LEFT - 10} y={v.y + v.size / 2 + 14} text-anchor="end">{pct(v.amount)}%</text>{/each}
    {#each chart.right as c (c.name)}<rect x={chart.x2} y={c.y} width={NODE} height={Math.max(2, c.size)} rx="2" fill="#3a8fb7" /><text x={chart.x2 + NODE + 10} y={c.y + c.size / 2 - 3} class="name">{c.name}</text><text x={chart.x2 + NODE + 10} y={c.y + c.size / 2 + 14}>{rupiah.format(c.amount)} <tspan class="pct">{pct(c.amount)}%</tspan></text>{/each}
  </svg>
</div>

<style>
  svg { display: block; overflow: visible; }
  text { font-family: inherit; font-size: 13px; fill: #d4cfc3; }
  .name { font-size: 14px; font-weight: 600; fill: #f6f0e5; }
  .pct { fill: #aaa599; }
  path { fill-opacity: 0.45; transition: fill-opacity 0.15s; }
  path:hover { fill-opacity: 0.85; }
  @media (prefers-reduced-motion: reduce) { path { transition: none; } }
</style>
