<!-- Tab Histori di halaman karyawan: linimasa dan detail perekrutannya. Hanya dibaca, sumbernya data rekrutmen, data karyawan, dan penugasan. -->
<script>
  import { untrack } from 'svelte';
  import { sees } from './access.svelte.js';
  import { RECRUIT_STAGES, api, day, problem, rupiah, today } from './shared.js';

  let { employee: e, open } = $props();

  let c = $state.raw(null); // data rekrutmennya
  let error = $state('');

  async function load() {
    error = '';
    const { status, data } = await api('GET', `/api/kandidat/${e.candidateId}`);
    if (status === 200) c = data.candidate;
    else error = problem(status);
  }
  untrack(() => { if (e.candidateId) load(); });

  const now = today();
  const dateOf = (time) => new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Jakarta' }).format(new Date(time));

  // Urutannya mengikuti tanggal. Yang tanggalnya sama tetap sesuai urutan di sini.
  let events = $derived([
    ...(c ? [
      [c.appliedOn, 'Melamar', c.position],
      ...c.history.flatMap((h, i) => [
        [dateOf(h.finishedOn), `${RECRUIT_STAGES[h.stage - 1].label} selesai`],
        ...(i === c.history.length - 1 ? [[dateOf(h.finishedOn), 'Resmi jadi karyawan']] : []),
      ]),
    ] : []),
    [e.joinedOn, 'Mulai kerja', [e.position, e.status].filter(Boolean).join(', ')],
    [e.contractFrom !== e.joinedOn && e.contractFrom, 'Kontrak mulai'],
    ...e.assignments.flatMap((a) => [[a.startedOn, `Mulai bertugas di ${a.property}`, a.role], [a.endedOn, `Selesai bertugas di ${a.property}`, a.role]]),
    [e.probationUntil, 'Masa percobaan berakhir'],
    [e.contractUntil, 'Kontrak berakhir'],
    [!e.active && e.leftOn, 'Keluar'],
  ].filter(([on]) => on).sort((a, b) => a[0].localeCompare(b[0])));
  let undated = $derived(e.assignments.filter((a) => !a.startedOn).length);
  const passed = (stage) => c.history.some((h) => h.stage === stage);
</script>

{#snippet line(label, value)}<p class="line"><span class="soft">{label}</span><b class={!value && 'none'}>{value || 'Tidak diisi'}</b></p>{/snippet}
{#snippet notes(text)}{#if text}<p class="soft about">Catatan</p><p class="notes">{text}</p>{/if}{/snippet}

<div class="top"><h2>Histori</h2></div>

{#if error}<p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
{:else if e.candidateId && !c}<p class="soft">Memuat…</p>
{:else}
  <h3>Linimasa</h3>
  {#if events.length}
    <ol>
      {#each events as [on, title, about], n (n)}
        <li class={on > now ? 'next' : ''}><time datetime={on}>{day(on)}</time><div><b>{title}</b>{#if about}<span class="soft">{about}</span>{/if}{#if on > now}<span class="soft">Belum lewat</span>{/if}</div></li>
      {/each}
    </ol>
  {:else}<p class="soft">Belum ada tanggal yang bisa ditampilkan. Isi tanggal masuk di tab Profile.</p>{/if}
  {#if undated}<p class="soft gap">{undated} penugasan belum punya tanggal mulai, jadi belum masuk linimasa.</p>{/if}

  <h3 class="next-part">Detail perekrutan</h3>
  {#if c}
    <div class="cols">
      <section>
        <h4>Lamaran Masuk</h4>
        {@render line('Posisi yang dilamar', c.position)}
        {@render line('Status kerja', c.status)}
        {@render line('Sumber lamaran', c.source)}
        {@render line('Tanggal melamar', c.appliedOn && day(c.appliedOn))}
        {@render notes(c.notes)}
      </section>
      {#if passed(2)}<section>
        <h4>Interview</h4>
        {@render line('Tanggal', c.interviewOn && `${day(c.interviewOn)}${c.interviewTime ? `, ${c.interviewTime}` : ''}`)}
        {@render line('Pewawancara', c.interviewer)}
        {@render line('Hasil', c.interviewResult)}
        {@render notes(c.interviewNotes)}
      </section>{/if}
      <section>
        <h4>Penawaran</h4>
        {@render line('Gaji yang ditawarkan', c.pay !== null && `${rupiah.format(c.pay)}${c.payPer ? ` per ${c.payPer}` : ''}`)}
        {@render line('Mulai kerja', c.startOn && day(c.startOn))}
        {@render line('Jawaban', c.answer)}
      </section>
      <section>
        <h4>Dokumen dan Kontrak</h4>
        <p class="soft">Sudah pindah ke data karyawan.</p>
        <p class="links">{#each [['dokumen', 'dokumen', 'Tab Dokumen'], ['gaji', 'gaji', 'Tab Gaji']].filter(([area]) => sees(area)) as [, to, label] (to)}<a href="/karyawan/{e.id}/{to}" onclick={(event) => open(event, `/karyawan/${e.id}/${to}`)}>{label}</a>{/each}</p>
      </section>
      {#if passed(5)}<section>
        <h4>Onboarding</h4>
        {#each c.tasks as t (t)}<p class="line"><span>{t.name}</span><span class="good">Selesai</span></p>{:else}<p class="soft">Tidak ada kegiatan.</p>{/each}
      </section>{/if}
    </div>
  {:else}<p class="soft">Masuk tanpa lewat rekrutmen.</p>{/if}
{/if}

<style>
  h3 { margin-bottom: 14px; }
  h4 { margin-bottom: 6px; font-size: 15px; font-weight: 600; color: #ebcd88; }
  .next-part { margin-top: 34px; }
  ol { margin: 0; padding: 0; list-style: none; }
  li { position: relative; display: grid; grid-template-columns: 150px minmax(0, 1fr); gap: 34px; padding-bottom: 18px; font-size: 15px; }
  li::before { content: ''; position: absolute; top: 7px; left: 162px; width: 9px; height: 9px; background: #cfa953; border-radius: 50%; }
  li::after { content: ''; position: absolute; top: 20px; bottom: -3px; left: 166px; width: 1px; background: #524b34; }
  li:last-child { padding-bottom: 0; }
  li:last-child::after { display: none; }
  li.next::before { background: #0b1011; box-shadow: inset 0 0 0 2px #cfa953; }
  li.next b { font-weight: 500; }
  li span { display: block; font-size: 14px; }
  time { font-size: 14px; color: #c5c0b4; font-variant-numeric: tabular-nums; }
  .cols { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 28px 40px; }
  .none { font-weight: 400; color: #9d9a91; }
  .about { margin-top: 10px; }
  .notes { font-size: 14px; line-height: 1.5; white-space: pre-line; overflow-wrap: anywhere; }
  .gap { margin-top: 14px; font-size: 14px; }
  .links { display: flex; flex-wrap: wrap; gap: 6px 20px; margin-top: 8px; }
  .links a { font-weight: 600; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  @media (max-width: 900px) {
    .cols { grid-template-columns: 1fr; }
    li { grid-template-columns: 1fr; gap: 2px; padding-left: 24px; }
    li::before { left: 0; }
    li::after { left: 4px; }
  }
</style>
