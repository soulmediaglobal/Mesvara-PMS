<!-- Absen sendiri di Beranda: hari ini di atas, lalu 4 hari sebelumnya. Semua hitungannya memakai jam server. -->
<script>
  import { STATUS, absen, between, duration, flags, loadAbsen } from './absen.svelte.js';

  let { now, onAbsen } = $props(); // now: jam server

  const name = (on) => new Date(`${on}T00:00:00Z`).toLocaleDateString('id-ID', { weekday: 'long', day: 'numeric', month: 'short', timeZone: 'UTC' });
  let data = $derived(absen.data);
  let today = $derived(data?.days[0]);
  let end = $derived(data ? `${data.date}T${data.hours.end}:00+07:00` : '');
  let left = $derived(end ? Math.ceil(between(now, end)) : 0);
  let worked = $derived(today?.in ? between(today.in.at, today.out?.at ?? now) : 0);
  let part = $derived(today?.in ? Math.min(100, Math.max(2, (worked / Math.max(1, between(today.in.at, end))) * 100)) : 0);
  let notes = $derived(today ? [...new Set([...flags(today.in), ...flags(today.out)])] : []);
</script>

<section>
  <h2>Absen saya</h2>
  {#if !data}
    {#if absen.error}<p class="notice" role="alert">{absen.error} <button type="button" onclick={loadAbsen}>Coba lagi</button></p>{:else}<p class="soft">Memuat…</p>{/if}
  {:else if !data.linked}
    <p class="notice">Akun ini belum tersambung ke data karyawan, jadi belum bisa absen.</p>
  {:else}
    <div class={['now', !today.in && 'ask']}>
      {#if !today.in}
        <div><b>{today.status ? `Hari ini ${STATUS[today.status.kind].toLowerCase()}` : 'Hari ini belum absen masuk'}</b><p class="soft">{today.status ? 'Tidak perlu absen. Kalau tetap bekerja, absennya masih bisa.' : data.required ? 'Absen dulu sebelum mulai kerja.' : 'Akun ini tidak wajib absen.'}</p></div><button type="button" class="gold" onclick={onAbsen}>Absen Masuk</button>
      {:else if !today.out}
        <div class="pair"><p><span class="soft">Masuk</span><b>{today.in.clock}</b></p><p><span class="soft">Sudah bekerja</span><b>{duration(worked)}</b></p></div>
        <div class="bar" aria-hidden="true"><span style:width="{part}%"></span></div>
        <p class={left > 0 ? 'tip' : 'warn'}>{left > 0 ? `Ingat absen pulang jam ${data.hours.end}, ${duration(left)} lagi.` : `Sudah lewat jam ${data.hours.end}. Jangan lupa absen pulang.`}</p>
        <button type="button" class="edge" onclick={onAbsen}>Absen Pulang</button>
      {:else}
        <div class="pair"><p><span class="soft">Masuk</span><b>{today.in.clock}</b></p><p><span class="soft">Pulang</span><b>{today.out.clock}</b></p><p><span class="soft">Total</span><b>{duration(worked)}</b></p></div>
      {/if}
      {#each notes as text (text)}<p class="warn">{text}</p>{/each}
    </div>
    {#each data.days.slice(1) as d (d.date)}
      <div class="past"><span>{name(d.date)}</span>
        {#if !d.in}<span class={d.status ? '' : 'soft'}>{d.status ? STATUS[d.status.kind] : 'Tidak ada absen'}</span>
        {:else if !d.out}<span><b>{d.in.clock}</b> <span class={d.status ? '' : 'warn'}>{d.status ? STATUS[d.status.kind] : 'Tidak absen pulang'}</span></span>
        {:else}<span><b>{d.in.clock}</b> sampai <b>{d.out.clock}</b><span class="soft sum">{duration(between(d.in.at, d.out.at))}</span></span>{/if}
      </div>
    {/each}
  {/if}
</section>

<style>
  h2 { margin-bottom: 14px; }
  .now { display: grid; gap: 12px; padding: 16px; background: #11181a; border: 1px solid #6b5a2b; border-radius: 12px; }
  .ask { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; }
  .ask b { font-size: 15px; font-weight: 600; }
  .pair { display: flex; flex-wrap: wrap; gap: 8px 36px; }
  .pair b { display: block; font-family: 'Mesvara Serif', Georgia, serif; font-size: 22px; font-weight: 400; line-height: 1.35; font-variant-numeric: tabular-nums; }
  .bar { height: 5px; overflow: hidden; background: #2b3231; border-radius: 9px; }
  .bar span { display: block; height: 100%; background: #cfa953; border-radius: 9px; }
  .tip { font-size: 14px; color: #ebcd88; }
  .now .warn { font-size: 14px; }
  .past { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 2px 16px; padding: 10px 0; font-size: 14px; color: #dcd6c8; border-bottom: 1px solid #2b3231; font-variant-numeric: tabular-nums; }
  .past b { font-weight: 600; color: #f6f0e5; }
  .sum { display: inline-block; min-width: 98px; margin-left: 14px; text-align: right; }
  .now .edge { display: none; } /* di laptop tombol pulangnya ada di header */
  @media (max-width: 900px) {
    .now :is(.gold, .edge) { display: flex; width: 100%; min-height: 50px; font-size: 15px; }
    .sum { min-width: 0; margin-left: 10px; }
  }
</style>
