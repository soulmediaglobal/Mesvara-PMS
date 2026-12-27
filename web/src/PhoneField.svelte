<!-- Nomor HP dengan kode negara yang dipilih. value tetap satu nomor utuh, misalnya +6281574555114, dan kosong kalau nomornya belum diisi. -->
<script>
  let { label, value, error, optional = false, onChange } = $props();

  const CODES = [['+62', 'Indonesia'], ['+60', 'Malaysia'], ['+65', 'Singapura'], ['+66', 'Thailand'], ['+61', 'Australia'], ['+81', 'Jepang'], ['+82', 'Korea Selatan'], ['+86', 'Tiongkok'], ['+91', 'India'], ['+971', 'Uni Emirat Arab'], ['+31', 'Belanda'], ['+33', 'Prancis'], ['+44', 'Inggris'], ['+49', 'Jerman'], ['+1', 'Amerika Serikat dan Kanada']];
  const codeOf = (phone) => CODES.find(([c]) => phone.startsWith(c))?.[0];

  // svelte-ignore state_referenced_locally
  let code = $state(codeOf(value) ?? '+62');
  // svelte-ignore state_referenced_locally
  let rest = $state(value.slice(codeOf(value)?.length ?? 0));

  function type(event) {
    let text = event.currentTarget.value.trim();
    // Nomor lengkap yang ditempel: kode negaranya pindah ke pilihan.
    if (text.startsWith('+')) {
      const full = '+' + text.replace(/\D/g, '');
      const found = codeOf(full);
      if (found) {
        code = found;
        text = full.slice(found.length);
      }
    }
    let digits = text.replace(/\D/g, '');
    if (code === '+62' && digits.startsWith('628')) digits = digits.slice(2);
    rest = digits.replace(/^0+/, '').slice(0, 14);
    event.currentTarget.value = rest;
    send();
  }
  const send = () => onChange(rest ? code + rest : '');
</script>

<div class="field">
  <span>{label}{#if optional}<em>&nbsp;(opsional)</em>{/if}</span>
  <div class="phone">
    <!-- Kotaknya hanya menampilkan kode, daftarnya menampilkan nama negara. -->
    <div class="code"><b aria-hidden="true">{code}</b>
      <select aria-label="Kode negara {label}" bind:value={code} onchange={send}>
        {#each CODES as [c, country] (c)}<option value={c}>{c} {country}</option>{/each}
      </select></div>
    <input value={rest} type="tel" inputmode="numeric" autocomplete="off" placeholder="81234567890" aria-label={label} aria-invalid={error ? 'true' : undefined} oninput={type} />
  </div>
  {#if error}<small class="wrong">{error}</small>{/if}
</div>

<style>
  .phone { display: grid; grid-template-columns: 88px minmax(0, 1fr); gap: 8px; }
  .code { position: relative; }
  .code b { position: absolute; left: 14px; top: 0; line-height: 46px; font-size: 15px; font-weight: 400; color: #f6f0e5; pointer-events: none; }
  .code select { color: transparent; }
  .code option { color: #f6f0e5; background: #0c1110; }
</style>
