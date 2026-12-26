<!-- Tab Profile, rekening pencairan milik pemilik. Satu jadi utama untuk tiap property. -->
<script>
  import SaveBar from './SaveBar.svelte';
  import { minute } from './shared.js';

  let { property, ed, banks } = $props();

  let profile = $derived(property.profile);
  let list = $derived(profile.accounts);
  let path = $derived(`/api/property/${property.id}/rekening`);
  let editing = $derived(ed.key === 'rekening' && !!ed.form);
  const ACTIONS = { tambah: 'Ditambah', ubah: 'Diubah', hapus: 'Dihapus', utama: 'Jadi utama' };

  function save(event) {
    event.preventDefault();
    const { id } = ed.form;
    ed.send(id ? 'PUT' : 'POST', id ? `${path}/${id}` : path, { ...ed.form, ownerId: profile.ownerId }, 'Rekening tersimpan.');
  }
  function remove(a) {
    if (!confirm(`Hapus rekening ${a.bank} ${a.number} a.n. ${a.holder}? Riwayatnya tetap tersimpan.`)) return;
    ed.send('DELETE', `${path}/${a.id}`, { version: a.version }, 'Rekening dihapus.', 'rekening');
  }
  const main = (a) => ed.send('PUT', `${path}/${a.id}/utama`, { version: a.version }, `${a.bank} ${a.number} jadi rekening utama.`, 'rekening');
  let busy = $derived(ed.saving || !!ed.form);
</script>

{#snippet wrong(key)}{#if ed.errors[key]}<small class="wrong">{ed.errors[key]}</small>{/if}{/snippet}

<div class="top head">
  <div><h3>Rekening Pemilik</h3><p class="soft">Tujuan transfer bagi hasil. Saldonya tidak dicatat, karena bisa bercampur dengan uang lain. Yang dipakai untuk property ini ditandai "Utama".</p></div>
  {#if !editing}<button type="button" class="edge" onclick={() => ed.open('rekening', { id: 0, version: 0, bank: '', number: '', holder: '' })}>Tambah rekening</button>{/if}
</div>
{#if editing}
  <form class="vf box" novalidate onsubmit={save}>
    <div class="grid three">
      <label class="field"><span>Nama bank</span>
        <select bind:value={ed.form.bank} aria-invalid={ed.errors.bank ? 'true' : undefined}>
          <option value="">Pilih bank</option>
          {#each banks as bank (bank)}<option>{bank}</option>{/each}
        </select>{@render wrong('bank')}</label>
      <label class="field"><span>Nomor rekening</span><input bind:value={ed.form.number} inputmode="numeric" autocomplete="off" aria-invalid={ed.errors.number ? 'true' : undefined} />{@render wrong('number')}</label>
      <label class="field"><span>Nama pemilik rekening</span><input bind:value={ed.form.holder} maxlength="120" autocomplete="off" aria-invalid={ed.errors.holder ? 'true' : undefined} />{@render wrong('holder')}</label>
    </div>
    <SaveBar label="Simpan rekening" saving={ed.saving} changed={ed.changed} failure={ed.failure} stale={ed.stale} onReload={ed.reload} onCancel={ed.close} />
  </form>
{:else if ed.key === 'rekening' && ed.failure}
  <p class="warn fail" role="alert">{ed.failure} {#if ed.stale}<button type="button" class="reload" onclick={ed.reload}>Muat data terbaru</button>{/if}</p>
{/if}

{#each list as a (a.id)}
  <div class="item">
    <div class="what"><b>{a.bank} {a.number}</b>{#if a.main}<span class="tag">Utama</span>{/if}
      <p class="soft">a.n. {a.holder}{#if a.usedBy.length}. Utama juga di {a.usedBy.join(', ')}{/if}</p></div>
    <div class="do">
      {#if !a.main}<button type="button" class="edge" disabled={busy} onclick={() => main(a)}>Jadikan utama</button>{/if}
      <button type="button" class="edge" disabled={busy} onclick={() => ed.open('rekening', { id: a.id, version: a.version, bank: a.bank, number: a.number, holder: a.holder })}>Ubah</button>
      <button type="button" class="edge" disabled={busy} onclick={() => remove(a)}>Hapus</button>
    </div>
  </div>
{:else}
  <p class="warn">Belum ada rekening</p>
{/each}
{#if list.length && !list.some((a) => a.main)}<p class="warn fail">Belum ada rekening utama untuk property ini.</p>{/if}
{#if profile.accountLog.length}
  <details>
    <summary>Riwayat perubahan rekening</summary>
    {#each profile.accountLog as l}
      <p class="log"><span class="soft">{minute(l.at)}, {l.by}</span><span>{ACTIONS[l.action]}{l.unitName ? ` di ${l.unitName}` : ''}: {l.previous ? `${l.previous} menjadi ` : ''}{l.account}</span></p>
    {/each}
  </details>
{/if}

<style>
  .head { margin-top: 26px; }
  .head .soft { margin-top: 4px; }
  .fail { margin: 12px 0; font-size: 14px; }
  .reload { color: #ebcd88; text-decoration: underline; }
  details { margin-top: 14px; font-size: 14px; }
  summary { width: fit-content; padding: 8px 0; color: #ebcd88; cursor: pointer; }
  .log { display: flex; flex-wrap: wrap; gap: 2px 18px; padding: 7px 0; border-bottom: 1px solid #2b3231; overflow-wrap: anywhere; }
</style>
