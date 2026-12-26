<!-- Logo OTA, dipakai di listing Profile dan harga per OTA. Yang belum punya logo tidak menampilkan apa-apa. -->
<script module>
  // Logo persegi di assets/ota, ditampilkan bulat, nama filenya huruf kecil tanpa akhiran .com: airbnb, booking, agoda, traveloka, tiket.
  const files = import.meta.glob('./assets/ota/*.{svg,png,webp}', { eager: true, query: '?url', import: 'default' });
  const logos = Object.fromEntries(Object.entries(files).map(([path, url]) => [path.match(/([^/]+)\.\w+$/)[1], url]));
</script>
<script>
  let { ota } = $props();
  let logo = $derived(logos[ota.toLowerCase().replace('.com', '')]);
</script>

{#if logo}<span class="logo"><img src={logo} alt="" /></span>
{:else if ota === 'Lainnya'}<span class="logo"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M10 14a4.5 4.5 0 0 0 6.4 0l3-3a4.5 4.5 0 0 0-6.4-6.4l-1 1M14 10a4.5 4.5 0 0 0-6.4 0l-3 3a4.5 4.5 0 0 0 6.4 6.4l1-1" /></svg></span>{/if}

<style>
  .logo { flex: none; display: grid; place-items: center; width: 44px; height: 44px; overflow: hidden; color: #211a0b; background: #f6f0e5; border-radius: 50%; }
  .logo img { width: 100%; height: 100%; object-fit: cover; }
</style>
