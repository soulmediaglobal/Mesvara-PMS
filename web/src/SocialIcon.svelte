<!-- Ikon channel social media. Yang belum punya file ikon memakai huruf depannya. -->
<script module>
  // Gambar persegi di assets/sosmed, ditampilkan bulat, nama filenya nama channel dengan huruf kecil tanpa spasi: instagram, tiktok, x.
  const files = import.meta.glob('./assets/sosmed/*.{svg,png,webp}', { eager: true, query: '?url', import: 'default' });
  const icons = Object.fromEntries(Object.entries(files).map(([path, url]) => [path.match(/([^/]+)\.\w+$/)[1], url]));
</script>
<script>
  let { channel, size = 44 } = $props();
  let icon = $derived(icons[channel.toLowerCase().replace(/\s/g, '')]);
</script>

<!-- Bukan span, supaya tidak ikut warna label form. -->
<i class="icon" style:width="{size}px" style:height="{size}px" style:font-size="{size * 0.42}px" aria-hidden="true">{#if icon}<img src={icon} alt="" />{:else if channel === 'Email'}<svg width="56%" height="56%" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18v13H3ZM3.5 6.5l8.5 7 8.5-7" /></svg>{:else}{[...channel][0]?.toUpperCase() ?? ''}{/if}</i>

<style>
  .icon { position: relative; flex: none; display: grid; place-items: center; overflow: hidden; font-style: normal; font-weight: 700; line-height: 1; color: #211a0b; background: #f6f0e5; border-radius: 50%; }
  .icon img { width: 100%; height: 100%; object-fit: cover; }
  /* Garis tipis di atas gambar, supaya ikon hitam tetap terlihat bulat di latar gelap. */
  .icon::after { content: ''; position: absolute; inset: 0; border: 1px solid rgb(255 255 255 / 0.28); border-radius: 50%; }
</style>
