<!-- Tab Profile: pemilik dan pengelola, data property, listing OTA, dan dompet. -->
<script>
  import { Editor } from './editor.svelte.js';
  import OwnerCapital from './OwnerCapital.svelte';
  import ProfileAccounts from './ProfileAccounts.svelte';
  import ProfileListings from './ProfileListings.svelte';
  import ProfilePeople from './ProfilePeople.svelte';
  import ProfilePlace from './ProfilePlace.svelte';
  import ProfileWallets from './ProfileWallets.svelte';
  import { reads } from './access.svelte.js';
  import { api, page, problem } from './shared.js';

  let { property, home, open, onSaved, onReload } = $props();

  const ed = new Editor((latest, message) => onSaved(latest, message), () => onReload());
  let options = $state.raw(null); // pilihan lokasi, jenis, dan OTA
  let error = $state('');

  $effect(() => {
    page.unsaved = ed.changed;
    return () => (page.unsaved = false);
  });
  async function load() {
    error = '';
    const { status, data } = await api('GET', '/api/pilihan');
    if (status === 200) options = data;
    else error = problem(status);
  }
  load();
</script>

{#if error}
  <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
{:else if options}
  <div class="parts">
    <section><ProfilePeople {property} {ed} />{#if reads('profile')}<ProfileAccounts {property} {ed} banks={options.banks} /><OwnerCapital {property} {ed} {home} {open} />{/if}</section>
    <section><ProfilePlace {property} {ed} {options} /></section>
    <section><ProfileListings {property} {ed} otas={options.otas} /></section>
    {#if reads('profile')}<section><ProfileWallets {property} {ed} /></section>{/if}
  </div>
{/if}

<style>
  .parts > section + section { margin-top: 34px; padding-top: 28px; border-top: 1px solid #3b4240; }
</style>
