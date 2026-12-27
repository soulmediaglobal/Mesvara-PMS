<!-- Bagian "Akun Social Media" di menu Konfigurasi. Password terenkripsi di server, dan setiap kali dibuka dicatat. -->
<script>
  import AccountFields from './AccountFields.svelte';
  import SaveBar from './SaveBar.svelte';
  import SearchPicker from './SearchPicker.svelte';
  import SocialIcon from './SocialIcon.svelte';
  import { api, explain, minute, problem } from './shared.js';
  import { accountBody, changeChannel, EMAIL, newAccount } from './socialUrl.js';

  let { changed = $bindable(false) } = $props();

  const PATH = '/api/akun-sosmed';
  let data = $state.raw(null); // { accounts, channels }
  let error = $state('');
  let flash = $state('');
  let form = $state(null);
  let before = $state('');
  let shown = $state.raw({}); // password yang sedang dibuka, per nomor akun
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let dirty = $derived(!!form && JSON.stringify(form) !== before);
  $effect(() => {
    changed = dirty;
    return () => (changed = false);
  });

  async function load() {
    error = '';
    const res = await api('GET', PATH);
    if (res.status === 200) data = res.data;
    else error = problem(res.status);
  }
  load();

  function edit(a) {
    if (dirty && !confirm('Isian akun belum disimpan. Ganti?')) return;
    form = { ...newAccount(a), id: a?.id ?? 0, version: a?.version ?? 0, owner: a?.owner ?? '' };
    before = JSON.stringify(form);
    flash = failure = '';
    stale = false;
    errors = {};
  }
  function close() {
    form = null;
    failure = '';
    stale = false;
    errors = {};
  }
  function reload() {
    close();
    load();
  }
  async function send(method, body, message) {
    if (saving) return;
    saving = true;
    failure = flash = '';
    const res = await api(method, body.id ? `${PATH}/${body.id}` : PATH, body);
    saving = false;
    if (res.status === 200) {
      data = res.data;
      hide(body.id);
      close();
      flash = message;
      return;
    }
    ({ failure, stale, errors } = explain(res.status, res.data));
  }
  function save(event) {
    event.preventDefault();
    const body = { ...accountBody(form, JSON.parse(before)), id: form.id, version: form.version, owner: form.owner };
    send(form.id ? 'PUT' : 'POST', body, form.id ? 'Akun tersimpan.' : 'Akun ditambahkan.');
  }
  // Pesan salah hilang begitu isiannya diganti.
  function clear(...keys) {
    const left = Object.entries(errors).filter(([key]) => !keys.includes(key));
    if (left.length === Object.keys(errors).length) return;
    errors = Object.fromEntries(left);
    if (!left.length) failure = '';
  }
  function setChannel(channel) {
    changeChannel(form, channel);
    clear('channel', 'url', 'username');
  }
  function remove(a) {
    if (!confirm(`Hapus akun ${a.channel} ${a.username}? Password yang tersimpan ikut hilang.`)) return;
    send('DELETE', { id: a.id, version: a.version }, `Akun ${a.channel} ${a.username} dihapus.`);
  }

  function hide(id) {
    const { [id]: _, ...rest } = shown;
    shown = rest;
  }
  async function fetchPassword(a) {
    failure = flash = '';
    stale = false;
    const res = await api('POST', `${PATH}/${a.id}/password`, {});
    if (res.status === 200) {
      load(); // supaya "Terakhir dilihat" ikut berubah
      return res.data.password;
    }
    ({ failure, stale } = explain(res.status, res.data));
    return null;
  }
  async function show(a) {
    const password = await fetchPassword(a);
    if (password !== null) shown = { ...shown, [a.id]: password };
  }
  async function copy(a) {
    const password = shown[a.id] ?? (await fetchPassword(a));
    if (password === null) return;
    try {
      await navigator.clipboard.writeText(password);
      flash = `Password ${a.channel} ${a.username} tersalin.`;
    } catch {
      shown = { ...shown, [a.id]: password };
      flash = 'Browser tidak mengizinkan salin otomatis. Passwordnya ditampilkan supaya bisa disalin sendiri.';
    }
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}
{#snippet small(channel)}<SocialIcon {channel} size={28} />{/snippet}
{#snippet editor()}
  <form class="vf box" novalidate autocomplete="off" onsubmit={save}>
    <div class="grid quad">
      <SearchPicker label="Channel" items={data.channels} icon={small} placeholder="Ketik, misalnya Instagram" otherAbout="Pakai sebagai channel lain" max={60} value={form.channel} error={errors.channel} onChange={setChannel} />
      <AccountFields bind:form {errors} {clear} />
      <label class="field"><span>Nama pemilik akun<em>&nbsp;(boleh menyusul)</em></span><input bind:value={form.owner} maxlength="60" autocomplete="off" placeholder="Orang atau tim yang memegang akun ini" aria-invalid={errors.owner ? 'true' : undefined} />{@render wrong('owner')}</label>
    </div>
    <SaveBar label="Simpan akun" {saving} changed={dirty} {failure} {stale} onReload={reload} onCancel={close} />
  </form>
{/snippet}

<section aria-labelledby="akun-sosmed">
  <div class="top"><h2 id="akun-sosmed">Akun Social Media</h2>{#if data && form?.id !== 0}<button type="button" class="edge" onclick={() => edit()}>Tambah akun</button>{/if}</div>
  {#if flash}<p class="flash" role="status">{flash}</p>{/if}
  {#if error && !data}<p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
  {:else if !data}<p class="soft">Memuat…</p>
  {:else}
    {#if failure && !form}<p class="notice fail" role="alert">{failure} {#if stale}<button type="button" onclick={reload}>Muat data terbaru</button>{/if}</p>{/if}
    {#if form?.id === 0}{@render editor()}{/if}
    {#each data.accounts as a (a.id)}
      {#if form?.id === a.id}{@render editor()}
      {:else}
        <div class="item">
          <SocialIcon channel={a.channel} />
          <div class="what"><p class="name"><b>{a.channel}</b>{#if a.owner}<span class="tag">{a.owner}</span>{/if}</p>
            <p>{a.username} · <a class="open" href={a.url} target="_blank" rel="noopener noreferrer">{a.channel === EMAIL ? 'Kirim email' : 'Buka profil'}</a></p>
            {#if a.hasPassword}
              <p class="secret"><span>Password</span> <b class={shown[a.id] === undefined ? '' : 'plain'}>{shown[a.id] ?? '••••••••'}</b>
                <button type="button" aria-label="{shown[a.id] === undefined ? 'Lihat' : 'Sembunyikan'} password {a.channel} {a.username}" onclick={() => (shown[a.id] === undefined ? show(a) : hide(a.id))}>{shown[a.id] === undefined ? 'Lihat' : 'Sembunyikan'}</button>
                <button type="button" aria-label="Salin password {a.channel} {a.username}" onclick={() => copy(a)}>Salin</button></p>
            {:else}<p class="warn">Password belum diisi</p>{/if}
            <p class="soft">{#if a.seenAt}Password terakhir dilihat {minute(a.seenAt)} oleh {a.seenBy}.{/if} Diubah {minute(a.updatedAt)} oleh {a.updatedBy}</p></div>
          <div class="do"><button type="button" class="edge" aria-label="Ubah akun {a.channel} {a.username}" onclick={() => edit(a)}>Ubah</button><button type="button" class="edge" disabled={saving} aria-label="Hapus akun {a.channel} {a.username}" onclick={() => remove(a)}>Hapus</button></div>
        </div>
      {/if}
    {:else}{#if !form}<p class="soft">Belum ada akun.</p>{/if}{/each}
  {/if}
</section>

<style>
  section { max-width: 1100px; padding: 20px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .flash { margin-bottom: 12px; font-size: 15px; color: #ebcd88; }
  .fail { margin-bottom: 12px; }
  .quad { grid-template-columns: repeat(auto-fit, minmax(min(100%, 340px), 1fr)); }
  .item { justify-content: flex-start; }
  .item:last-child { border-bottom: 0; }
  .item p { font-size: 14px; }
  .item .name { font-size: 15px; }
  .item .soft { font-size: 13px; }
  .open, .secret button { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .secret { display: flex; flex-wrap: wrap; align-items: center; gap: 0 12px; }
  .secret button { min-height: 32px; font-size: 14px; }
  .secret .plain { font-family: ui-monospace, Menlo, monospace; white-space: pre-wrap; }
  @media (max-width: 900px) {
    section { padding: 16px 14px; }
    section :global(.actions .note:not(:has(p))) { display: none; }
    .item { align-items: flex-start; }
  }
</style>
