<!-- Tab Kehadiran di halaman karyawan: ringkasan dan riwayat absen per bulan. Hanya dibaca, koreksinya di sub menu Absen. -->
<script>
  import SelfieAbsen from './SelfieAbsen.svelte';
  import { STATUS, between, duration, flags, letter, photo } from './absen.svelte.js';
  import { edits, reads } from './access.svelte.js';
  import { api, problem, today } from './shared.js';

  let { employee: e, open } = $props();

  const NOW = today().slice(0, 7);
  let month = $state(NOW);
  let data = $state.raw(null); // { month, first, days, hours, today }
  let error = $state('');
  let seen = $state.raw(null);
  let full = $derived(reads('absen')); // Finance hanya mendapat jamnya

  async function load() {
    const wanted = month;
    error = '';
    const res = await api('GET', `/api/karyawan/${e.id}/absen?bulan=${wanted}`);
    if (wanted !== month) return;
    if (res.status === 200) data = res.data;
    else error = problem(res.status);
  }
  $effect(() => { month; load(); });

  const move = (n) => { const d = new Date(`${month}-01T00:00:00Z`); d.setUTCMonth(d.getUTCMonth() + n); month = d.toISOString().slice(0, 7); };
  const format = (on, options) => new Date(`${on}T00:00:00Z`).toLocaleDateString('id-ID', { timeZone: 'UTC', ...options });
  const late = (d) => (d.in ? Math.max(0, Math.floor(between(`${d.date}T${data.hours.start}:00+07:00`, d.in.at))) : 0);
  const forgot = (d) => !!d.in && !d.out && !d.status && d.date < data.today;
  const TIMES = ['sakit', 'izin', 'cuti', 'libur'];

  let days = $derived(data?.days ?? []);
  let whole = $derived(days.filter((d) => d.in && d.out));
  let sums = $derived(data ? [
    ['Hari masuk', days.filter((d) => d.in).length],
    ['Total jam kerja', duration(whole.reduce((sum, d) => sum + Math.floor(between(d.in.at, d.out.at)), 0))],
    ['Lewat jam masuk', `${days.filter((d) => late(d) > 0).length} kali`],
    ['Tidak absen pulang', `${days.filter(forgot).length} kali`],
    ...(full ? [['Di luar lokasi', `${days.filter((d) => d.in?.outside || d.out?.outside).length} hari`]] : []),
    ...TIMES.map((kind) => [STATUS[kind], `${days.filter((d) => d.status?.kind === kind).length} hari`]),
    ['Tanpa keterangan', `${days.filter((d) => !d.in && !d.status).length} hari`],
  ] : []);
</script>

