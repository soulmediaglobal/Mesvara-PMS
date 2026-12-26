<!-- Tanda "Belum ada" untuk property yang sudah berjalan. Hanya tampil di pendaftaran seperti itu. -->
<script>
  import { ABSENT } from './shared.js';

  // marks: kunci yang ditandai. onChange boleh mengembalikan false kalau gagal disimpan.
  let { villa, stage, marks, disabled = false, onChange } = $props();

  let groups = $derived(ABSENT.filter((g) => g.stage === stage));
  async function toggle(input, key) {
    const next = groups.map((g) => g.key).filter((k) => (k === key ? input.checked : marks.includes(k)));
    if ((await onChange(next)) === false) input.checked = marks.includes(key);
  }
</script>

{#if villa.form.running}
  <div class="offer" role="group" aria-label="Data yang belum ada">
    <p>Property ini sudah berjalan. Centang yang datanya belum ada, supaya tetap bisa lanjut. Bisa dilengkapi kapan saja.</p>
    <div>
      {#each groups as g (g.key)}
        <label><input type="checkbox" checked={marks.includes(g.key)} {disabled} onchange={(e) => toggle(e.currentTarget, g.key)} /> {g.label} belum ada</label>
      {/each}
    </div>
  </div>
{/if}

<style>
  div div { display: flex; flex-wrap: wrap; gap: 4px 24px; }
  label { display: flex; align-items: center; gap: 10px; min-height: 32px; cursor: pointer; }
  input { width: 18px; height: 18px; margin: 0; accent-color: #d8ae52; }
</style>
