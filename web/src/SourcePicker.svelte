<!-- Sumber permintaan di tahap 1, dipilih bertahap: Online atau Offline, channel, lalu akunnya. Pilihannya dari Konfigurasi. -->
<script>
  import SocialIcon from './SocialIcon.svelte';

  // sources: semua sumber dari /api/pilihan. value: nomor sumber yang dipilih. old: tulisan lama yang tidak ada di daftar.
  let { sources, value = $bindable(null), old = '', error = '' } = $props();

  // svelte-ignore state_referenced_locally
  const first = sources.find((s) => s.id === value); // yang tersimpan tetap tampil walau sudah nonaktif
  let mode = $state(first?.mode ?? '');
  let channel = $state(first?.channel ?? '');

  let shown = $derived(sources.filter((s) => s.active || s.id === first?.id));
  let channels = $derived([...new Set(shown.filter((s) => s.mode === 'online').map((s) => s.channel))]);
  let choices = $derived(shown.filter((s) => s.mode === mode && (mode === 'offline' || s.channel === channel)));
  let invalid = $derived(error ? 'true' : undefined);

  // Kalau pilihannya cuma satu, langsung terisi.
  function fill() {
    value = choices.length === 1 && choices[0].active ? choices[0].id : null;
  }
  function setMode(next) {
    if (next === mode) return;
    mode = next;
    channel = next === 'online' && channels.length === 1 ? channels[0] : '';
    fill();
  }
  function setChannel(next) {
    if (next === channel) return;
    channel = next;
    fill();
  }
</script>

<div class="steps">
  <div class="field"><span id="sumber-jenis">Sumber permintaan</span>
    <div class="pick" role="group" aria-labelledby="sumber-jenis">{#each [['online', 'Online'], ['offline', 'Offline']] as [key, label] (key)}<button type="button" class={mode === key ? 'on' : ''} aria-pressed={mode === key} aria-invalid={mode ? undefined : invalid} onclick={() => setMode(key)}>{label}</button>{/each}</div></div>

  {#if mode === 'online' && channels.length}
    <div class="field"><span id="sumber-channel">Channel</span>
      <div class="channels" role="group" aria-labelledby="sumber-channel">{#each channels as c (c)}<button type="button" aria-pressed={channel === c} aria-invalid={channel ? undefined : invalid} onclick={() => setChannel(c)}><SocialIcon channel={c} size={28} />{c}</button>{/each}</div></div>
  {/if}

  {#if choices.length}
    <label class="field last"><span>{mode === 'online' ? `Akun ${channel}` : 'Sumber offline'}</span>
      <select bind:value aria-invalid={invalid}>
        <option value={null}>{mode === 'online' ? 'Pilih akun' : 'Pilih sumber'}</option>
        {#each choices as s (s.id)}<option value={s.id}>{s.label}{s.active ? '' : ' (Nonaktif)'}</option>{/each}
      </select></label>
  {:else if mode && (mode === 'offline' || !channels.length)}
    <p class="soft">Belum ada sumber {mode} yang aktif. Tambahkan di Konfigurasi, Pengaturan Property.</p>
  {/if}

  {#if !value && old}<small>Tercatat sebelumnya: {old}</small>{/if}
  {#if error}<small class="wrong">{error}</small>{/if}
</div>

<style>
  .steps { display: grid; gap: 16px; margin-bottom: 18px; }
  .last { max-width: 440px; }
  .steps > small { font-size: 13px; }
  /* Sama dengan SourceForm.svelte. */
  .pick { display: flex; width: fit-content; padding: 3px; background: #0c1110; border: 1px solid #3b4240; border-radius: 10px; }
  .pick button { min-height: 38px; padding: 0 18px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .pick .on { color: #211a0b; background: #cfa953; }
  .channels { display: flex; flex-wrap: wrap; gap: 8px; }
  .channels button { display: inline-flex; align-items: center; gap: 9px; min-height: 44px; padding: 0 14px 0 8px; font-size: 14px; font-weight: 500; color: #d4cfc3; border: 1px solid #4a5150; border-radius: 99px; }
  .channels button:hover { border-color: #a4925f; }
  .channels button[aria-pressed='true'] { font-weight: 600; color: #f3e3bb; background: #2c2614; border-color: #cfa953; }
</style>
