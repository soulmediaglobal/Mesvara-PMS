<!-- Tab Kelengkapan Data: semua yang masih harus dilengkapi di tab lain. Hanya pengingat, tidak mengunci apa pun. -->
<script>
  import { PRICES, priceRows, profileLack, roomLack, TEAM_ROLES } from './shared.js';

  let { property, home, gallery, open } = $props();

  let rooms = $derived(property.roomList);
  let next = $derived(rooms.find(roomLack));
  // Nama sama dengan nama tabnya. Yang dihitung dari Profile ada di profileLack.
  let checks = $derived([
    { name: 'Profile', to: home, unit: 'data', bad: profileLack(property).length },
    { name: 'Ruangan dan Fasilitas', to: next ? `${home}/ruangan/${next.slug}` : gallery, unit: 'ruangan', bad: rooms.length ? rooms.filter(roomLack).length : 1 },
    { name: 'Pengaturan Harga Sewa', to: `${home}/harga`, unit: property.rentMode ? 'harga' : 'cara sewa',
      bad: property.rentMode ? priceRows(property).reduce((n, r) => n + PRICES.filter((p) => p.main && !r[p.key]).length, 0) : 1 },
    { name: 'Tim Pengelola', to: `${home}/tim`, unit: 'orang', bad: TEAM_ROLES.filter((role) => !property.team.some((m) => m.active && m.role.toLowerCase() === role.toLowerCase())).length },
  ]);
</script>

<section>
  <h2>Kelengkapan Data</h2>
  <p class="soft pad">{rooms.filter((r) => !roomLack(r)).length} dari {rooms.length} ruangan sudah lengkap.</p>
  {#each checks as c (c.name)}
    <a class="line" href={c.to} onclick={(e) => open(e, c.to)}><b>{c.name}</b>
      <span class={['state', c.bad ? 'warn' : 'good']}>
        <svg width="18" height="18" viewBox="0 0 18 18" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><circle cx="9" cy="9" r="8" /><path d={c.bad ? 'M9 5v5M9 12v1.2' : 'm5.5 9 2.5 2.5 4.5-5'} /></svg>
        {c.bad ? `Kurang ${c.bad} ${c.unit}` : 'Lengkap'}</span></a>
  {/each}
  {#if next}
    <div class="ask"><b>{next.name}: {roomLack(next).toLowerCase()}</b><p>Tiap ruangan butuh minimal satu foto.</p></div>
    <a class="gold" data-edit href="{home}/ruangan/{next.slug}" onclick={(e) => open(e, `${home}/ruangan/${next.slug}`)}>Lengkapi {next.name}</a>
  {/if}
</section>

<style>
  section { max-width: 680px; }
  .state { flex: none; display: flex; align-items: center; gap: 6px; font-size: 13px; }
  .state svg { flex: none; }
  a.line:hover b { color: #ebcd88; }
  .ask { margin: 16px 0 12px; padding: 12px 14px; font-size: 14px; background: #1d1512; border: 1px solid #6e4a3a; border-radius: 10px; overflow-wrap: anywhere; }
  .ask b { font-weight: 600; }
  .ask p { margin-top: 4px; font-size: 13px; color: #cfc4b8; }
</style>
