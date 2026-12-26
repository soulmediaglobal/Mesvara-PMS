<script>
  import logoMesvara from './assets/logo-mesvara.webp';
  import logoVilacation from './assets/logo-vilacation.webp';
  import './login.css';

  let { sessionExpired, onSuccess } = $props();

  // TODO: isi dengan tautan WhatsApp admin Mesvara. Sengaja kosong dulu.
  const ADMIN_CONTACT_URL = '';

  const timeFormat = new Intl.DateTimeFormat('en-GB', { timeZone: 'Asia/Jakarta', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
  const dateFormat = new Intl.DateTimeFormat('id-ID', { timeZone: 'Asia/Jakarta', weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });

  let now = $state(new Date());
  $effect(() => {
    const id = setInterval(() => (now = new Date()), 1000);
    return () => clearInterval(id);
  });

  let username = $state('');
  let password = $state('');
  let remember = $state(false);
  let showPassword = $state(false);
  let showResetHelp = $state(false);
  let capsLock = $state(false);
  let submitting = $state(false);
  let error = $state('');
  let passwordInput;

  let notice = $derived(
    showResetHelp ? 'Hubungi admin untuk mengatur ulang kata sandi.'
      : sessionExpired && !error ? 'Sesi sudah berakhir. Silakan masuk lagi.'
      : '',
  );

  async function submit(event) {
    event.preventDefault();
    if (submitting) return;
    showResetHelp = false;
    if (!username.trim() || !password) {
      error = 'Isi email/username dan kata sandi dulu.';
      return;
    }
    submitting = true;
    error = '';
    try {
      const res = await fetch('/api/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username, password, remember }),
      });
      const data = await res.json();
      if (res.ok) {
        onSuccess(data.user);
        return;
      }
      error = messageFor(res.status, data);
    } catch {
      error = 'Server tidak terjangkau. Pastikan sistem masih menyala, lalu coba lagi.';
    }
    password = '';
    submitting = false;
    passwordInput.focus();
  }

  function messageFor(status, data) {
    if (status === 401) return 'Email/username atau kata sandi salah.';
    if (status === 429) return `Terlalu banyak percobaan. Coba lagi dalam ${Math.max(1, Math.ceil(data.retryAfterSeconds / 60))} menit.`;
    return 'Gagal masuk karena masalah di server. Coba lagi sebentar.';
  }
</script>

<svelte:head><title>Masuk · Mesvara</title></svelte:head>

<div class="login">
  <div class="login-clock">
    <time>{timeFormat.format(now)} WIB</time>
    <span>{dateFormat.format(now)}</span>
  </div>

  <main class="login-main">
    <img class="login-logo" src={logoMesvara} alt="Mesvara" width="98" height="110" />

    <form class="login-panel" onsubmit={submit} novalidate>
      <h1>Selamat datang kembali.</h1>
      <p class="login-lead">Masuk ke sistem pengelolaan villa Mesvara.</p>

      {#if error}<p class="login-message is-error" role="alert">{error}</p>{/if}
      {#if notice}<p class="login-message" role="status">{notice}</p>{/if}

      <label for="email">Email/Username</label>
      <!-- type="text": username juga diterima di sini. -->
      <input id="email" name="username" type="text" inputmode="email" autocomplete="username" autocapitalize="none"
        spellcheck="false" maxlength="254" placeholder="Email atau username" bind:value={username} />

      <label for="password">Kata sandi</label>
      <div class="login-password">
        <input id="password" name="password" type={showPassword ? 'text' : 'password'} autocomplete="current-password"
          maxlength="128" placeholder="Masukkan kata sandi" bind:value={password} bind:this={passwordInput}
          onkeyup={(e) => (capsLock = e.getModifierState?.('CapsLock') ?? false)}
          aria-describedby={capsLock ? 'caps-lock' : undefined} />
        <button type="button" onclick={() => (showPassword = !showPassword)}
          aria-label={showPassword ? 'Sembunyikan kata sandi' : 'Lihat kata sandi'}>
          {showPassword ? 'TUTUP' : 'LIHAT'}
        </button>
      </div>
      {#if capsLock}<p id="caps-lock" class="login-hint">Caps Lock sedang aktif.</p>{/if}

      <div class="login-options">
        <label><input type="checkbox" bind:checked={remember} /> Ingat saya</label>
        <button type="button" onclick={() => { error = ''; showResetHelp = true; }}>Lupa kata sandi?</button>
      </div>

      <button type="submit" class="login-submit" disabled={submitting}>
        {submitting ? 'Memeriksa' : 'Masuk'}
        <svg class={{ 'login-spin': submitting }} width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor"
          stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d={submitting ? 'M21 12a9 9 0 1 1-6.219-8.56' : 'M5 12h14m-7-7 7 7-7 7'} />
        </svg>
      </button>

      <p class="login-help">
        Butuh bantuan?
        <a href={ADMIN_CONTACT_URL || '#'} onclick={(e) => { if (!ADMIN_CONTACT_URL) e.preventDefault(); }}>Hubungi admin</a>
      </p>
    </form>
  </main>

  <footer class="login-footer">
    Powered by <img src={logoVilacation} alt="Vilacation" width="108" height="26" />
  </footer>
</div>
