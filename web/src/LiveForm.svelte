<script>
  import { untrack } from 'svelte';
  import AgreementForm from './AgreementForm.svelte';
  import { ABSENT, STAGES, agreementNotice, api, day, minute, operationalStatus, placeName, problem, rupiah, thousands, today } from './shared.js';

  let { id, villa, wilayah, sources, dirty = $bindable(false), onSaved, onReload, onOpen } = $props();

  let on = $state(untrack(() => villa.operationalOn));
  let failure = $state('');
  let message = $state('');
  let saving = $state(false);
  let stale = $state(false);

  let changed = $derived(on !== villa.operationalOn);
  $effect(() => {
    dirty = changed || renewalDirty;
  });
  $effect(() => () => (dirty = false));

  let form = $derived(villa.form);
  let visit = $derived(villa.visit);
  let proposal = $derived(villa.proposal);
  let agreement = $derived(villa.agreement);

  // Riwayat PKS: PKS tahap 4 dan semua perpanjangannya, urut dari yang paling lama.
  let agreements = $derived([{ id: 0, absent: villa.absent.filter((k) => ABSENT.some((g) => g.key === k && g.stage === 4)), ...agreement }, ...villa.renewals]
    .sort((a, b) => a.validFrom.localeCompare(b.validFrom)));
  let last = $derived(agreements.reduce((a, b) => (b.validUntil > a.validUntil ? b : a)));
  let notice = $derived(agreementNotice(last.validUntil));
  const nextDay = (on) => new Date(Date.parse(on) + 86400000).toISOString().slice(0, 10);
  const standing = (a) => (a.validUntil < today() ? 'Berakhir' : a.validFrom > today() ? 'Belum mulai' : 'Berlaku');
  let renewing = $state.raw(null); // perpanjangan yang formnya sedang terbuka
  let renewalDirty = $state(false);
  let renewalMessage = $state('');
  function renew(a) {
    renewalMessage = '';
    renewing = a ?? { id: 0, management: [], owner: [], photos: [], signedOn: '', signedTime: '', validFrom: nextDay(last.validUntil), validUntil: '', ownerShare: last.ownerShare, absent: [] };
  }
  // Hanya pengingat, tidak mengunci.
  let outside = $derived(!!on && !agreements.some((a) => on >= a.validFrom && on <= a.validUntil));
  let absent = $derived(ABSENT.filter((g) => villa.absent.includes(g.key)));

  const sum = (list, value) => list.reduce((total, x) => total + (value(x) ?? 0), 0);
  const buys = (status) => status === 'owner' || status === 'manajemen';
  const percent = (value) => thousands.format(value);
  const clock = (time) => time.replace(':', '.');
  const when = (on, time) => on && `${day(on)}${time ? `, ${clock(time)}` : ''}`;

  let unfinished = $derived(proposal.items.filter((i) => !i.actualStatus || (buys(i.actualStatus) && !(i.actualQty && i.actualPrice && i.receipt !== null))).length);
  let rooms = $derived(sum(form.units, (u) => u.rooms));

  const fileName = (file, n) => file.tag || file.name || `Foto ${n + 1}`;
  let regencies = $derived([...new Set(form.units.filter((u) => u.wilayah).map((u) => placeName(wilayah, u.wilayah.split('.').slice(0, 2).join('.'))))]);
  let share = $derived(Number(agreement.ownerShare));

  let source = $derived(sources.find((s) => s.id === form.sourceId)); // jalurnya lengkap, misalnya Online, WhatsApp, Felly

  // Isi ringkasan per tahap: [nama, isi]. Isi berupa teks atau daftar, satu baris per isi. Dokumen berisi { id, label }.
  let summary = $derived([
    [
      ['Sumber', source ? [source.mode === 'online' ? 'Online' : 'Offline', source.channel, source.label].filter(Boolean).join(', ') : form.source],
      ['Nama pemilik', form.ownerName],
      ['Nomor HP pemilik', form.ownerPhone],
      ['Email pemilik', form.ownerEmail],
      ['Nama pengelola', form.managerSame ? form.ownerName : form.managerName],
      ['Nomor HP pengelola', form.managerSame ? form.ownerPhone : form.managerPhone],
      ['Email pengelola', form.managerSame ? form.ownerEmail : form.managerEmail],
      ['Lokasi', regencies],
      ['Jenis', form.units.length > 1 ? form.units.map((u) => `${u.name}: ${u.kind || '-'}`) : form.units[0]?.kind],
      ['Property', `${form.units.length} property, ${form.units.every((u) => u.rooms) ? `${rooms} kamar` : 'jumlah kamar belum diisi'}`],
    ],
    [
      ['Tanggal negosiasi', visit.heldOn && day(visit.heldOn)],
      ['Peserta', visit.people],
      ['Bukti visit', `${visit.rooms.length} ruangan, ${sum(visit.rooms, (r) => r.photos.length)} foto`],
      ['Biaya visit', rupiah.format(sum(visit.costs, (c) => c.amount))],
    ],
    [
      ['Total estimasi', rupiah.format(sum(proposal.items, (i) => (i.extra ? 0 : (i.qty ?? 0) * (i.price ?? 0))))],
      ['Total aktual', rupiah.format(sum(proposal.items, (i) => (buys(i.actualStatus) ? (i.actualQty ?? 0) * (i.actualPrice ?? 0) : 0)))],
      ['Dana masuk dari owner', rupiah.format(sum(proposal.transfers, (t) => t.amount))],
      ['Aktual belum lengkap', unfinished ? `${unfinished} dari ${proposal.items.length} barang` : 'Tidak ada'],
    ],
    [
      ['PKS manajemen', agreement.management.map((f, n) => ({ id: f.id, label: fileName(f, n) }))],
      ['PKS pemilik', agreement.owner.map((f, n) => ({ id: f.id, label: fileName(f, n) }))],
      ['Ditandatangani', when(agreement.signedOn, agreement.signedTime)],
      ['Masa berlaku', agreement.validFrom && `${day(agreement.validFrom)} sampai ${day(agreement.validUntil)}`],
    ],
    [],
  ]);

  let lastReady = $derived(villa.tasks.filter((t) => t.readyOn).map((t) => `${t.readyOn} ${t.readyTime}`).sort().at(-1)?.split(' '));
  // Kejadian sebenarnya di tiap tahap, dari tanggal yang diisi staf.
  let events = $derived([
    ['Permintaan masuk', form.requestedOn && day(form.requestedOn)],
    ['Negosiasi', visit.heldOn && day(visit.heldOn)],
    ['Estimasi disimpan', proposal.lockedAt && day(proposal.lockedAt)],
    ['PKS ditandatangani', when(agreement.signedOn, agreement.signedTime)],
    ['Semua kegiatan siap', lastReady && when(...lastReady)],
    ['Mulai operasional', villa.operationalOn && day(villa.operationalOn)],
  ]);
  // Tanggal selesai yang diisi manual: lama pengerjaan di aplikasi tidak lagi berarti.
  const manual = (record) => record.finishedOn !== new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Jakarta' }).format(new Date(record.finishedAt));
  function duration(record) {
    const minutes = Math.round((new Date(record.finishedAt) - new Date(record.startedAt)) / 60000);
    if (minutes < 1) return 'kurang dari 1 menit';
    if (minutes < 60) return `${minutes} menit`;
    if (minutes < 1440) return `${Math.round(minutes / 60)} jam`;
    return `${Math.round(minutes / 1440)} hari`;
  }
  let timeline = $derived(STAGES.map((stage, i) => {
    const record = villa.stages.findLast((s) => s.stage === i + 1);
    return { label: stage.label, event: events[i][0], date: events[i][1], record, done: i < 5 || !!villa.operationalOn };
  }));

  async function save() {
    if (saving || !changed) return;
    saving = true;
    failure = message = '';
    const { status, data } = await api('PUT', `/api/villa/${id}/operational`, { operationalOn: on, version: villa.version });
    saving = false;
    if (status === 200) {
      stale = false;
      message = 'Tersimpan.';
      onSaved(data, '');
    } else if (status === 422) {
      failure = `Belum tersimpan. ${data.fields.operationalOn}`;
    } else if (status === 409) {
      stale = true;
      failure = 'Belum tersimpan. Data ini sudah diubah dari tempat lain.';
    } else {
      failure = `Belum tersimpan. ${problem(status)}`;
    }
  }
