<!-- Menu Log Aktivitas, hanya untuk r00t. Ringkasan di atas, lalu semua aktivitas dengan isi sebelum dan sesudahnya. -->
<script>
  import './config.css';
  import { api, problem, thousands } from './shared.js';

  const CLEAR = { tag: '', user: '', menu: '', status: '', penting: '', dari: '', sampai: '', cari: '' };
  let filter = $state({ ...CLEAR });
  let pageNow = $state(1);
  let data = $state.raw(null); // { entries, total, page, pages, summary, users, menus, tags }
  let error = $state('');
  let loading = $state(false);
  let opened = $state(null);
  let turn = 0; // jawaban yang datang terlambat diabaikan

  async function load(to = 1) {
    const mine = ++turn;
    loading = true;
    error = '';
    const query = new URLSearchParams(Object.entries({ ...filter, halaman: to }).filter(([, v]) => v));
    const res = await api('GET', `/api/log-aktivitas?${query}`);
    if (mine !== turn) return;
    loading = false;
    if (res.status !== 200) {
      error = res.status === 403 ? 'Halaman ini hanya untuk r00t.' : problem(res.status);
      return;
    }
    data = res.data;
    pageNow = data.page;
    opened = null;
  }
  load();

  let typing;
  function search() {
    clearTimeout(typing);
    typing = setTimeout(load, 350);
  }
  function pick(tag) {
    filter.tag = tag;
    load();
  }
  function reset() {
    filter = { ...CLEAR };
    load();
  }
  let list = $state();
  async function turnTo(to) {
    await load(to);
    list?.scrollIntoView({ block: 'start' });
  }

  // Pilihan tampilan diingat di browser ini saja.
  let view = $state('garis');
  try { if (localStorage.getItem('log-tampilan') === 'tabel') view = 'tabel'; } catch { /* penyimpanan browser dimatikan */ }
  function show(next) {
    view = next;
    try { localStorage.setItem('log-tampilan', next); } catch { /* tidak apa-apa, cukup tidak diingat */ }
  }

  const time = new Intl.DateTimeFormat('id-ID', { timeZone: 'Asia/Jakarta', hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' });
  const clock = new Intl.DateTimeFormat('id-ID', { timeZone: 'Asia/Jakarta', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
  const dayKey = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Jakarta' });
  const dayName = new Intl.DateTimeFormat('id-ID', { timeZone: 'Asia/Jakarta', weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
  const dayShort = new Intl.DateTimeFormat('id-ID', { timeZone: 'Asia/Jakarta', day: 'numeric', month: 'long', year: 'numeric' });

  let days = $derived.by(() => {
    const now = dayKey.format(new Date()), before = dayKey.format(new Date(Date.now() - 86400000));
    const groups = [];
    for (const e of data?.entries ?? []) {
      const at = new Date(e.at), key = dayKey.format(at);
      if (groups.at(-1)?.key !== key) groups.push({ key, label: key === now ? `Hari ini, ${dayShort.format(at)}` : key === before ? `Kemarin, ${dayShort.format(at)}` : dayName.format(at), entries: [] });
      groups.at(-1).entries.push(e);
    }
    return groups;
  });

  // Urutannya penting: Edge dan Chrome sama-sama menyebut Safari.
  function deviceOf(ua) {
    if (!ua) return '';
    const os = /iPad/.test(ua) ? 'iPad' : /iPhone|iPod/.test(ua) ? 'iPhone' : /Android/.test(ua) ? 'Android' : /Windows/.test(ua) ? 'Windows' : /Mac OS X/.test(ua) ? 'Mac' : /Linux/.test(ua) ? 'Linux' : '';
    const browser = /Edg(A|iOS)?\//.test(ua) ? 'Edge' : /SamsungBrowser/.test(ua) ? 'Samsung Internet' : /FxiOS|Firefox/.test(ua) ? 'Firefox' : /CriOS|Chrome/.test(ua) ? 'Chrome' : /Safari/.test(ua) ? 'Safari' : '';
    return [browser, os].filter(Boolean).join(', ') || 'Tidak dikenal';
  }

  /** Satu baris inti: perubahan pertama, lalu jumlah sisanya. */
  function gist(e) {
    if (e.tag !== 'Edit Data') return '';
    // Yang ditambah atau dihapus cukup disebut namanya, yang diubah ditulis isi sebelum dan sesudahnya.
    const all = e.changes.flatMap((c) => (c.action === 'ubah' ? c.fields.map((f) => ({ item: c.item, text: `${f.label}: ${f.from || 'kosong'} → ${f.to || 'kosong'}` })) : [{ item: '', text: `${c.item} ${c.action === 'hapus' ? 'dihapus' : 'ditambah'}` }]));
    const first = all.find((f) => f.item === e.subject) ?? all[0];
    if (!first) return '';
    const text = first.item && first.item !== e.subject ? `${first.item}, ${first.text}` : first.text;
    return `${text.length > 110 ? `${text.slice(0, 110)}…` : text}${all.length > 1 ? `, dan ${all.length - 1} lainnya` : ''}`;
  }
  // Login dan Logout tidak punya tempat lain, dan berhasil atau gagalnya sudah ada di kolom Status.
  const access = (e) => e.tag === 'Login' || e.tag === 'Logout';
  const SUBJECT = { 'Berhasil masuk': 'Masuk ke aplikasi', Keluar: 'Keluar dari aplikasi' };
  const FAILED = { 'Password salah': 'gagal masuk, password salah', 'Akun tidak dikenal': 'gagal masuk, akunnya tidak dikenal' };
  const VERB = { 'Add Data': 'menambah', 'Edit Data': 'mengubah', 'Remove Data': 'menghapus', 'View Password': 'melihat password' };
  /** Kata kerja untuk garis waktu. Kosong untuk catatan lama, yang judulnya sudah berupa kalimat. */
  const verb = (e) => (e.failed ? (FAILED[e.subject] ?? 'gagal masuk, akunnya sedang terkunci') : access(e) ? (SUBJECT[e.subject] ?? e.subject).toLowerCase() : e.changes.length || e.tag === 'View Password' ? VERB[e.tag] : '');
  const ICON = {
    Login: 'M14 4h5v16h-5M4 12h11M11 8l4 4-4 4', Logout: 'M10 4H5v16h5M9 12h11M16 8l4 4-4 4', 'Add Data': 'M12 5v14M5 12h14', 'Edit Data': 'M4 20l1-4.5L16.5 4a2 2 0 0 1 3 3L8.5 19ZM14.5 6l3 3',
    'Remove Data': 'M4 7h16M9 7V4h6v3M6.5 7l1 13h9l1-13M10 11v5.5M14 11v5.5', 'View Password': 'M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12M12 14.7a2.7 2.7 0 1 0 0-5.4 2.7 2.7 0 0 0 0 5.4',
    failed: 'M6 11h12v9H6ZM8.5 11V8a3.5 3.5 0 0 1 7 0v3M10.3 13.8l3.4 3.4M13.7 13.8l-3.4 3.4',
  };
  const ACTION = { tambah: 'Ditambah', ubah: 'Diubah', hapus: 'Dihapus' };
  const KIND = { Login: 'is-in', Logout: 'is-out', 'Add Data': 'is-add', 'Edit Data': 'is-edit', 'Remove Data': 'is-remove', 'View Password': 'is-view' };

  let filtered = $derived(Object.values(filter).some(Boolean));
  let cards = $derived(data && [
    ['Login hari ini', data.summary.today, 'Sejak 00.00 WIB'],
    ['Login 7 hari', data.summary.week, 'Termasuk hari ini'],
    ['Dari desktop', data.summary.desktop, '7 hari terakhir'],
    ['Dari HP', data.summary.mobile, '7 hari terakhir'],
    ['Login gagal', data.summary.failed, '7 hari terakhir', data.summary.failed > 0],
    ['Perubahan data', data.summary.changes, '7 hari terakhir'],
  ]);
</script>

{#snippet icon(name)}<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={ICON[name]} /></svg>{/snippet}
{#snippet tags(e)}<i class="chip {KIND[e.tag]}">{e.tag}</i>{#if e.important}<i class="chip key">Penting</i>{/if}{/snippet}
{#snippet detail(e)}
  <div class="detail">
    {#each e.changes as c, i (i)}
      <section>
        <h3>{c.item} <em class={c.action}>{ACTION[c.action]}</em></h3>
        {#if c.fields.length}
          <dl>
            {#each c.fields as f, j (j)}
              <div><dt>{f.label}</dt><dd>{#if c.action === 'ubah'}<s>{f.from || 'Kosong'}</s><span class="arrow" aria-label="menjadi">→</span><strong>{f.to || 'Kosong'}</strong>{:else}{f.to || f.from}{/if}</dd></div>
            {/each}
          </dl>
        {/if}
      </section>
    {:else}{#if !access(e) && e.tag !== 'View Password'}<p class="soft">Isi perubahannya tidak tersimpan, karena dicatat sebelum menu ini ada atau rinciannya gagal dibaca.</p>{/if}{/each}
    <section>
      <h3>Detail akses</h3>
      <dl>
        <div><dt>Status</dt><dd class={e.failed ? 'no' : 'yes'}>{e.failed ? 'Gagal' : 'Berhasil'}</dd></div>
        <div><dt>Waktu</dt><dd>{dayShort.format(new Date(e.at))}, {time.format(new Date(e.at))} WIB</dd></div>
        <div><dt>Perangkat</dt><dd>{deviceOf(e.userAgent) || 'Tidak tercatat'}{#if e.userAgent}<small>{e.userAgent}</small>{/if}</dd></div>
        <div><dt>IP</dt><dd>{e.ip || 'Tidak tercatat'}</dd></div>
      </dl>
    </section>
  </div>
{/snippet}

<div class="cfg">
  <div class="top"><h1>Log Aktivitas</h1><button type="button" class="edge" disabled={loading} onclick={() => load(pageNow)}>{loading ? 'Memuat' : 'Muat ulang'}</button></div>

  {#if error}<p class="notice error" role="alert">{error} <button type="button" onclick={() => load(pageNow)}>Coba lagi</button></p>{/if}
  {#if data}
    <dl class="cards">
      {#each cards as [label, value, note, bad] (label)}
        <div><dt>{label}</dt><dd class={bad ? 'bad' : ''}>{thousands.format(value)}</dd><dd class="soft">{note}</dd></div>
      {/each}
    </dl>

    <div class="pick" role="group" aria-label="Aktivitas">
      {#each ['', ...data.tags] as tag (tag)}<button type="button" class={filter.tag === tag ? 'on' : ''} aria-pressed={filter.tag === tag} onclick={() => pick(tag)}>{tag || 'Semua'}</button>{/each}
    </div>
    <div class="tools">
      <label class="wide"><span>Cari</span><input type="search" bind:value={filter.cari} oninput={search} maxlength="100" placeholder="Nama, nominal, property, atau IP" autocomplete="off" /></label>
      <label><span>User</span><select bind:value={filter.user} onchange={() => load()}><option value="">Semua user</option>{#each data.users as u (u)}<option value={u}>{u}</option>{/each}</select></label>
      <label><span>Menu</span><select bind:value={filter.menu} onchange={() => load()}><option value="">Semua menu</option>{#each data.menus as m (m)}<option value={m}>{m}</option>{/each}</select></label>
      <label><span>Status</span><select bind:value={filter.status} onchange={() => load()}><option value="">Semua status</option><option value="berhasil">Berhasil</option><option value="gagal">Gagal</option></select></label>
      <label><span>Penting</span><select bind:value={filter.penting} onchange={() => load()}><option value="">Semua</option><option value="ya">Hanya yang penting</option></select></label>
      <label><span>Dari tanggal</span><input type="date" bind:value={filter.dari} max={filter.sampai || undefined} onchange={() => load()} /></label>
      <label><span>Sampai tanggal</span><input type="date" bind:value={filter.sampai} min={filter.dari || undefined} onchange={() => load()} /></label>
    </div>
    <div class="bar" bind:this={list}>
      <p class="count" role="status">{thousands.format(data.total)} aktivitas{#if filtered}&nbsp;yang cocok. <button type="button" onclick={reset}>Hapus filter</button>{/if}</p>
      <div class="pick" role="group" aria-label="Tampilan">
        {#each [['garis', 'Garis waktu'], ['tabel', 'Tabel']] as [key, label] (key)}<button type="button" class={view === key ? 'on' : ''} aria-pressed={view === key} onclick={() => show(key)}>{label}</button>{/each}
      </div>
    </div>

    {#if data.entries.length}
      <div class={['log', view, loading && 'busy']}>
        {#if view === 'tabel'}<div class="head" aria-hidden="true"><span>Jam</span><span>User</span><span>Aktivitas</span><span>Keterangan</span><span>Perangkat</span><span>Status</span></div>{/if}
        {#each days as d (d.key)}
          <h2 class="day">{d.label}</h2>
          <ol>
            {#each d.entries as e (e.id)}
              {@const open = opened === e.id}
              <li>
                <button type="button" class="row" aria-expanded={open} title={open ? 'Tutup rincian' : 'Lihat rincian'} onclick={() => (opened = open ? null : e.id)}>
                  {#if view === 'garis'}
                    <span class="mark {e.failed ? 'no' : KIND[e.tag]}">{@render icon(e.failed ? 'failed' : e.tag)}</span>
                    <span class="what">
                      <span class="say"><b>{e.username || 'Seseorang'}</b>{#if verb(e)}{' '}<span class={e.failed ? 'no' : ''}>{verb(e)}</span>{/if}{#if !access(e)}{verb(e) ? ' ' : ': '}<b>{e.subject}</b>{/if}<span class="tags">{@render tags(e)}</span></span>
                      {#if gist(e)}<span class="gist">{gist(e)}</span>{/if}
                      <small>{#if !access(e)}{e.place}{:else}{[deviceOf(e.userAgent), e.ip].filter(Boolean).join(' · ') || 'Perangkat tidak tercatat'}{/if}</small>
                    </span>
                    <span class="when">{clock.format(new Date(e.at))}<small>{open ? 'Tutup' : 'Rincian'}</small></span>
                  {:else}
                    <span class="when">{clock.format(new Date(e.at))}</span>
                    <span class="who"><i class="face" aria-hidden="true">{(e.username || '?')[0]}</i><b>{e.username || 'Tidak dikenal'}</b></span>
                    <span class="tags">{@render tags(e)}</span>
                    <span class="what"><b>{(access(e) && SUBJECT[e.subject]) || e.subject}</b>{#if gist(e)}<span class="gist">{gist(e)}</span>{/if}{#if !access(e)}<small>{e.place}</small>{/if}</span>
                    <span class="from">{deviceOf(e.userAgent) || '-'}<small>{e.ip || '-'}</small></span>
                    <span class="status"><i class={e.failed ? 'no' : 'yes'}>{e.failed ? 'Gagal' : 'Berhasil'}</i></span>
                  {/if}
                </button>
                {#if open}{@render detail(e)}{/if}
              </li>
            {/each}
          </ol>
        {/each}
      </div>
      {#if data.pages > 1}
        <div class="pages">
          <button type="button" class="edge" disabled={loading || pageNow <= 1} onclick={() => turnTo(pageNow - 1)}>Lebih baru</button>
          <span>Halaman {thousands.format(pageNow)} dari {thousands.format(data.pages)}</span>
          <button type="button" class="edge" disabled={loading || pageNow >= data.pages} onclick={() => turnTo(pageNow + 1)}>Lebih lama</button>
        </div>
      {/if}
    {:else}<p class="notice">Tidak ada aktivitas yang cocok.</p>{/if}
    <p class="soft foot">Log tidak bisa diubah atau dihapus dari aplikasi. Isi password tidak pernah disimpan di sini. Sesi yang habis sendiri tidak tercatat sebagai Logout.</p>
  {/if}
</div>

<style>
  h1 { font-size: 28px; }
  .error { margin-bottom: 16px; }
  .cards { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 12px; margin: 0 0 18px; }
  .cards div { padding: 14px 16px; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .cards dt { font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .cards dd { margin: 0; font-size: 13px; }
  .cards dt + dd { margin: 4px 0 2px; font-size: 26px; font-weight: 600; line-height: 1.2; color: #ebcd88; font-variant-numeric: tabular-nums; }
  .cards dt + .bad { color: #f0a08c; }

  /* Sama dengan .pick di InsightTab.svelte. */
  .pick { display: flex; width: fit-content; max-width: 100%; margin-bottom: 14px; padding: 3px; overflow-x: auto; scrollbar-width: none; background: #11181a; border: 1px solid #3b4240; border-radius: 10px; }
  .pick button { flex: none; min-height: 36px; padding: 0 15px; font-size: 14px; font-weight: 600; color: #c5c0b4; border-radius: 7px; }
  .pick button:hover { color: #f6f0e5; }
  .pick button:focus-visible { outline-offset: -2px; }
  .pick .on, .pick .on:hover { color: #211a0b; background: #cfa953; }

  .tools { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; margin-bottom: 14px; }
  .wide { grid-column: span 2; }
  .tools label { display: grid; gap: 7px; font-size: 13px; font-weight: 600; color: #e7e1d5; }
  .tools :is(input, select) { width: 100%; min-width: 0; height: 42px; padding: 0 11px; font: inherit; font-size: 14px; font-weight: 400; color: #f6f0e5; background-color: #0c1110; border: 1px solid #766b4c; border-radius: 8px; appearance: none; }
  .tools input::placeholder { color: #918d82; opacity: 1; }
  .tools select { padding-right: 30px; text-overflow: ellipsis; background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='8' fill='none' stroke='%23ebcd88' stroke-width='1.6'%3E%3Cpath d='m1 1.5 5 5 5-5'/%3E%3C/svg%3E"); background-repeat: no-repeat; background-position: right 11px center; }
  .bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 16px; margin: 20px 0 12px; scroll-margin-top: 80px; }
  .bar .pick { margin: 0; }
  .count { font-size: 14px; color: #d4cfc3; }
  .count button { color: #ebcd88; text-decoration: underline; text-underline-offset: 3px; }

  .log { overflow: clip; /* bukan hidden, supaya nama kolom bisa menempel di atas */ padding: 8px 0; background: rgb(15 20 19 / 0.93); border: 1px solid #3f3922; border-radius: 12px; }
  .busy { opacity: 0.6; }
  ol { margin: 0; padding: 0; list-style: none; }
  .day { display: flex; align-items: center; gap: 14px; margin: 0; padding: 14px 20px 8px; font-family: inherit; font-size: 13px; font-weight: 600; color: #ebcd88; }
  .day::after { content: ''; flex: 1; height: 1px; background: #2f2c1e; }
  .row { display: grid; width: 100%; padding: 12px 20px; font-size: 14px; text-align: left; color: #d4cfc3; overflow-wrap: anywhere; }
  .row:hover { background: rgb(216 174 82 / 0.05); }
  .row:focus-visible { outline: 2px solid #ebcd88; outline-offset: -2px; }
  .row b { font-weight: 600; color: #f6f0e5; }
  small { display: block; margin-top: 3px; font-size: 13px; font-weight: 400; color: #aaa599; }
  .gist { display: block; margin-top: 3px; }
  .when { color: #aaa599; font-variant-numeric: tabular-nums; }
  .chip { display: inline-block; padding: 1px 8px; font-size: 12px; font-weight: 600; font-style: normal; line-height: 1.6; white-space: nowrap; border: 1px solid rgb(from currentColor r g b / 0.4); border-radius: 6px; }
  .is-in { color: #8cc3ea; }
  .is-out { color: #b5b0a4; }
  .is-add, .yes { color: #93c79a; }
  .is-edit { color: #ebcd88; }
  .is-remove, .no { color: #f0a08c; }
  .is-view { color: #bcaef0; }
  .key { color: #211a0b; background: #cfa953; border-color: #cfa953; }

  /* Garis waktu: ikon di kiri, tersambung garis sampai aktivitas terakhir di hari itu. */
  .garis li { position: relative; }
  .garis li:not(:last-child)::before { content: ''; position: absolute; top: 50px; bottom: -10px; left: 37px; width: 1px; background: #3f3922; }
  .garis .row { grid-template-columns: 34px minmax(0, 1fr) auto; gap: 16px; }
  .mark { display: grid; place-items: center; width: 34px; height: 34px; background: #1a211f; border-radius: 50%; }
  .mark.no { background: #33201b; }
  .garis .say { display: block; padding-top: 5px; font-size: 15px; }
  .garis .tags { display: inline-flex; gap: 6px; margin-left: 10px; vertical-align: 1px; }
  .garis .when { padding-top: 6px; text-align: right; }

  /* Tabel: nama kolom di blok emas, dan tanggal jadi pembatas hari. */
  .tabel { padding-top: 0; }
  .tabel .head, .tabel .row { display: grid; grid-template-columns: 46px minmax(0, 0.8fr) 112px minmax(0, 2.6fr) minmax(108px, 1fr) 82px; gap: 6px 16px; align-items: center; }
  .tabel .head { position: sticky; top: 0; z-index: 1; padding: 12px 20px; font-size: 15px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; color: #211a0b; background: #cfa953; }
  .tabel li + li { border-top: 1px solid #23231a; }
  .tabel .tags { display: flex; flex-wrap: wrap; gap: 5px; }
  .who { display: flex; align-items: center; gap: 9px; min-width: 0; }
  .who b { min-width: 0; }
  .face { display: grid; flex: none; place-items: center; width: 26px; height: 26px; font-size: 12px; font-style: normal; font-weight: 600; text-transform: uppercase; color: #ebcd88; background: #2c2718; border-radius: 50%; }
  .status i { display: inline-block; padding: 2px 11px; font-size: 13px; font-style: normal; font-weight: 600; border-radius: 20px; }
  .status .yes { background: #1b2a1f; }
  .status .no { background: #33201b; }

  .detail { display: grid; gap: 16px; padding: 10px 20px 20px 70px; font-size: 14px; }
  .detail h3 { margin: 0 0 6px; font-family: inherit; font-size: 14px; font-weight: 600; color: #f6f0e5; }
  .detail em { margin-left: 6px; font-size: 13px; font-style: normal; font-weight: 400; color: #ebcd88; }
  .detail .tambah { color: #93c79a; }
  .detail .hapus { color: #f0a08c; }
  .detail dl { margin: 0; }
  .detail dl div { display: grid; grid-template-columns: 200px minmax(0, 1fr); gap: 4px 16px; padding: 6px 0; border-top: 1px solid #2f2c1e; }
  .detail dt { color: #aaa599; }
  .detail dd { margin: 0; color: #e7e1d5; white-space: pre-line; overflow-wrap: anywhere; }
  .detail s { color: #aaa599; text-decoration: none; }
  .detail strong { font-weight: 600; color: #f6f0e5; }
  .arrow { margin: 0 8px; color: #ebcd88; }
  .pages { display: flex; align-items: center; justify-content: center; gap: 16px; margin-top: 16px; font-size: 14px; color: #d4cfc3; }
  .foot { margin-top: 18px; font-size: 13px; }

  @media (max-width: 1000px) {
    .cards { grid-template-columns: repeat(3, minmax(0, 1fr)); }
    .tools { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .tools :is(input, select) { font-size: 16px; }
    .tabel .head { display: none; }
    .tabel .day { padding-top: 18px; }
    .tabel .row { grid-template-columns: minmax(0, 1fr) auto; gap: 8px 12px; }
    .tabel .when { order: 1; text-align: right; }
    .tabel .who { order: 0; }
    .tabel .what { order: 2; grid-column: 1 / -1; }
    .tabel .from { order: 3; grid-column: 1 / -1; font-size: 13px; color: #aaa599; }
    .tabel .from small { display: inline; margin-left: 8px; }
    .tabel .tags { order: 4; }
    .tabel .status { order: 5; }
    .day, .row { padding-inline: 16px; }
    .garis .row { gap: 12px; }
    .garis li:not(:last-child)::before { left: 33px; }
    .detail { padding: 10px 16px 18px; }
    .garis .detail { padding-left: 62px; }
  }
  @media (max-width: 600px) {
    .cards { gap: 8px; }
    .cards div { padding: 11px 12px; }
    .cards dt + dd { font-size: 22px; }
    .detail dl div { grid-template-columns: minmax(0, 1fr); gap: 1px; }
    .garis .tags { display: flex; margin: 6px 0 2px; }
  }
</style>
