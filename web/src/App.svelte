<script>
  import Login from './Login.svelte';
  import Dashboard from './Dashboard.svelte';
  import NewPassword from './NewPassword.svelte';
  import { setAccess } from './access.svelte.js';

  let status = $state('memuat'); // memuat | keluar | masuk | gangguan
  let expired = $state(false);
  let user = $state.raw(null);
  function use(latest) {
    setAccess(latest);
    user = latest;
  }

  async function check() {
    try {
      const res = await fetch('/api/me');
      if (status === 'keluar') return; // sudah keluar selagi pengecekan berjalan
      if (res.ok) {
        use((await res.json()).user);
        status = 'masuk';
      } else if (res.status === 401) {
        expired = (await res.json()).expired || status === 'masuk';
        status = 'keluar';
      } else if (status === 'memuat') {
        status = 'gangguan';
      }
    } catch {
      if (status === 'memuat') status = 'gangguan';
    }
  }
  check();

  function loggedOut() {
    history.replaceState(null, '', '/');
    expired = false;
    status = 'keluar';
  }
</script>

<!-- Sesi dicek lagi setiap kali tab ini dibuka kembali. -->
<svelte:document onvisibilitychange={() => { if (!document.hidden && status === 'masuk') check(); }} />

{#if status === 'masuk' && user.mustChange}
  <NewPassword username={user.username} onDone={use} onLogout={loggedOut} onExpired={check} />
{:else if status === 'masuk'}
  <Dashboard {user} onNavigate={check} onLogout={loggedOut} />
{:else if status === 'keluar'}
  <Login sessionExpired={expired} onSuccess={(latest) => { use(latest); status = 'masuk'; }} />
{:else if status === 'gangguan'}
  <p class="down" role="alert">
    Server tidak terjangkau.
    <button onclick={() => location.reload()}>Coba lagi</button>
  </p>
{/if}

<style>
  .down { padding: 40px 20px; text-align: center; color: #f6f0e5; }
  .down button { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
</style>