{#snippet cell(d, mark, kind)}
  <div class="mark">
    <span class="kind soft">{kind === 'masuk' ? 'Masuk' : 'Pulang'}</span>
    {#if mark}
      {#if mark.photo}<button type="button" class="pic" aria-label="Lihat selfie absen {kind} {format(d.date, { day: 'numeric', month: 'long' })}" onclick={() => (seen = { mark, kind })}><img src={photo(mark)} alt="" loading="lazy" /></button>{/if}
      <div>
        <p><b>{mark.clock}</b>{#if mark.nextDay}<span class="soft after">hari berikutnya</span>{/if}</p>
        {#if kind === 'masuk' && d.status}<p><b class="tag">{STATUS[d.status.kind]}</b>{d.status.note ? ` ${d.status.note}` : ''}</p>{/if}
        {#if kind === 'masuk' && late(d) > 0}<p class="soft">Lewat {duration(late(d))}</p>{/if}
        {#if mark.place && !mark.outside}<p class="soft">{mark.place}</p>{/if}
        {#each flags(mark) as text (text)}<p class="warn">{text}</p>{/each}
        {#if mark.reason}<p class="soft">{mark.photo ? 'Dikoreksi' : 'Diisi'} {mark.by}{mark.original ? ` dari ${mark.original}` : ''}: {mark.reason}</p>{/if}
      </div>
    {:else}<p class={forgot(d) ? 'warn' : 'soft'}>{forgot(d) ? 'Tidak absen pulang' : 'Belum pulang'}</p>{/if}
  </div>
{/snippet}

<div class="top"><h2>Kehadiran</h2>
  <div class="months">
    <button type="button" class="edge" aria-label="Bulan sebelumnya" disabled={!data?.first || month <= data.first} onclick={() => move(-1)}>←</button>
    <b aria-live="polite">{format(`${month}-01`, { month: 'long', year: 'numeric' })}</b>
    <button type="button" class="edge" aria-label="Bulan berikutnya" disabled={month >= NOW && month >= (data?.last ?? '')} onclick={() => move(1)}>→</button>
  </div>
</div>

{#if error}<p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
{:else if !data}<p class="soft">Memuat…</p>
{:else if !data.first}<p class="notice">Belum ada catatan kehadiran.{e.username ? '' : ' Karyawan ini belum punya akun login, jadi belum bisa absen sendiri.'}</p>
{:else}
  <dl>{#each sums as [label, value] (label)}<div><dt>{label}</dt><dd>{value}</dd></div>{/each}</dl>
  {#if days.length}
    <div class="row heads" aria-hidden="true"><span>Tanggal</span><span>Masuk</span><span>Pulang</span><span>Lama kerja</span></div>
    {#each days as d (d.date)}
      <div class="row">
        <div class="date"><b>{format(d.date, { weekday: 'long', day: 'numeric', month: 'short' })}</b>{#if edits('absen')}<a href="/karyawan/absen/{d.date}" aria-label="Buka {format(d.date, { day: 'numeric', month: 'long' })} di menu Absen" onclick={(event) => open(event, `/karyawan/absen/${d.date}`)}>Buka di menu Absen</a>{/if}</div>
        {#if d.in}{@render cell(d, d.in, 'masuk')}{@render cell(d, d.out, 'pulang')}
        {:else}<p class="wide">{#if d.status}<b class="tag">{STATUS[d.status.kind]}</b>{#if d.status.note}<span class="soft">{d.status.note}</span>{/if}{#if d.status.letter}<a href={letter(d.status)} target="_blank" rel="noopener noreferrer">Surat dokter</a>{/if}{:else}<span class="warn">Tanpa keterangan</span>{/if}</p>{/if}
        <p class="long">{#if d.in && d.out}<span class="kind soft">Lama kerja</span>{duration(Math.floor(between(d.in.at, d.out.at)))}{/if}</p>
      </div>
    {/each}
  {:else}<p class="notice">Tidak ada catatan di bulan ini.</p>{/if}
  <p class="soft foot">Sakit, izin, cuti, dan libur diisi Admin di menu Absen. Hari yang lewat tanpa absen dan belum diisi tampil sebagai Tanpa keterangan. Total jam kerja hanya menghitung hari yang absen masuk dan pulangnya lengkap.</p>
{/if}

{#if seen}<SelfieAbsen name={e.name} mark={seen.mark} kind={seen.kind} onClose={() => (seen = null)} />{/if}

<style>
  .months { display: flex; align-items: center; gap: 8px; }
  .months b { min-width: 150px; font-size: 15px; font-weight: 600; text-align: center; }
  dl { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 18px 24px; margin: 4px 0 26px; }
  dt { font-size: 13px; color: #b5b0a4; }
  dd { margin: 2px 0 0; font-family: 'Mesvara Serif', Georgia, serif; font-size: 22px; line-height: 1.3; font-variant-numeric: tabular-nums; }
  .row { display: grid; grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.2fr) minmax(0, 1.2fr) 130px; gap: 8px 24px; align-items: start; padding: 14px 0; font-size: 14px; border-bottom: 1px solid #2b3231; overflow-wrap: anywhere; }
  .row b { font-size: 15px; font-weight: 600; font-variant-numeric: tabular-nums; }
  .heads { padding: 8px 0; font-size: 13px; color: #b5b0a4; }
  .heads > :last-child, .long { text-align: right; }
  .date a { display: block; width: fit-content; margin-top: 2px; font-size: 13px; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .wide { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 14px; grid-column: 2 / 4; }
  .wide a { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .row .tag { margin: 0; font-size: 13px; }
  .soft.after { margin-left: 6px; }
  .mark { display: flex; gap: 12px; }
  .mark > div { flex: 1; min-width: 0; }
  .row .warn { font-size: 13px; }
  .pic { flex: none; width: 48px; height: 48px; overflow: hidden; border: 1px solid #6b5a2b; border-radius: 10px; }
  .pic:hover { border-color: #ebcd88; }
  .pic img { width: 100%; height: 100%; object-fit: cover; }
  .kind { display: none; }
  .foot { max-width: 720px; margin-top: 14px; }
  @media (max-width: 760px) {
    .months { width: 100%; }
    .months b { flex: 1; }
    dl { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .heads { display: none; }
    .wide { grid-column: auto; }
    .row { grid-template-columns: minmax(0, 1fr); gap: 10px; }
    .date { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 2px 12px; }
    .kind { display: block; flex: none; width: 74px; padding: 0; }
    .long { display: flex; gap: 12px; text-align: left; }
    .long:empty { display: none; }
  }
</style>
