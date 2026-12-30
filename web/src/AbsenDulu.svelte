<!-- Menutup semua menu sampai kamera dan lokasi diizinkan, untuk karyawan yang belum absen masuk hari ini. -->
<script>
  import './config.css';
  import { askPermits } from './absen.svelte.js';

  let { name } = $props();

  let asking = $state(false);
  let result = $state.raw(null); // { camera, location }, pesan kosong berarti sudah diizinkan
  const agent = navigator.userAgent;
  const apple = /iPhone|iPad/.test(agent) || (/Macintosh/.test(agent) && navigator.maxTouchPoints > 1);
  const mine = apple ? 'iphone' : /Android/.test(agent) ? 'android' : 'laptop';
  let refused = $derived(!!result && Object.values(result).some((m) => m.includes('ditolak')));

  const HELP = {
    android: ['HP Android, Chrome', ['Ketuk ikon di kiri alamat situs, di bagian atas layar.', 'Pilih Izin.', 'Nyalakan Kamera dan Lokasi.', 'Kembali ke sini, lalu tekan Coba lagi.']],
    iphone: ['iPhone, Safari', ['Ketuk ikon di kiri alamat situs, lalu pilih Pengaturan Situs Web.', 'Ubah Kamera dan Lokasi jadi Izinkan.', 'Kalau masih ditolak, buka Pengaturan iPhone, Privasi & Keamanan, Layanan Lokasi, dan nyalakan untuk Safari.', 'Kembali ke sini, lalu tekan Coba lagi.']],
    laptop: ['Laptop, Chrome', ['Klik ikon di kiri alamat situs.', 'Nyalakan Kamera dan Lokasi.', 'Tekan Coba lagi.']],
  };

  async function ask() {
    asking = true;
    result = await askPermits();
    asking = false;
  }
</script>

{#snippet permit(label, about, message)}
  <li class={[result && (message ? 'bad' : 'fine')]}>
    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      {#if result && !message}<path d="m5 12.5 4.5 4.5L19 7.5" />{:else if label === 'Kamera'}<path d="M3 8h4l2-3h6l2 3h4v11H3zM12 16.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7" />{:else}<path d="M12 21s7-6.2 7-11.5a7 7 0 1 0-14 0C5 14.8 12 21 12 21M12 12a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5" />{/if}
    </svg>
    <div><b>{label}</b><p class={message ? 'warn' : 'soft'}>{result ? message || 'Sudah diizinkan' : about}</p></div>
  </li>
{/snippet}

<div class="cfg">
  <section>
    <h1>Absen dulu, {name}</h1>
    <p class="lead">Kamu belum absen masuk hari ini. Menu terbuka setelah kamera dan lokasi diizinkan.</p>
    <ul>
      {@render permit('Kamera', 'Untuk selfie saat absen', result?.camera)}
      {@render permit('Lokasi', 'Dibaca saat membuka menu dan saat absen, tidak dipantau terus', result?.location)}
    </ul>
    <button type="button" class="gold" disabled={asking} onclick={ask}>{asking ? 'Menunggu izin…' : result ? 'Coba lagi' : 'Izinkan kamera dan lokasi'}</button>
    {#if asking}<p class="soft tip" role="status">Kalau browser bertanya, pilih Izinkan.</p>{/if}
    {#if refused && !asking}
      <div class="help" role="alert">
        <h2>Cara mengizinkan lagi</h2>
        <p class="soft">Browser tidak bertanya dua kali, jadi izinnya dibuka dari pengaturan.</p>
        {#each [mine, ...Object.keys(HELP).filter((k) => k !== mine)] as key (key)}
          <details open={key === mine}><summary>{HELP[key][0]}</summary><ol>{#each HELP[key][1] as step (step)}<li>{step}</li>{/each}</ol></details>
        {/each}
      </div>
    {/if}
    <p class="soft tip">Kalau HP-nya bermasalah, minta Admin mengisi absennya. Setelah absen masuk tercatat, menu terbuka lagi di semua perangkat.</p>
  </section>
</div>

<style>
  .cfg { padding: 40px 16px 24px; }
  section { max-width: 520px; margin: 0 auto; }
  h1 { font-size: 30px; text-wrap: balance; }
  .lead { margin-top: 10px; font-size: 15px; color: #dcd6c8; }
  ul { margin: 24px 0; padding: 0; list-style: none; border-top: 1px solid #2b3231; }
  ul li { display: flex; align-items: center; gap: 16px; padding: 14px 0; border-bottom: 1px solid #2b3231; }
  ul svg { flex: none; color: #e0b75c; }
  .fine svg { color: #a9cba8; }
  .bad svg { color: #ffb499; }
  b { font-size: 15px; font-weight: 600; }
  li p.warn { font-size: 14px; }
  .gold { width: 100%; min-height: 50px; font-size: 15px; }
  .tip { margin-top: 14px; }
  .help { margin-top: 26px; }
  .help h2 { font-size: 18px; margin-bottom: 4px; }
  details { border-bottom: 1px solid #2b3231; }
  summary { padding: 12px 0; font-size: 14px; font-weight: 600; cursor: pointer; }
  summary:hover { color: #ebcd88; }
  summary:focus-visible { outline: 2px solid #ebcd88; outline-offset: 2px; }
  ol { margin: 0; padding: 0 0 14px 20px; font-size: 14px; color: #dcd6c8; }
  ol li { padding: 3px 0; }
  @media (max-width: 900px) { .cfg { padding-top: 26px; } h1 { font-size: 25px; } }
</style>
