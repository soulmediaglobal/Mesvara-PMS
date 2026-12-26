<!-- Pilihan dengan "Lainnya" yang bisa diketik sendiri. value berisi pilihannya atau yang diketik. -->
<script>
  // notes: keterangan di belakang pilihan tertentu, misalnya { Agastya: 'Owner Mesvara' }.
  let { label, notes = {}, choices, value, empty, otherLabel, error, optional = false, max = 60, onChange } = $props();

  let typing = $state(false); // "Lainnya" dipilih, tapi belum diketik
  let listed = $derived(choices.includes(value));
  let other = $derived(!listed && (typing || !!value));
  function choose(picked) {
    typing = picked === 'Lainnya';
    onChange(typing ? '' : picked);
  }
</script>

<div>
  <label class="field"><span>{label}{#if optional}<em>&nbsp;(opsional)</em>{/if}</span>
    <select value={listed ? value : other ? 'Lainnya' : ''} aria-invalid={error && !other ? 'true' : undefined} onchange={(e) => choose(e.currentTarget.value)}>
      <option value="">{empty}</option>
      {#each choices as name (name)}<option value={name}>{name}{notes[name] ? `, ${notes[name]}` : ''}</option>{/each}
      <option>Lainnya</option>
    </select></label>
  {#if other}<label class="field"><span>{otherLabel}</span><input {value} maxlength={max} autocomplete="off" aria-invalid={error ? 'true' : undefined} oninput={(e) => onChange(e.currentTarget.value)} /></label>{/if}
  {#if error}<small class="wrong">{error}</small>{/if}
</div>

<style>
  div { display: grid; align-content: start; gap: 12px; min-width: 0; }
</style>
