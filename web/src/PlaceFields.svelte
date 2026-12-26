<!-- Lokasi berjenjang dari provinsi sampai kelurahan, dengan kodepos otomatis. Dipakai di pendaftaran dan tab Profile. -->
<script>
  // code: satu kode untuk semua tingkat, misalnya 34.04.17.2001. Tiap tingkat menambah satu bagian.
  let { wilayah, code, error, onChange } = $props();

  const LEVELS = ['Provinsi', 'Kabupaten/Kota', 'Kecamatan', 'Kelurahan/Desa'];
  let chosen = $derived(LEVELS.map((_, i) => {
    const parts = code.split('.');
    return code && parts.length > i ? parts.slice(0, i + 1).join('.') : '';
  }));
  function places(level) {
    const parent = level ? chosen[level - 1] : '';
    if (level && !parent) return [];
    return wilayah.filter((w) => w.code.split('.').length === level + 1 && (!parent || w.code.startsWith(parent + '.')));
  }
  let postcode = $derived(wilayah.find((w) => w.code === code)?.postcode ?? '');
</script>

<div class="grid five">
  {#each LEVELS as level, i (level)}
    <label class="field">
      <span>{level}</span>
      <select value={chosen[i]} disabled={i > 0 && !chosen[i - 1]} onchange={(e) => onChange(e.currentTarget.value || (i ? chosen[i - 1] : ''))}
        aria-invalid={error && !chosen[i] && (i === 0 || chosen[i - 1]) ? 'true' : undefined}>
        <option value="">Pilih {level.toLowerCase()}</option>
        {#each places(i) as p (p.code)}<option value={p.code}>{p.name}</option>{/each}
      </select>
    </label>
  {/each}
  <label class="field"><span>Kodepos</span><input value={postcode} placeholder="Otomatis" disabled /></label>
</div>
{#if error}<small class="wrong">{error}</small>{/if}

<style>
  .five { grid-template-columns: 1.1fr 1.45fr 1fr 1.1fr 92px; }
  @media (max-width: 1100px) { .five { grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); } }
</style>
