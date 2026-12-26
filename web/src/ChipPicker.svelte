<script>
  // Pilihan yang dicentang, bisa lebih dari satu, dan bisa ditambah dengan mengetik.
  let { notes = {}, choices, selected, addLabel, placeholder, max, onChange } = $props();

  let added = $state([]); // tambahan yang belum tersimpan
  let typed = $state('');
  let all = $derived([...new Set([...choices, ...selected, ...added])]);

  function toggle(name, on) {
    onChange(on ? [...selected, name] : selected.filter((x) => x !== name));
  }
  function add() {
    const name = typed.trim().replace(/\s+/g, ' ');
    typed = '';
    if (!name) return;
    const known = all.find((x) => x.toLowerCase() === name.toLowerCase());
    if (!known) added.push(name);
    if (!selected.includes(known ?? name)) toggle(known ?? name, true);
  }
</script>

<div class="people">
  {#each all as name (name)}
    <label class="chip"><input type="checkbox" checked={selected.includes(name)} onchange={(e) => toggle(name, e.currentTarget.checked)} />{name}{#if notes[name]}<small>{notes[name]}</small>{/if}</label>
  {/each}
</div>
<div class="add">
  <label class="field">
    <span>{addLabel}</span>
    <input bind:value={typed} maxlength={max} autocomplete="off" {placeholder} onchange={add}
      onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); add(); } }} />
  </label>
  <button type="button" class="small" onclick={add}>Tambah</button>
</div>

<style>
  .people { display: flex; flex-wrap: wrap; gap: 10px; }
  .chip { display: flex; align-items: center; gap: 9px; min-height: 42px; padding: 0 14px; font-size: 15px; background: #0c1110; border: 1px solid #766b4c; border-radius: 8px; cursor: pointer; overflow-wrap: anywhere; }
  .chip:has(:checked) { color: #ebcd88; background: rgb(216 174 82 / 0.14); border-color: #d8ae52; }
  .chip small { font-size: 13px; color: #b5b0a4; }
  .chip input { width: 17px; height: 17px; margin: 0; accent-color: #d8ae52; }
  .add { display: flex; align-items: end; gap: 10px; max-width: 420px; margin-top: 14px; }
  .add .field { flex: 1; }
  .add .small { min-height: 46px; }
</style>
