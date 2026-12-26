<!-- Tab Profile, bagian pemilik dan pengelola. Datanya sama dengan tahap 1 pendaftaran. -->
<script>
  import SaveBar from './SaveBar.svelte';

  let { property, ed } = $props();

  let profile = $derived(property.profile);
  let p = $derived(profile.people);
  let editing = $derived(ed.key === 'orang' && !!ed.form);
  let shared = $derived([...(profile.units > 1 ? ['property lain di pendaftaran ini'] : []), ...profile.ownerVillas]);

  // manager: awalan isian di server.
  const rows = (who) => [
    ['Nama', p[`${who}Name`], true],
    ['Nomor HP', p[`${who}Phone`], true],
    ['Email', p[`${who}Email`]],
    ['Alamat', p[`${who}Address`]],
  ];
  function save(event) {
    event.preventDefault();
    ed.send('PUT', `/api/property/${property.id}/orang`, { people: ed.form, villaVersion: profile.villaVersion }, 'Data pemilik dan pengelola tersimpan.');
  }
</script>

{#snippet field(key, label, attrs = {}, optional = false)}
  <label class="field"><span>{label}{#if optional}<em>&nbsp;(opsional)</em>{/if}</span>
    <input bind:value={ed.form[key]} autocomplete="off" aria-invalid={ed.errors[key] ? 'true' : undefined} {...attrs} />
    {#if ed.errors[key]}<small class="wrong">{ed.errors[key]}</small>{/if}</label>
{/snippet}
{#snippet person(who, title)}
  <div>
    <h3>{title}</h3>
    {#each rows(who) as [name, value, needed] (name)}
      <p class="line"><span class="soft">{name}</span><b class={!value && needed && 'warn'}>{value || (needed ? 'Belum diisi' : '-')}</b></p>
    {/each}
  </div>
{/snippet}

<div class="top"><h2>Profil Pemilik & Pengelola</h2>{#if !editing}<button type="button" class="edge" onclick={() => ed.open('orang', p)}>Ubah pemilik & pengelola</button>{/if}</div>
{#if editing}
  <form class="vf box" novalidate onsubmit={save}>
    <p class="soft note">Data di Pendaftaran Property ikut berubah.{#if shared.length}{' '}Data pemilik ini juga dipakai di {shared.join(', ')}.{/if}</p>
    <h3>Pemilik</h3>
    <div class="grid four">
      {@render field('ownerName', 'Nama', { maxlength: 120 })}
      {@render field('ownerPhone', 'Nomor HP', { type: 'tel', placeholder: '0812 3456 7890' })}
      {@render field('ownerEmail', 'Email', { type: 'email' }, true)}
      {@render field('ownerAddress', 'Alamat', { maxlength: 500 }, true)}
    </div>
    <h3 class="next">Pengelola</h3>
    <label class="same"><input type="checkbox" bind:checked={ed.form.managerSame} /> Samakan data dengan pemilik</label>
    {#if !ed.form.managerSame}
      <div class="grid four">
        {@render field('managerName', 'Nama', { maxlength: 120 })}
        {@render field('managerPhone', 'Nomor HP', { type: 'tel', placeholder: '0812 3456 7890' })}
        {@render field('managerEmail', 'Email', { type: 'email' }, true)}
        {@render field('managerAddress', 'Alamat', { maxlength: 500 }, true)}
      </div>
    {/if}
    <SaveBar label="Simpan pemilik & pengelola" saving={ed.saving} changed={ed.changed} failure={ed.failure} stale={ed.stale} onReload={ed.reload} onCancel={ed.close} />
  </form>
{:else}
  <div class="people">
    {@render person('owner', 'Pemilik')}
    {#if p.managerSame}<div><h3>Pengelola</h3><p class="line"><span>Sama dengan pemilik</span></p></div>
    {:else}{@render person('manager', 'Pengelola')}{/if}
  </div>
{/if}

<style>
  .people { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr)); gap: 20px 40px; }
  .people h3 { margin-bottom: 4px; }
  .note { margin-bottom: 16px; }
  form h3 { margin-bottom: 12px; }
  form h3.next { margin-top: 24px; }
</style>
