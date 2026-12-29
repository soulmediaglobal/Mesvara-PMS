<!-- Jam dan tanggal WIB di bar atas Beranda. -->
<script>
  const zone = 'Asia/Jakarta';
  let now = $state(new Date());
  $effect(() => {
    const timer = setInterval(() => (now = new Date()), 10000);
    return () => clearInterval(timer);
  });
  const date = (weekday, month, year) => now.toLocaleDateString('id-ID', { timeZone: zone, weekday, day: 'numeric', month, year });
</script>

<p><b>{now.toLocaleTimeString('en-GB', { timeZone: zone, hour: '2-digit', minute: '2-digit' })} WIB</b><span class="long">{date('long', 'long', 'numeric')}</span><span class="short">{date('short', 'short')}</span></p>

<style>
  p { display: flex; align-items: center; gap: 16px; white-space: nowrap; color: #dcd6c8; }
  b { font-family: 'Mesvara Serif', Georgia, serif; font-size: 23px; font-weight: 400; line-height: 1.3; color: #f6f0e5; font-variant-numeric: tabular-nums; }
  span { padding-left: 16px; font-size: 14px; border-left: 1px solid #8b7a4e; }
  .short { display: none; }
  @media (max-width: 900px) {
    p { gap: 10px; }
    b { font-size: 17px; }
    span { padding-left: 10px; font-size: 13px; }
    .long { display: none; }
    .short { display: inline; }
  }
  @media (max-width: 345px) { .short { display: none; } }
</style>
