<!-- Password awal dari Admin wajib diganti dulu. Aplikasi baru terbuka setelah ini. -->
<script>
  import logo from './assets/logo-mesvara.webp';
  import logoVilacation from './assets/logo-vilacation.webp';
  import './login.css';
  import { api, problem } from './shared.js';

  let { username, onDone, onLogout, onExpired } = $props();

  let password = $state('');
  let again = $state('');
  let show = $state(false);
  let saving = $state(false);
  let error = $state('');

  async function submit(event) {
    event.preventDefault();
    if (saving) return;
    error = [...password].length < 10 ? 'Kata sandi minimal 10 karakter.' : password !== again ? 'Kedua kata sandi belum sama.' : '';
    if (error) return;
    saving = true;
    const { status, data } = await api('PUT', '/api/password', { password });
    saving = false;
    if (status === 200) onDone(data.user);
    else if (status === 401 || status === 409) onExpired();
    else error = data.fields?.password ?? problem(status);
  }
  async function logout() {
    const { status } = await api('POST', '/api/logout');
    if (status === 200) onLogout();
    else error = problem(status);
  }
</script>

<svelte:head><title>Ganti kata sandi · Mesvara</title></svelte:head>

<div class="login">
  <main class="login-main">
    <img class="login-logo" src={logo} alt="Mesvara" width="98" height="110" />
    <form class="login-panel" onsubmit={submit} novalidate>
      <h1>Buat kata sandi baru.</h1>
      <p class="login-lead">Kata sandi awal untuk {username} harus diganti dulu, minimal 10 karakter.</p>
      {#if error}<p class="login-message is-error" role="alert">{error}</p>{/if}
      <input type="text" name="username" value={username} autocomplete="username" hidden />
      <label for="new">Kata sandi baru</label>
      <div class="login-password">
        <input id="new" type={show ? 'text' : 'password'} autocomplete="new-password" maxlength="128" bind:value={password} />
        <button type="button" onclick={() => (show = !show)} aria-label={show ? 'Sembunyikan kata sandi' : 'Lihat kata sandi'}>{show ? 'TUTUP' : 'LIHAT'}</button>
      </div>
      <label for="again">Ketik sekali lagi</label>
      <input id="again" type={show ? 'text' : 'password'} autocomplete="new-password" maxlength="128" bind:value={again} />
      <button type="submit" class="login-submit" disabled={saving}>{saving ? 'Menyimpan' : 'Simpan dan masuk'}</button>
      <p class="login-help"><button type="button" onclick={logout}>Keluar</button></p>
    </form>
  </main>
  <footer class="login-footer">
    Powered by <img src={logoVilacation} alt="Vilacation" width="108" height="26" />
  </footer>
</div>

<style>
  .login-help button { color: var(--link); text-decoration: underline; text-underline-offset: 3px; }
</style>