</script>

<section class="panel">
  <h2>{STAGES[5].label}</h2>
  <p class="hint">{villa.operationalOn ? 'Pendaftaran selesai. Property ini siap dipakai di fitur utama.' : 'Isi tanggal mulai operasional untuk menyelesaikan pendaftaran.'}</p>

  <form class="start" novalidate onsubmit={(e) => { e.preventDefault(); save(); }}>
    {#if villa.operationalOn}<p class="live">{operationalStatus(villa.operationalOn)}</p>{/if}
    <div class="line">
      <label class="field">
        <span>Tanggal mulai operasional</span>
        <input type="date" bind:value={on} aria-invalid={failure && !stale ? 'true' : undefined} />
      </label>
      <button class={villa.operationalOn ? 'secondary' : 'primary'} disabled={saving || !on || !changed}>{villa.operationalOn ? 'Ubah tanggal' : 'Mulai Operasional'}</button>
    </div>
    {#if outside}<p class="note">Tanggal ini di luar masa berlaku semua PKS. Ini hanya pengingat, tetap bisa disimpan.</p>{/if}
    {#if failure}<p class="wrong" role="alert">{failure} {#if stale}<button type="button" class="link" onclick={onReload}>Muat data terbaru</button>{/if}</p>
    {:else if message && !changed}<p class="ok" role="status">{message}</p>{/if}
  </form>

  {#if absent.length}
    <div class="offer waiting">
      <p>Data lama yang masih belum ada. Ini hanya pengingat, bisa dilengkapi kapan saja.</p>
      <ul>
        {#each absent as g (g.key)}<li>{g.label} <button type="button" class="link" aria-label="Lengkapi {g.label}" onclick={() => onOpen(g.stage)}>Lengkapi di tahap {g.stage}</button></li>{/each}
      </ul>
    </div>
  {/if}

  <h3>Riwayat PKS</h3>
  {#if notice}<p class="offer due">{notice}. Perpanjang kalau kerja samanya lanjut.</p>{/if}
  {#if renewalMessage}<p class="ok saved" role="status">{renewalMessage}</p>{/if}
  <div class="history">
    {#each agreements as a, n (a.id)}
      {#if n && a.validFrom > nextDay(agreements[n - 1].validUntil)}
        <p class="gap">Ada jeda tanpa PKS, {day(nextDay(agreements[n - 1].validUntil))} sampai {day(new Date(Date.parse(a.validFrom) - 86400000))}.</p>
      {/if}
      <div class="pks">
        <div><strong>PKS {n + 1}</strong><small>{a.id ? 'Perpanjangan' : 'Tahap 4'}</small></div>
        <div>{day(a.validFrom)} sampai {day(a.validUntil)}<small>Owner {percent(Number(a.ownerShare))}%, manajemen {percent(Math.round((100 - Number(a.ownerShare)) * 100) / 100)}%</small></div>
        <div>
          {#each [...a.management.map((f, i) => [f, i, 'manajemen']), ...a.owner.map((f, i) => [f, i, 'pemilik'])] as [f, i, who] (f.id)}<a class="file" href="/api/foto/{f.id}" target="_blank" rel="noopener">{fileName(f, i)} <small>({who})</small></a>{/each}
          {#each ABSENT.filter((g) => a.absent.includes(g.key)) as g (g.key)}<small class="lack">{g.label} belum ada</small>{/each}
        </div>
        <span class={['state', standing(a) === 'Berlaku' && 'on']}>{standing(a)}</span>
        <button type="button" class="link" disabled={!!renewing} aria-label="Ubah PKS {n + 1}" onclick={() => (a.id ? renew(a) : onOpen(4))}>Ubah</button>
      </div>
    {/each}
  </div>
  {#if renewing}
    <AgreementForm {id} {villa} renewal={renewing} bind:dirty={renewalDirty} {onSaved} {onReload}
      onClose={(done) => { renewing = null; if (done) renewalMessage = 'PKS tersimpan.'; }} />
  {:else}
    <button type="button" class="small" onclick={() => renew()}>Perpanjang PKS</button>
  {/if}

  <h3>Ringkasan</h3>
  <div class="cards">
    {#each summary as rows, i (i)}
      <div class="card">
        <div class="head"><h4>{STAGES[i].label}</h4><button type="button" class="link" aria-label="Buka {STAGES[i].label}" onclick={() => onOpen(i + 1)}>Buka</button></div>
        <dl>
          {#each rows as [name, value] (name)}
            <div><dt>{name}</dt><dd>
              {#each [value].flat() as line, n (n)}
                {#if line?.id}<a class="file" href="/api/foto/{line.id}" target="_blank" rel="noopener">{line.label}</a>{:else}<span>{line || '-'}</span>{/if}
              {:else}-{/each}
            </dd></div>
          {/each}
        </dl>
        {#if i === 3 && agreement.ownerShare}
          <p class="label">Bagi hasil</p>
          <div class="share">
            <svg viewBox="0 0 32 32" width="84" height="84" aria-hidden="true">
              <circle cx="16" cy="16" r="16" class="management" />
              <circle cx="16" cy="16" r="8" class="owner" pathLength="100" stroke-dasharray="{share} 100" transform="rotate(-90 16 16)" />
            </svg>
            <ul>
              <li class="owner">Owner <strong>{percent(share)}%</strong></li>
              <li class="management">Manajemen <strong>{percent(Math.round((100 - share) * 100) / 100)}%</strong></li>
            </ul>
          </div>
        {:else if i === 4}
          <ul class="tasks">
            {#each villa.tasks as t, n (n)}
              <li>
                <div><strong>{t.name || 'Belum ada nama'}</strong><small>{when(t.readyOn, t.readyTime) || 'Belum ada tanggal'}{t.person ? ` · ${t.person}` : ''}</small></div>
                <span class={{ ready: t.ready }}>{t.ready ? 'Sudah siap' : 'Belum siap'}</span>
              </li>
            {/each}
          </ul>
        {/if}
      </div>
    {/each}
  </div>

  <h3>Linimasa</h3>
  <ol>
    {#each timeline as t (t.label)}
      <li class={{ done: t.done }}>
        <p class="when">{t.date || 'Belum ada tanggal'}</p>
        <div>
          <strong>{t.event}</strong>
          <small>{t.label}{#if t.record?.finishedAt}{' '}{#if !t.record.finishedOn}dicatat di aplikasi {minute(t.record.finishedAt)} oleh {t.record.finishedBy}, tanggal selesainya belum diisi{:else if manual(t.record)}selesai {day(t.record.finishedOn)}, dicatat di aplikasi {minute(t.record.finishedAt)} oleh {t.record.finishedBy}{:else}selesai di aplikasi {minute(t.record.finishedAt)} oleh {t.record.finishedBy}, {duration(t.record)}{/if}{:else if t.record}{' '}dibuka di aplikasi {minute(t.record.startedAt)}{/if}</small>
        </div>
      </li>
    {/each}
  </ol>
</section>

<style>
  .start { margin-top: 20px; padding: 18px; background: #221e12; border: 1px solid #6b5a2b; border-radius: 10px; }
  .live { margin-bottom: 14px; font-size: 18px; font-weight: 600; color: #ebcd88; }
  .line { display: flex; flex-wrap: wrap; align-items: end; gap: 12px; }
  .line .field { flex: 0 1 280px; }
  .start > :is(.note, .wrong, .ok) { margin-top: 12px; font-size: 14px; }

  h3 { margin: 28px 0 14px; padding-top: 20px; font-size: 15px; font-weight: 600; color: #ebcd88; border-top: 1px solid #2f2c1e; }
  .waiting { margin-top: 20px; }
  .waiting li { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 14px; }
  .waiting .link { min-height: 32px; }
  .due, .saved { margin: 0 0 14px; font-size: 14px; }
  .history { margin-bottom: 14px; border: 1px solid #2f2c1e; border-radius: 10px; }
  .pks { display: grid; grid-template-columns: 110px minmax(0, 1.2fr) minmax(0, 1fr) auto auto; align-items: center; gap: 8px 18px; padding: 13px 16px; font-size: 14px; overflow-wrap: anywhere; }
  .pks ~ .pks, .gap { border-top: 1px solid #2f2c1e; }
  .pks small { display: block; margin-top: 2px; font-size: 13px; color: #aaa599; }
  .pks .file small { display: inline; }
  .pks .lack, .gap { color: #ffb499; }
  .pks .link:disabled { color: #8f8a7d; cursor: not-allowed; }
  .gap { padding: 10px 16px; font-size: 14px; }
  .state { padding: 4px 10px; font-size: 13px; font-weight: 600; color: #bdb8ab; border: 1px solid #4a4736; border-radius: 6px; }
  .state.on { color: #ebcd88; background: #2c2614; border-color: #6b5a2b; }
  .cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 340px), 1fr)); gap: 14px; }
  .card { padding: 16px; background: rgb(255 255 255 / 0.02); border: 1px solid #2f2c1e; border-radius: 10px; }
  .head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 8px; }
  .head .link { min-height: 32px; }
  h4 { margin: 0; font-size: 15px; font-weight: 600; }
  dl { margin: 0; font-size: 14px; }
  dl div { display: grid; grid-template-columns: 130px minmax(0, 1fr); gap: 12px; padding: 7px 0; }
  dt { color: #aaa599; }
  dd { margin: 0; overflow-wrap: anywhere; }
  dd span { display: block; }
  dd span + span { margin-top: 4px; }
  .file { display: block; color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }
  .file + .file { margin-top: 4px; }

  .label { margin: 7px 0 10px; font-size: 14px; color: #aaa599; }
  .share { display: flex; align-items: center; gap: 20px; }
  .share svg { flex: none; }
  circle.management { fill: #6f948b; }
  circle.owner { fill: none; stroke: #d8ae52; stroke-width: 16; }
  ul { margin: 0; padding: 0; list-style: none; font-size: 14px; }
  .share li { display: flex; align-items: center; gap: 9px; padding: 4px 0; }
  .share li::before { content: ''; width: 11px; height: 11px; border-radius: 3px; background: #d8ae52; }
  .share li.management::before { background: #6f948b; }
  .tasks li { display: flex; align-items: center; justify-content: space-between; gap: 14px; padding: 10px 0; }
  .tasks li + li { border-top: 1px solid #2f2c1e; }
  .tasks div { min-width: 0; overflow-wrap: anywhere; }
  .tasks strong { display: block; font-weight: 600; }
  .tasks small { display: block; margin-top: 2px; font-size: 13px; color: #aaa599; }
  .tasks span { flex: none; padding: 4px 10px; font-size: 13px; font-weight: 600; color: #bdb8ab; border: 1px solid #4a4736; border-radius: 6px; }
  .tasks span.ready { color: #ebcd88; background: #2c2614; border-color: #6b5a2b; }

  ol { margin: 0; padding: 0; list-style: none; }
  ol li { position: relative; display: grid; grid-template-columns: 160px minmax(0, 1fr); gap: 4px 20px; padding: 0 0 22px 28px; }
  ol li::before { content: ''; position: absolute; top: 5px; left: 0; width: 11px; height: 11px; background: #15191a; border: 2px solid #766b4c; border-radius: 50%; box-sizing: border-box; }
  ol li.done::before { background: #d8ae52; border-color: #d8ae52; }
  ol li:not(:last-child)::after { content: ''; position: absolute; top: 20px; bottom: -1px; left: 5px; width: 1px; background: #766b4c; }
  ol li:last-child { padding-bottom: 0; }
  .when { font-size: 14px; color: #d4cfc3; }
  ol li strong { display: block; font-size: 15px; font-weight: 600; }
  ol li small { display: block; margin-top: 3px; font-size: 13px; line-height: 1.45; color: #aaa599; }
  @media (max-width: 760px) {
    ol li { grid-template-columns: 1fr; }
    .pks { grid-template-columns: 1fr auto; }
    .pks > :nth-child(2), .pks > :nth-child(3) { grid-column: 1 / -1; }
    .pks > :nth-child(2) { order: 1; }
    .pks > :nth-child(3) { order: 2; }
    .pks > .link { order: 3; justify-self: start; }
    dl div { grid-template-columns: 112px minmax(0, 1fr); }
    .line :is(.field, button) { flex: 1 1 100%; }
  }
</style>
