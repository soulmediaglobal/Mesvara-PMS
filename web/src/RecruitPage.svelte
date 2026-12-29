<!-- Satu calon karyawan: status bar 6 tahap dan isian tahap yang sedang dibuka. -->
<script>
  import { untrack } from 'svelte';
  import './form.css';
  import PhotoPicker from './PhotoPicker.svelte';
  import PickOrType from './PickOrType.svelte';
  import StatusBar from './StatusBar.svelte';
  import { edits, reads } from './access.svelte.js';
  import { APPLY_SOURCES, EMPLOYEE_STATUSES, OUTCOMES, RECRUIT_STAGES, addMonths, api, candidateLack, day, explain, minute, ownerNotes, page, problem, readNumber, recruitSkip, thousands, today } from './shared.js';

  let { id, positions, employees, open, go } = $props();

  const BLANK = {
    name: '', phone: '', email: '', positionId: null, status: '', source: '', appliedOn: today(), notes: '',
    interviewOn: '', interviewTime: '', interviewer: '', interviewNotes: '', interviewResult: '',
    pay: null, payPer: '', startOn: '', answer: '',
    bank: '', accountNumber: '', accountHolder: '', contractFrom: '', contractUntil: '', probationUntil: '', cv: [], ktp: [], contract: [], tasks: [],
  };
  let c = $state.raw(null); // dari server
  let form = $state(null);
  let before = $state('');
  let banks = $state.raw([]);
  let names = $state({}); // nama asli PDF
  let selected = $state(1);
  let error = $state('');
  let failure = $state('');
  let message = $state('');
  let stale = $state(false);
  let errors = $state.raw({});
  let saving = $state(false);
  let busy = $state({ cv: false, ktp: false, contract: false });
  let stopping = $state(null); // { outcome, reason } saat form "Hentikan proses" terbuka
  let task = $state('');

  let changed = $derived(!!form && JSON.stringify(form) !== before);
  let stage = $derived(c?.stage ?? 1);
  let hired = $derived(stage === 6);
  let may = $derived(edits('rekrutmen'));
  let locked = $derived(!may || !!c?.outcome || (hired && selected < 5)); // tahap 1 sampai 4 jadi catatan setelah aktif
  let missing = $derived(form ? candidateLack(form, stage) : []);
  let skip = $derived(recruitSkip(form?.status));
  let following = $derived(stage === 1 && skip.length ? 3 : stage === 4 && skip.length ? 6 : stage + 1);
  let uploading = $derived(Object.values(busy).some(Boolean));

  $effect(() => {
    page.unsaved = changed;
    return () => (page.unsaved = false);
  });
  function show(data) {
    c = data.candidate;
    banks = data.banks;
    names = { ...c.fileNames };
    form = Object.fromEntries(Object.keys(BLANK).map((k) => [k, structuredClone(c[k])]));
    before = JSON.stringify(form);
    errors = {};
    failure = '';
    stale = false;
    stopping = null;
  }
  async function load() {
    error = message = '';
    const { status, data } = await api('GET', `/api/kandidat/${id}`);
    if (status === 200) {
      show(data);
      selected = c.stage;
    } else error = status === 404 ? 'Calon karyawan ini tidak ditemukan.' : problem(status);
  }
  $effect(() => {
    id;
    untrack(() => {
      if (id === String(c?.id)) return; // baru saja disimpan, hanya alamatnya yang berubah
      c = null;
      selected = 1;
      error = failure = message = '';
      if (id !== 'baru') {
        form = null;
        load();
        return;
      }
      form = structuredClone(BLANK);
      before = JSON.stringify(form);
    });
  });

  async function send(method, path, body, done) {
    if (saving) return;
    saving = true;
    failure = message = '';
    const { status, data } = await api(method, path, body);
    saving = false;
    if (status !== 200) {
      ({ failure, stale, errors } = explain(status, data));
      return;
    }
    show(data);
    message = done;
    return true;
  }
  async function save(advance) {
    const fresh = !c;
    if (!(await send(fresh ? 'POST' : 'PUT', `/api/kandidat${fresh ? '' : `/${c.id}`}`, { candidate: { ...form, version: c?.version ?? 0 }, advance }, 'Tersimpan.'))) return;
    if (advance) {
      selected = c.stage;
      scrollTo(0, 0);
    }
    if (fresh) {
      page.unsaved = false;
      go(`/karyawan/rekrutmen/${c.id}`, true);
    }
  }
  const setOutcome = (outcome, outcomeReason, done) => send('PUT', `/api/kandidat/${c.id}/hasil`, { outcome, outcomeReason, version: c.version }, done);
  function stop() {
    if (changed && !confirm('Isian yang belum disimpan akan hilang. Lanjut?')) return;
    setOutcome(stopping.outcome, stopping.reason, '');
  }
  function addTask() {
    const name = task.trim();
    if (name) form.tasks.push({ name, done: false });
    task = '';
  }
  const bad = (key) => (errors[key] ? 'true' : undefined);
