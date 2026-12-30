<!-- Absen masuk atau pulang: selfie langsung dari kamera, tanpa pilihan dari galeri, dan lokasi GPS saat itu. -->
<script>
  import './config.css';
  import { absen, cameraProblem, flags, locationProblem, openCamera, useAbsen } from './absen.svelte.js';
  import { problem } from './shared.js';

  let { kind, onClose } = $props();

  let dialog;
  let video = $state();
  let stream = $state.raw(null);
  let cameraError = $state('');
  let place = $state.raw(null); // titik GPS terbaik sejauh ini
  let placeError = $state('');
  let shot = $state.raw(null); // { blob, url }
  let sending = $state(false);
  let failure = $state('');
  let done = $state.raw(null); // absen yang baru tercatat
  let word = $derived(kind === 'masuk' ? 'masuk' : 'pulang');
  let watch;
  let closed = false;

  async function start() {
    cameraError = '';
    try {
      const opened = await openCamera();
      if (closed) return opened.getTracks().forEach((t) => t.stop());
      stream = opened;
    } catch (e) {
      cameraError = cameraProblem(e);
    }
  }
  function track() {
    placeError = '';
    navigator.geolocation?.clearWatch(watch);
    if (!navigator.geolocation) return void (placeError = locationProblem());
    watch = navigator.geolocation.watchPosition(({ coords: c, timestamp }) => {
      // Bacaan pertama sering meleset jauh, jadi dipakai yang paling akurat dari semenit terakhir.
      if (!place || c.accuracy <= place.accuracy || timestamp - place.at > 60000) place = { lat: c.latitude, lng: c.longitude, accuracy: c.accuracy, at: timestamp };
      placeError = '';
    }, (e) => { if (!place) placeError = locationProblem(e); }, { enableHighAccuracy: true, timeout: 20000, maximumAge: 0 });
  }
  const stop = () => { stream?.getTracks().forEach((t) => t.stop()); stream = null; };

  $effect(() => {
    dialog.showModal();
    start();
    track();
    return () => { closed = true; stop(); navigator.geolocation?.clearWatch(watch); if (shot) URL.revokeObjectURL(shot.url); };
  });

  function take() {
    const side = Math.min(video.videoWidth, video.videoHeight);
    if (!side) return;
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = Math.min(720, side);
    canvas.getContext('2d').drawImage(video, (video.videoWidth - side) / 2, (video.videoHeight - side) / 2, side, side, 0, 0, canvas.width, canvas.height);
    canvas.toBlob((blob) => {
      if (!blob) return void (failure = 'Fotonya gagal diambil. Coba lagi.');
      failure = '';
      shot = { blob, url: URL.createObjectURL(blob) };
      stop();
    }, 'image/jpeg', 0.8);
  }
  function again() {
    URL.revokeObjectURL(shot.url);
    shot = null;
    failure = '';
    start();
  }
  async function send() {
    if (sending || !place) return;
    sending = true;
    failure = '';
    const { lat, lng, accuracy } = place;
    try {
      const res = await fetch('/api/me/absen', { method: 'POST', body: shot.blob,
        headers: { 'Content-Type': 'image/jpeg', 'X-Absen': JSON.stringify({ kind, lat, lng, accuracy, deviceAt: new Date().toISOString() }) } });
      const data = await res.json().catch(() => ({}));
      if (res.ok) {
        useAbsen(data);
        const today = absen.data.days[0];
        done = kind === 'masuk' ? today.in : today.out;
      } else failure = data.fields?.form ?? problem(res.status);
    } catch {
      failure = 'Internetnya terputus, absen belum tercatat. Coba kirim lagi.';
    }
    sending = false;
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<dialog bind:this={dialog} class="cfg" aria-labelledby="judul-absen" onclose={onClose} oncancel={(e) => { if (sending) e.preventDefault(); }}>
  {#if done}
    <div class="end" role="status">
      <img src={shot.url} alt="Selfie absen {word}" />
      <h2 id="judul-absen">Absen {word} tercatat jam {done.clock}</h2>
      {#if done.place && !done.outside}<p class="soft">Di {done.place}</p>{/if}
      {#each flags(done) as text (text)}<p class="warn">{text}</p>{/each}
      {#if flags(done).length}<p class="soft">Tetap diterima, dan diberi tanda untuk Admin.</p>{/if}
      <button type="button" class="gold" onclick={() => dialog.close()}>Selesai</button>
    </div>
  {:else}
    <div class="head"><h2 id="judul-absen">Absen {word}</h2><button type="button" class="edge" disabled={sending} onclick={() => dialog.close()}>Batal</button></div>
    <div class="frame">
      {#if shot}<img src={shot.url} alt="Selfie yang akan dikirim" />
      {:else if cameraError}<div class="none"><p class="warn" role="alert">{cameraError}</p><button type="button" class="edge" onclick={start}>Coba lagi</button></div>
      {:else}
        <!-- svelte-ignore a11y_media_has_caption -->
        <video bind:this={video} srcObject={stream} autoplay muted playsinline></video>
        {#if !stream}<div class="none"><p class="soft">Membuka kamera…</p></div>{/if}
      {/if}
    </div>
    <p class="where" role="status">
      {#if place}<span class="good">Lokasi terbaca</span><span class="soft">Bisa meleset {Math.round(place.accuracy)} m</span>
      {:else if placeError}<span class="warn">{placeError}</span><button type="button" class="again" onclick={track}>Coba lagi</button>
      {:else}<span class="soft">Membaca lokasi…</span>{/if}
    </p>
    {#if failure}<p class="warn fail" role="alert">{failure}</p>{/if}
    {#if shot}
      <div class="do"><button type="button" class="edge" disabled={sending} onclick={again}>Foto ulang</button><button type="button" class="gold" disabled={sending || !place} onclick={send}>{sending ? 'Mengirim…' : `Kirim absen ${word}`}</button></div>
    {:else}<div class="do"><button type="button" class="gold" disabled={!stream} onclick={take}>Ambil foto</button></div>{/if}
  {/if}
</dialog>

<style>
  dialog { box-sizing: border-box; width: min(440px, calc(100vw - 32px)); max-height: calc(100dvh - 24px); margin: auto; padding: 18px; color: #f6f0e5; background: #11181a; border: 1px solid #6b5a2b; border-radius: 14px; }
  dialog::backdrop { background: rgb(0 0 0 / 0.72); }
  .head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 14px; }
  .frame { position: relative; aspect-ratio: 1; max-height: 62dvh; margin: 0 auto; overflow: hidden; background: #0b1011; border-radius: 10px; }
  .frame :is(video, img) { display: block; width: 100%; height: 100%; object-fit: cover; }
  video { transform: scaleX(-1); } /* seperti cermin, hasil fotonya tidak terbalik */
  .none { position: absolute; inset: 0; display: grid; place-content: center; justify-items: center; gap: 14px; padding: 24px; text-align: center; font-size: 15px; }
  .where { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 2px 14px; margin: 14px 0; font-size: 14px; }
  .again { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .fail { margin-bottom: 14px; font-size: 14px; }
  .do { display: flex; gap: 10px; }
  .do button { min-height: 50px; font-size: 15px; }
  .do .gold { flex: 1; }
  .end { display: grid; justify-items: center; gap: 8px; padding: 10px 0 2px; text-align: center; font-size: 14px; }
  .end img { width: 132px; height: 132px; margin-bottom: 8px; object-fit: cover; border: 2px solid #cfa953; border-radius: 50%; }
  .end .gold { width: 100%; min-height: 50px; margin-top: 12px; font-size: 15px; }
</style>
