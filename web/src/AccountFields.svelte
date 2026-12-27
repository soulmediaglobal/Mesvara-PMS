<!-- Isian URL, username, dan password satu akun. Dipakai di Akun Social Media dan di form sumber permintaan. Channel-nya dipilih di form luarnya. -->
<script>
  import { cleanHandle, EMAIL, PREFIXES, setHandle, splitUrl } from './socialUrl.js';

  // form: dari newAccount di socialUrl.js. clear: menghapus pesan salah untuk isian yang baru diganti.
  let { form = $bindable(), errors, clear } = $props();

  let typed = $state(false); // password yang sedang diketik ditampilkan
  function handleTo(handle) {
    setHandle(form, handle);
    clear('url', 'username');
  }
  function typeHandle(event) {
    const text = event.currentTarget.value;
    const split = splitUrl(form.channel, text);
    if (split) form.prefix = split.prefix; // link lengkap yang ditempel
    else if (/:\/\/[^/]+\/./.test(text)) {
      form.prefix = '';
      form.url = text.trim();
      return;
    }
    handleTo(split ? cleanHandle(form.channel, split.handle) : cleanHandle(form.channel, text));
    event.currentTarget.value = form.handle;
  }
  function fullUrl() {
    form.url = form.handle ? `https://${form.prefix}${form.handle}` : '';
    form.prefix = '';
  }
  function shortUrl() {
    const split = splitUrl(form.channel, form.url);
    form.prefix = split?.prefix ?? PREFIXES[form.channel][0];
    handleTo(split?.handle ?? '');
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}

{#if form.channel !== EMAIL}
<div>
  {#if form.prefix}
    <div class="field"><span>URL</span>
      <div class={['url', errors.url && 'bad']}>
        {#if PREFIXES[form.channel].length > 1}
          <select aria-label="Bagian depan URL" bind:value={form.prefix}>{#each PREFIXES[form.channel] as prefix (prefix)}<option>{prefix}</option>{/each}</select>
        {:else}<b>{form.prefix}</b>{/if}
        <input value={form.handle} aria-label="URL setelah {form.prefix}" inputmode={form.channel === 'WhatsApp' ? 'numeric' : undefined} maxlength="1000" autocomplete="off" autocapitalize="off" spellcheck="false" placeholder={form.channel === 'WhatsApp' ? '6281234567890' : 'nama akun'} aria-invalid={errors.url ? 'true' : undefined} oninput={typeHandle} />
      </div>
      {#if errors.url}<small class="wrong">{form.handle ? errors.url : form.channel === 'WhatsApp' ? 'Isi nomornya.' : 'Isi nama akunnya.'}</small>{/if}</div>
  {:else}
    <label class="field"><span>URL</span><input bind:value={form.url} type="url" maxlength="1000" autocomplete="off" placeholder={form.channel ? 'Link profil akunnya' : 'Pilih channel dulu, atau tempel link'} aria-invalid={errors.url ? 'true' : undefined} />{@render wrong('url')}</label>
  {/if}
  {#if PREFIXES[form.channel]}<button type="button" class="link swap" onclick={form.prefix ? fullUrl : shortUrl}>{form.prefix ? 'Pakai URL lengkap' : `Pakai format ${PREFIXES[form.channel][0]}`}</button>{/if}
</div>
{/if}
<label class="field"><span>{form.channel === EMAIL ? 'Alamat email' : 'Username'}</span><input bind:value={form.username} maxlength="200" autocomplete="off" autocapitalize="off" spellcheck="false" inputmode={form.channel === EMAIL ? 'email' : undefined} aria-invalid={errors.username ? 'true' : undefined} />{@render wrong('username')}</label>
<div>
  <label class="field"><span>Password<em>&nbsp;({form.had ? 'kosongkan kalau tidak diganti' : 'boleh menyusul'})</em></span><input bind:value={form.password} type={typed ? 'text' : 'password'} maxlength="200" autocomplete="new-password" autocapitalize="off" spellcheck="false" aria-invalid={errors.password ? 'true' : undefined} />{@render wrong('password')}</label>
  <label class="same see"><input type="checkbox" bind:checked={typed} />Lihat password</label>
</div>

<style>
  .see { margin: 8px 0 0; }
  /* Bagian depan URL dan isiannya terlihat sebagai satu kotak. */
  .url { display: flex; align-items: stretch; min-width: 0; background: #0c1110; border: 1px solid #766b4c; border-radius: 8px; }
  .url:hover { border-color: #a4925f; }
  .url:focus-within { outline: 2px solid #ebcd88; outline-offset: 2px; }
  .url.bad { border-color: #e08a68; }
  .url > :is(b, select) { flex: none; color: #c5c0b4; background-color: #202423; border-radius: 7px 0 0 7px; }
  .url b { padding: 0 10px 0 13px; line-height: 44px; font-size: 15px; font-weight: 400; }
  .url select { width: auto; height: 44px; border: 0; border-radius: 7px 0 0 7px; }
  .url input { flex: 1 1 0; width: 0; height: 44px; padding-left: 10px; background: none; border: 0; }
  .url :is(select, input):focus-visible { outline: none; }
  .swap { min-height: 32px; }
  @media (max-width: 900px) {
    /* Bagian depan LinkedIn panjang, jadi isiannya turun ke bawah. */
    .url:has(select) { flex-direction: column; }
    .url:has(select) select { width: 100%; border-radius: 7px 7px 0 0; }
    .url:has(select) input { flex: none; width: 100%; padding-left: 13px; }
  }
</style>