</script>

{#snippet wrong(key)}{#if errors[key]}<small class="wrong">{errors[key]}</small>{/if}{/snippet}
{#snippet field(key, label, type = 'text', optional = true, extra = {})}
  <label class="field"><span>{label}{#if optional}<em>&nbsp;(opsional)</em>{/if}</span><input {type} bind:value={form[key]} disabled={locked} autocomplete="off" maxlength={type === 'text' ? 80 : undefined} aria-invalid={bad(key)} {...extra} />{@render wrong(key)}</label>
{/snippet}
{#snippet select(key, label, choices, empty, optional = false)}
  <label class="field"><span>{label}{#if optional}<em>&nbsp;(opsional)</em>{/if}</span><select bind:value={form[key]} disabled={locked} aria-invalid={bad(key)}><option value={key === 'positionId' ? null : ''}>{empty}</option>{#each choices as [value, text] (value)}<option {value}>{text}</option>{/each}</select>{@render wrong(key)}</label>
{/snippet}
{#snippet area(key, label, placeholder)}
  <label class="field wide"><span>{label}<em>&nbsp;(opsional)</em></span><textarea bind:value={form[key]} disabled={locked} maxlength="4000" {placeholder} aria-invalid={bad(key)}></textarea>{@render wrong(key)}</label>
{/snippet}
{#snippet files(key, label, max, optional = false)}
  <div class="field wide"><span>{label}{#if optional}<em>&nbsp;(opsional)</em>{/if}</span>
    {#if !reads('rekrutmen')}
      <p class="links">Hanya Admin yang bisa membuka file ini.</p>
    {:else if locked}
      <p class="links">{#each form[key] as f, n (f)}<a href="/api/berkas/{f}" target="_blank" rel="noopener">{names[f] ?? `${label} ${n + 1}`}</a>{:else}Belum ada file{/each}</p>
    {:else}
      <PhotoPicker to="/api/berkas" from="/api/berkas" pdf photos={form[key]} {max} {label} text="Unggah PDF atau foto" {names} bind:busy={busy[key]} onNamed={(f, name) => (names[f] = name)} onChange={(list) => (form[key] = list)} />
    {/if}
    {@render wrong(key)}</div>
{/snippet}
{#snippet pick(key, label, choices, empty, otherLabel, notes = {})}
  {#if locked}{@render field(key, label)}{:else}<PickOrType {label} {notes} optional {choices} value={form[key]} {empty} {otherLabel} max={80} error={errors[key]} onChange={(v) => (form[key] = v)} />{/if}
{/snippet}

{#if error}
  <p class="notice" role="alert">{error} <button type="button" onclick={load}>Coba lagi</button></p>
{:else if form}
  <div class="top">
    <div><h1>{c ? c.name : 'Calon karyawan baru'}</h1>{#if c}<p class="sub">{c.position || 'Posisi belum dipilih'}{c.status ? `, ${c.status}` : ''}</p>{/if}</div>
    {#if may && c && !hired && !c.outcome && !stopping}<button type="button" class="edge" onclick={() => (stopping = { outcome: '', reason: '' })}>Hentikan proses</button>{/if}
  </div>

  {#if c?.outcome}
    <div class="notice ended"><p><b>{c.outcome}</b>{c.outcomeReason ? `: ${c.outcomeReason}` : ''}</p>
      {#if may}<button type="button" disabled={saving} onclick={() => setOutcome('', '', 'Proses dilanjutkan.')}>Lanjutkan lagi prosesnya</button>{/if}</div>
  {/if}
  {#if stopping}
    <form class="vf box" novalidate onsubmit={(e) => { e.preventDefault(); stop(); }}>
      <h2>Hentikan proses {c.name}?</h2>
      <p class="hint">Datanya tetap tersimpan, dan prosesnya bisa dilanjutkan lagi kapan saja.</p>
      <div class="grid pair gap">
        <label class="field"><span>Hasil</span><select bind:value={stopping.outcome}><option value="" disabled>Pilih hasil</option>{#each OUTCOMES as o (o)}<option>{o}</option>{/each}</select></label>
        <label class="field"><span>Alasan<em>&nbsp;(opsional)</em></span><input bind:value={stopping.reason} maxlength="500" autocomplete="off" /></label>
      </div>
      <div class="actions"><button type="button" class="secondary" onclick={() => (stopping = null)}>Batal</button><button class="primary" disabled={saving || !stopping.outcome}>Hentikan proses</button></div>
    </form>
  {/if}

  <StatusBar title="Tahap rekrutmen" stages={RECRUIT_STAGES} current={stage} history={c?.history} {skip} {selected} onSelect={stage > 1 ? (n) => (selected = n) : undefined} />

  <div class="vf"><form class="panel" novalidate onsubmit={(e) => { e.preventDefault(); save(false); }}>
    <h2>{RECRUIT_STAGES[selected - 1].label}</h2>
    {#if hired && selected === 4}<p class="hint">Sudah jadi karyawan, jadi dokumen, kontrak, dan rekeningnya sekarang ada di <a class="link" href="/karyawan/{c.employeeId}/dokumen" onclick={(e) => open(e, `/karyawan/${c.employeeId}/dokumen`)}>halaman karyawan</a>.</p>
    {:else if hired && selected < 4}<p class="hint">Sudah jadi karyawan, jadi bagian ini tinggal catatan. Data terbarunya diubah di halaman karyawan.</p>{/if}
    <div class="grid three gap">
      {#if skip.includes(selected) && !c?.history.some((h) => h.stage === selected) && stage !== selected}
        <p class="hint wide">Tahap ini tidak perlu untuk {form.status}.</p>
      {:else if selected === 1}
        {@render field('name', 'Nama', 'text', false)}
        {@render field('phone', 'Nomor HP', 'tel', false, { placeholder: '0812 3456 7890', maxlength: 30 })}
        {@render field('email', 'Email', 'email', true, { maxlength: 200 })}
        {@render select('positionId', 'Posisi yang dilamar', positions.map((p) => [p.id, p.name]), 'Pilih posisi')}
        {@render select('status', 'Status kerja', EMPLOYEE_STATUSES.map((s) => [s.key, `${s.key} (${s.about})`]), 'Pilih status kerja')}
        {@render pick('source', 'Sumber lamaran', APPLY_SOURCES, 'Pilih sumber', 'Nama sumber')}
        {@render field('appliedOn', 'Tanggal melamar', 'date')}
        {#if !hired}{@render files('cv', 'CV', 5, true)}{/if}
        {@render area('notes', 'Catatan', '')}
        {#if skip.length}<p class="hint wide">{form.status} cukup lewat Lamaran Masuk, Penawaran, lalu Dokumen dan Kontrak.</p>{/if}
      {:else if selected === 2}
        {@render field('interviewOn', 'Tanggal interview', 'date', false)}
        {@render field('interviewTime', 'Jam', 'time')}
        {@render pick('interviewer', 'Pewawancara', employees.filter((e) => e.active && !e.super).map((e) => e.name), 'Pilih pewawancara', 'Nama pewawancara', ownerNotes(employees.filter((e) => e.owner).map((e) => e.name)))}
        {@render select('interviewResult', 'Hasil', [['Lolos', 'Lolos'], ['Tidak lolos', 'Tidak lolos']], 'Belum ada hasil')}
        {@render area('interviewNotes', 'Catatan interview', 'Misalnya pengalaman, sikap, dan kapan bisa mulai')}
        {#if form.interviewResult === 'Tidak lolos' && !locked}<p class="hint wide">Kalau tidak dilanjutkan, tekan "Hentikan proses" di atas.</p>{/if}
      {:else if selected === 3}
        <label class="field"><span>Gaji atau tarif (Rp)</span><input value={form.pay === null ? '' : thousands.format(form.pay)} disabled={locked} inputmode="numeric" autocomplete="off" aria-invalid={bad('pay')} oninput={(e) => (form.pay = readNumber(e.currentTarget))} />{@render wrong('pay')}</label>
        {@render select('payPer', 'Dibayar per', [['bulan', 'Bulan'], ['hari', 'Hari'], ['kunjungan', 'Kunjungan']], 'Pilih satuan')}
        {@render field('startOn', 'Mulai kerja', 'date', false)}
        {@render select('answer', 'Jawaban kandidat', [['Setuju', 'Setuju'], ['Menolak', 'Menolak']], 'Belum menjawab')}
        {#if form.answer === 'Menolak' && !locked}<p class="hint wide">Kalau tidak dilanjutkan, tekan "Hentikan proses" di atas.</p>{/if}
      {:else if selected === 4 && hired}
      {:else if selected === 4}
        {@render files('ktp', 'KTP', 2)}
        {@render files('contract', 'Kontrak bertanda tangan', 10)}
        {@render field('contractFrom', 'Kontrak mulai', 'date', form.status !== 'Kontrak')}
        {#if form.status === 'Kontrak'}{@render field('contractUntil', 'Kontrak berakhir', 'date', false)}{/if}
        {#if form.status === 'Tetap'}{@render field('probationUntil', 'Masa percobaan sampai', 'date')}{/if}
        {#if form.status === 'Kontrak' && form.contractFrom && form.contractUntil > addMonths(form.contractFrom, 24)}<p class="hint wide warn">Kontrak pertama lebih dari 2 tahun. Batas di UU 27/2026 adalah 2 tahun, lalu bisa diperpanjang.</p>{/if}
        {#if form.status === 'Tetap' && form.probationUntil > addMonths(form.contractFrom || form.startOn || today(), 3)}<p class="hint wide warn">Masa percobaan lebih dari 3 bulan. Batas di UU 27/2026 adalah 3 bulan.</p>{/if}
        <h3 class="wide">Rekening untuk pembayaran</h3>
        {@render select('bank', 'Bank', banks.map((b) => [b, b]), 'Pilih bank', true)}
        {@render field('accountNumber', 'Nomor rekening', 'text', true, { inputmode: 'numeric', maxlength: 30 })}
        {@render field('accountHolder', 'Nama pemilik rekening')}
      {:else if selected === 5}
        <div class="wide tasks">
          {#each form.tasks as t, n (n)}
            <div class="task"><label><input type="checkbox" bind:checked={t.done} disabled={locked} /><span class={t.done ? 'soft' : ''}>{t.name}</span></label>
              {#if !locked}<button type="button" class="link" aria-label="Hapus {t.name}" onclick={() => form.tasks.splice(n, 1)}>Hapus</button>{/if}</div>
          {:else}<p class="soft">Belum ada kegiatan.</p>{/each}
        </div>
        {#if !locked}<div class="add wide"><label class="field"><span>Tambah kegiatan</span><input bind:value={task} maxlength="120" autocomplete="off" placeholder="Misalnya Kenalan dengan tim" onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); addTask(); } }} /></label><button type="button" class="secondary" onclick={addTask}>Tambah</button></div>{/if}
      {:else}
        <p class="wide">{c.name} sudah masuk daftar karyawan{c.startOn ? `, mulai kerja ${day(c.startOn)}` : ''}. Penugasan ke property diatur di tab Tim Pengelola tiap property.</p>
        {#if c.employeeId}<p class="wide"><a class="edge" href="/karyawan/{c.employeeId}" onclick={(e) => open(e, `/karyawan/${c.employeeId}`)}>Buka halaman karyawan</a></p>{/if}
      {/if}
    </div>

    {#if selected < 6 && !(hired && selected === 4)}
      <div class="actions">
        <div class="note">
          {#if failure}<p class="wrong" role="alert">{failure} {#if stale}<button type="button" class="link" onclick={load}>Muat data terbaru</button>{/if}</p>
          {:else if message && !changed}<p class="ok" role="status">{message}</p>
          {:else if c && !changed}<p>Terakhir disimpan {minute(c.updatedAt)}.</p>{/if}
          {#if uploading}<p>Tunggu sampai file selesai diunggah.</p>{/if}
          {#if selected === stage && !locked && missing.length}<p id="kurang">Sebelum lanjut, lengkapi: {missing.join(', ')}.</p>{/if}
        </div>
        {#if !locked}
          <button class="secondary" disabled={saving || uploading || !changed || !form.name.trim()}>Simpan</button>
          {#if selected === stage}<button type="button" class="primary" disabled={saving || uploading || missing.length > 0} aria-describedby={missing.length ? 'kurang' : undefined} onclick={() => save(true)}>{following === 6 ? 'Jadikan karyawan' : `Lanjut ke ${RECRUIT_STAGES[following - 1].label}`}</button>{/if}
        {/if}
      </div>
    {/if}
  </form></div>
{/if}

<style>
  h1 { font-size: 28px; }
  h3 { font-size: 17px; }
  .sub { margin-top: 6px; font-size: 15px; color: #ebcd88; }
  .ended { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 8px 20px; margin-bottom: 16px; }
  .gap { margin-top: 16px; }
  .wide { grid-column: 1 / -1; }
  .links { display: flex; flex-wrap: wrap; gap: 6px 18px; font-size: 14px; color: #9d9a91; }
  .links a { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; overflow-wrap: anywhere; }
  .hint.warn { color: #ffb499; }
  .field textarea:disabled { color: #9d9a91; background: #202423; border-color: transparent; }
  .task { display: flex; align-items: center; justify-content: space-between; gap: 16px; min-height: 46px; border-bottom: 1px solid #2b3231; }
  .task label { display: flex; align-items: center; gap: 12px; min-width: 0; font-size: 15px; cursor: pointer; overflow-wrap: anywhere; }
  .task input { flex: none; width: 18px; height: 18px; margin: 0; accent-color: #d8ae52; }
  .add { display: flex; align-items: end; gap: 10px; max-width: 460px; }
  .add .field { flex: 1; }
</style>
