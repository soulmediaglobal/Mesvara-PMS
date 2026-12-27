<!-- Form satu sumber permintaan di Pengaturan Property. Online menunjuk ke akun di Akun Social Media, yang sudah ada atau baru. -->
<script>
  import AccountFields from './AccountFields.svelte';
  import SaveBar from './SaveBar.svelte';
  import SocialIcon from './SocialIcon.svelte';
  import { api, explain } from './shared.js';
  import { accountBody, changeChannel, newAccount } from './socialUrl.js';

  // source: sumber yang diubah, kosong untuk yang baru. data: jawaban /api/pengaturan-property.
  let { source, data, dirty = $bindable(false), onSaved, onReload, onCancel } = $props();

  const NEW = 'baru';
  // svelte-ignore state_referenced_locally
  let form = $state({ mode: source?.mode ?? '', name: source?.mode === 'offline' ? source.name : '', channel: source?.channel ?? '', pick: source?.accountId ?? '', owner: '' });
  let account = $state(newAccount());
  // svelte-ignore state_referenced_locally
  if (form.channel) choose(form.channel, form.pick);
  const snapshot = () => JSON.stringify([form, account]);
  const before = snapshot();
  let saving = $state(false);
  let failure = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let changed = $derived(snapshot() !== before);
  $effect(() => {
    dirty = changed;
    return () => (dirty = false);
  });

  let choices = $derived(data.accounts.filter((a) => a.channel === form.channel));
  let picked = $derived(choices.find((a) => a.id === form.pick));
  const usedBy = (a) => data.options.find((o) => o.accountId === a.id && o.id !== source?.id)?.name;

  function clear(...keys) {
    const left = Object.entries(errors).filter(([key]) => !keys.includes(key));
    if (left.length === Object.keys(errors).length) return;
    errors = Object.fromEntries(left);
    if (!left.length) failure = '';
  }
  // Kalau channel itu belum punya akun yang bisa dipilih, langsung isi data baru.
  function choose(channel, pick) {
    form.channel = channel;
    form.pick = pick || (data.accounts.some((a) => a.channel === channel && !data.options.some((o) => o.accountId === a.id && o.id !== source?.id)) ? '' : NEW);
    changeChannel(account, channel);
  }
  async function save(event) {
    event.preventDefault();
    if (saving) return;
    saving = true;
    failure = '';
    const detail = { mode: form.mode, name: form.name, channel: form.channel, owner: form.owner };
    if (form.pick === NEW) detail.account = accountBody(account);
    else if (form.pick) detail.accountId = form.pick;
    const res = await api(source ? 'PUT' : 'POST', `/api/pengaturan-property${source ? `/${source.id}` : ''}`, { list: 'sumber', version: source?.version ?? 0, source: detail });
    saving = false;
    if (res.status === 200) onSaved(res.data, source ? 'Sumber tersimpan.' : 'Sumber ditambahkan.');
    else ({ failure, stale, errors } = explain(res.status, res.data));
  }
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}

<form class="vf box" novalidate autocomplete="off" onsubmit={save}>
  <div class="field"><span id="jenis-permintaan">Jenis permintaan</span>
    <div class="pick" role="group" aria-labelledby="jenis-permintaan">{#each [['offline', 'Offline'], ['online', 'Online']] as [mode, label] (mode)}<button type="button" class={form.mode === mode ? 'on' : ''} aria-pressed={form.mode === mode} onclick={() => { form.mode = mode; clear('mode'); }}>{label}</button>{/each}</div>
    {@render wrong('mode')}</div>

  {#if form.mode === 'offline'}
    <label class="field"><span>Nama sumber</span><input bind:value={form.name} maxlength="60" autocomplete="off" placeholder="Misalnya Referensi pemilik" aria-invalid={errors.name ? 'true' : undefined} oninput={() => clear('name')} />{@render wrong('name')}</label>
  {:else if form.mode === 'online'}
    <div class="field"><span id="channel-sumber">Channel</span>
      <div class="channels" role="group" aria-labelledby="channel-sumber">{#each data.sourceChannels as c (c)}<button type="button" aria-pressed={form.channel === c} onclick={() => { if (c !== form.channel) choose(c); clear('channel', 'accountId', 'url', 'username'); }}><SocialIcon channel={c} size={28} />{c}</button>{/each}</div>
      {@render wrong('channel')}</div>
    {#if form.channel}
      {#if choices.length}
        <label class="field"><span>Akun {form.channel}</span>
          <select bind:value={form.pick} aria-invalid={errors.accountId ? 'true' : undefined} onchange={() => clear('accountId', 'owner')}>
            <option value="">Pilih akun</option>
            {#each choices as a (a.id)}<option value={a.id} disabled={!!usedBy(a)}>{a.username}{a.owner ? `, ${a.owner}` : ''}{usedBy(a) ? ` (sudah jadi ${usedBy(a)})` : ''}</option>{/each}
            <option value={NEW}>Isi data baru</option>
          </select>{@render wrong('accountId')}</label>
      {:else}<p class="soft gap">Belum ada akun {form.channel}. Data yang diisi di sini ikut tersimpan di Akun Social Media.</p>{/if}
      {#if form.pick === NEW}<div class="grid quad"><AccountFields bind:form={account} {errors} {clear} /></div>{/if}
      {#if picked?.owner}<p class="soft gap">Pemilik akun: <b>{picked.owner}</b>. Diubah dari tab Akun Social Media.</p>
      {:else if form.pick}
        <label class="field"><span>Nama pemilik akun</span><input bind:value={form.owner} maxlength="60" autocomplete="off" placeholder="Misalnya Fely" aria-invalid={errors.owner ? 'true' : undefined} oninput={() => clear('owner')} />
          <small class="soft">Nama sumbernya jadi "{form.channel} {form.owner.trim() || '…'}".</small>{@render wrong('owner')}</label>
      {/if}
    {/if}
  {/if}
  <SaveBar label="Simpan sumber" {saving} {changed} {failure} {stale} {onReload} {onCancel} />
</form>

<style>
  .field + :global(*), .grid + .field, .gap + :global(*) { margin-top: 18px; }
  .pick { display: flex; width: fit-content; padding: 3px; background: #0c1110; border: 1px solid #3b4240; border-radius: 10px; }
  .pick button { min-height: 34px; padding: 0 16px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .pick .on { color: #211a0b; background: #cfa953; }
  .channels { display: flex; flex-wrap: wrap; gap: 8px; }
  .channels button { display: inline-flex; align-items: center; gap: 9px; min-height: 44px; padding: 0 14px 0 8px; font-size: 14px; font-weight: 500; color: #d4cfc3; border: 1px solid #4a5150; border-radius: 99px; }
  .channels button:hover { border-color: #a4925f; }
  .channels button[aria-pressed='true'] { font-weight: 600; color: #f3e3bb; background: #2c2614; border-color: #cfa953; }
  .quad { grid-template-columns: repeat(auto-fit, minmax(min(100%, 340px), 1fr)); }
  small.soft { font-size: 13px; }
</style>
