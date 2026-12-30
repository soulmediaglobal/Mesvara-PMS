<!-- Beranda: halaman pertama semua akun. Isinya mengikuti hak akses, dan hanya dibaca. -->
<script>
  import logo from './assets/logo-mesvara.webp';
  import './config.css';
  import { between, shift } from './bookingStats.js';
  import AbsenKamera from './AbsenKamera.svelte';
  import AbsenRingkas from './AbsenRingkas.svelte';
  import PapanVilla from './PapanVilla.svelte';
  import { STATUS, absen, serverNow } from './absen.svelte.js';
  import { reads, sees } from './access.svelte.js';
  import { backdrop } from './latar.svelte.js';
  import { actionsOf, loadVillas } from './overviewStats.js';
  import { api, day, employeeGaps, problem, rupiah, today } from './shared.js';

  let { user, menu, open } = $props();

  const zone = 'Asia/Jakarta';
  const SOON = 30; // kontrak yang hampir habis, sama dengan pengingat PKS

  let now = $state(new Date());
  $effect(() => {
    const timer = setInterval(() => (now = new Date()), 10000);
    return () => clearInterval(timer);
  });
  let clock = $derived(now.toLocaleTimeString('en-GB', { timeZone: zone, hour: '2-digit', minute: '2-digit' }));
  let date = $derived((now, today()));
  let hour = $derived(Number(clock.slice(0, 2)));
  let greeting = $derived(hour < 4 ? 'malam' : hour < 11 ? 'pagi' : hour < 15 ? 'siang' : hour < 18 ? 'sore' : 'malam');
  let role = $derived(user.role === 'super_admin' ? 'Super Admin' : user.role);

  let name = $derived(user.name || user.username);
  let initials = $derived(name.split(' ').filter(Boolean).slice(0, 2).map((w) => w[0].toUpperCase()).join(''));
  let own = $derived(user.employeeId && reads('karyawan') ? `/karyawan/${user.employeeId}` : '');


  // Absen: jamnya dari server, jadi tidak ikut kalau jam perangkat ini diubah.
  let punching = $state('');
  let time = $derived((now, absen.data, serverNow()));
  let mark = $derived(absen.data?.linked ? absen.data.days[0] : null);
  let next = $derived(mark ? absen.data.next : '');
  let told = $derived(mark?.out ? `Pulang ${mark.out.clock}` : mark?.in ? `Masuk ${mark.in.clock}` : mark?.status ? `${STATUS[mark.status.kind]} hari ini` : absen.data?.required ? 'Belum absen hari ini' : '');
  let mayStay = $derived(sees('booking') && sees('ruangan'));
  let mayMoney = $derived(sees('dashboard') && reads('arus-kas') && mayStay);
  let mayStaff = $derived(reads('karyawan'));

  let actions = $state.raw(null);
  let staff = $state.raw(null);
  let restError = $state('');

  async function loadRest() {
    restError = '';
    const [villas, people] = await Promise.all([mayMoney ? loadVillas(date) : null, mayStaff ? api('GET', '/api/karyawan') : null]);
    if (villas?.bad || (people && people.status !== 200)) return void (restError = problem(villas?.bad || people.status));
    if (villas) actions = actionsOf(villas.villas, date);
    if (people) staff = people.data.employees.filter((e) => e.active && !e.super);
  }
  $effect(() => {
    date; // dimuat lagi kalau harinya berganti
    if (mayMoney || mayStaff) loadRest();
  });

  const left = (on) => { const n = between(date, on); return n < 0 ? `Lewat ${-n} hari` : n === 0 ? 'Hari ini' : `${n} hari lagi`; };
  let ending = $derived((staff ?? []).flatMap((e) => [['Kontrak', e.status === 'Kontrak' && e.contractUntil], ['Masa percobaan', e.status === 'Tetap' && e.probationUntil]]
    .filter(([name, on]) => on && on <= shift(date, SOON) && (name === 'Kontrak' || on >= date)).map(([name, on]) => ({ e, name, on }))).sort((a, b) => a.on.localeCompare(b.on)));
  let gaps = $derived((staff ?? []).filter((e) => employeeGaps(e, sees).length).length);
  let calm = $derived((actions || staff) && !actions?.length && !ending.length && !gaps);
</script>

{#snippet face()}{#if user.photo}<img src="/api/me/foto?v={user.photo}" alt="Foto {name}" />{:else}<span aria-hidden="true">{initials}</span>{/if}{/snippet}

<div class="cfg">
  <header>
    {#key backdrop().key}<img class="view" src={backdrop().src} alt="" style:object-position={backdrop().at} />{/key}
    <div class="fade"></div>
    <div class="hello">
      {#if own}<a class="face" href={own} aria-label="Buka profil saya" onclick={(e) => open(e, own)}>{@render face()}</a>{:else}<div class="face">{@render face()}</div>{/if}
      <div class="who"><h1>Selamat {greeting}, {name}</h1><div class="tags"><p class="role">{role}</p>{#if told}<p class={['state', mark?.in && 'in']}>{told}</p>{/if}</div></div>
      <div class={['right', !next && 'alone']}>
        <img class="logo" src={logo} alt="Mesvara" />
        {#if next}<button type="button" class={['punch', next === 'pulang' && 'out']} onclick={() => (punching = next)}><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={next === 'pulang' ? 'M10 4H5v16h5M15 8l4 4-4 4M19 12H9' : 'M14 4h5v16h-5M10 8l4 4-4 4M14 12H4'} /></svg>{next === 'pulang' ? 'Absen Pulang' : 'Absen Masuk'}</button>{/if}
      </div>
    </div>
  </header>

  <div class="inner">
  {#if !menu.length}
    <p class="notice">Hak akses akun ini belum diatur. Hubungi Admin supaya menunya bisa dibuka.</p>
  {:else}
    <nav class="quick" aria-label="Menu utama">
      {#each menu as m (m.path)}{@const to = m.children?.[0].path ?? m.path}
        <a href={to} onclick={(e) => open(e, to)}><svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={m.icon} /></svg><span>{m.label}</span></a>
      {/each}
    </nav>
  {/if}
    <div class="cols">
      {#if mayStay}<div class="main"><PapanVilla {date} {open} /></div>{/if}
      <div class="side">
        <div class="mine"><AbsenRingkas now={time} onAbsen={() => (punching = next)} /></div>
        {#if mayMoney || mayStaff}
          <section>
            <h2>Perlu diurus</h2>
            {#if restError}<p class="notice" role="alert">{restError} <button type="button" onclick={loadRest}>Coba lagi</button></p>
            {:else if !actions && !staff}<p class="soft">Memuat…</p>
            {:else}
              {#each (actions ?? []).slice(0, 3) as a (a.key)}
                <a class="todo" href={a.to} onclick={(e) => open(e, a.to)}><b>{a.text}</b><span class="soft">{a.villa}{a.amount ? `, ${rupiah.format(a.amount)}` : ''}</span>{#if a.note}<span class="warn">{a.note}</span>{/if}</a>
              {/each}
              {#if actions?.length > 3}<p class="all"><a href="/dashboard" onclick={(e) => open(e, '/dashboard')}>Lihat {actions.length - 3} lainnya di Dashboard</a></p>{/if}
              {#each ending.slice(0, 3) as { e, name, on } (`${e.id}-${name}`)}{@const to = `/karyawan/${e.id}/profile`}
                <a class="todo" href={to} onclick={(event) => open(event, to)}><b>{name} {e.name} {on < date ? 'sudah berakhir' : 'hampir berakhir'}</b><span class="warn">{left(on)}, {day(on)}</span></a>
              {/each}
              {#if ending.length > 3}<p class="soft">Dan {ending.length - 3} karyawan lain.</p>{/if}
              {#if gaps}<a class="todo" href="/karyawan/data" onclick={(e) => open(e, '/karyawan/data')}><b>{gaps} karyawan datanya belum lengkap</b><span class="soft">Lihat di Data Karyawan</span></a>{/if}
              {#if calm}<p class="good">Tidak ada yang perlu diurus.</p>{/if}
            {/if}
          </section>
        {/if}
      </div>
    </div>
  </div>
</div>
{#if punching}<AbsenKamera kind={punching} onClose={() => (punching = '')} />{/if}

<style>
  header, .inner { --side: max(24px, calc((100vw - 1360px) / 2)); }
  header { position: relative; overflow: hidden; }
  .view { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; animation: muncul 0.35s ease-out; }
  @keyframes muncul { from { opacity: 0; } }
  .fade { position: absolute; inset: 0; background: linear-gradient(transparent 58%, #0b1011 98%), linear-gradient(270deg, rgb(11 16 17 / 0.8) 8%, transparent 40%); }
  .hello { position: relative; display: flex; align-items: center; gap: 28px; min-height: clamp(272px, 40vh, 316px); padding: 20px var(--side) 104px; box-sizing: border-box; }
  .face { flex: none; display: grid; place-items: center; width: 148px; height: 148px; overflow: hidden; font-family: 'Mesvara Serif', Georgia, serif; font-size: 48px; color: #ebcd88; background: #2c2614; border: 2px solid #cfa953; border-radius: 50%; }
  a.face:hover { border-color: #ebcd88; }
  .face img { width: 100%; height: 100%; object-fit: cover; object-position: center 25%; }
  .who { flex: 1 1 0; min-width: 0; }
  h1 { font-size: 40px; text-wrap: balance; }
  .role { width: fit-content; margin-top: 12px; padding: 4px 18px; font-size: 14px; font-weight: 600; color: #f3e3bb; background: rgb(44 38 20 / 0.88); border: 1px solid #cfa953; border-radius: 99px; }
  .right { padding: 0; border: 0; flex: none; display: flex; flex-direction: column; align-items: center; justify-content: space-between; height: 148px; }
  .logo { display: block; width: auto; height: 84px; }
  .alone { justify-content: center; }
  .alone .logo { height: 104px; }
  .punch { display: flex; align-items: center; justify-content: center; gap: 10px; min-width: 186px; min-height: 48px; padding: 0 20px; font-size: 15px; font-weight: 600; color: #211a0b; background: #cfa953; border: 1px solid #ebcd88; border-radius: 10px; }
  .punch:hover { background: #e0bd6a; }
  .punch.out { color: #f3e3bb; background: rgb(11 16 17 / 0.82); border-color: #cfa953; }
  .tags { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 16px; margin-top: 12px; }
  .tags .role { margin: 0; }
  .state { display: flex; align-items: center; gap: 8px; font-size: 14px; color: #dcd6c8; }
  .state::before { content: ''; width: 8px; height: 8px; border: 2px solid #cfa953; border-radius: 50%; box-sizing: border-box; }
  .state.in::before { background: #8fd6a0; border-color: #8fd6a0; }
  .inner { position: relative; padding: 0 var(--side); }
  .inner > .notice { margin: -40px 0 34px; }
  /* Tab berdiri di atas garis. Namanya muncul saat disentuh kursor atau dipilih dengan keyboard. */
  .quick { display: flex; align-items: flex-end; gap: 14px; height: 88px; margin: -88px calc(var(--side) * -1) 38px; padding: 0 var(--side); border-bottom: 1px solid #6b5a2b; }
  .quick a { flex: 1 1 0; box-sizing: border-box; min-width: 0; max-width: 220px; height: 62px; display: flex; flex-direction: column; align-items: center; justify-content: center; font-size: 13.5px; font-weight: 600; white-space: nowrap; color: #e0b75c; background: rgb(15 20 19 / 0.95); border: 1px solid #6b5a2b; border-bottom: 0; border-radius: 16px 16px 0 0; transition: height 0.18s ease-out, background-color 0.18s, color 0.18s; }
  .quick svg { flex: none; width: 28px; height: 28px; stroke-width: 1.5; }
  .quick span { max-height: 0; opacity: 0; transition: max-height 0.18s ease-out, margin 0.18s ease-out, opacity 0.18s; }
  .quick a:is(:hover, :focus-visible) { height: 84px; color: #14100a; background: #cfa953; border-color: #cfa953; }
  .quick a:is(:hover, :focus-visible) span { max-height: 20px; margin-top: 6px; opacity: 1; }
  @media (prefers-reduced-motion: reduce) { .quick :is(a, span) { transition: none; } .view { animation: none; } }

  .cols { display: grid; grid-template-columns: minmax(0, 1.75fr) minmax(0, 1fr); gap: 32px 48px; }
  .cols:not(:has(.main)) { grid-template-columns: minmax(0, 560px); }
  .main, .side { display: grid; align-content: start; gap: 32px; }
  h2 { margin-bottom: 14px; }

  .all a { color: #f3e3bb; text-decoration: underline; text-decoration-color: #766b4c; text-underline-offset: 3px; }
  .all a:hover { color: #ebcd88; }

  .todo { display: grid; gap: 2px; padding: 11px 0; font-size: 14px; border-bottom: 1px solid #3b4240; overflow-wrap: anywhere; }
  .todo b { font-weight: 600; }
  .todo:hover b { color: #ebcd88; }
  .todo .warn { font-size: 13px; }
  .all { padding: 11px 0; font-size: 14px; border-bottom: 1px solid #3b4240; }

  /* Layar sentuh tidak punya kursor, jadi nama menunya selalu tampil. */
  @media (hover: none) and (min-width: 901px) {
    .quick a { height: 84px; }
    .quick span { max-height: 20px; margin-top: 6px; opacity: 1; }
  }

  @media (max-width: 900px) {
    header, .inner { --side: 16px; }
    .fade { background: linear-gradient(rgb(11 16 17 / 0.05), rgb(11 16 17 / 0.5) 60%, #0b1011 98%), linear-gradient(90deg, rgb(11 16 17 / 0.6), transparent 70%); }
    .hello { position: relative; gap: 16px; min-height: 0; padding: 84px 16px 22px; }
    .face { width: 84px; height: 84px; font-size: 28px; }
    h1 { font-size: 24px; }
    .tags { gap: 6px 12px; margin-top: 8px; }
    .role { padding: 2px 12px; font-size: 13px; }
    .state { font-size: 13px; }
    .right { position: absolute; top: 14px; right: 16px; height: auto; }
    .logo, .alone .logo { height: 58px; }
    .inner > .notice { margin: 0 0 28px; }
    .punch { display: none; } /* tombolnya ada di kotak Absen saya, tepat di bawah menu */

    .quick { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; height: auto; margin: 0 0 28px; padding: 0; border: 0; }
    .quick a, .quick a:is(:hover, :focus-visible) { max-width: none; height: 82px; justify-content: flex-start; padding: 13px 3px 0; font-size: 12px; font-weight: 500; line-height: 1.25; text-align: center; white-space: normal; color: #f6f0e5; background: #11181a; border: 1px solid #4a4128; border-radius: 12px; }
    .quick a:active { color: #14100a; background: #cfa953; }
    .quick svg { width: 24px; height: 24px; color: #e0b75c; }
    .quick a:active svg { color: #14100a; }
    .quick span, .quick a:is(:hover, :focus-visible) span { max-height: none; margin-top: 6px; opacity: 1; }

    /* Urutan di HP: absen, villa, lalu yang perlu diurus. */
    .cols { display: flex; flex-direction: column; gap: 34px; }
    .side { display: contents; }
    .mine { order: -1; }
  }
  @media (max-width: 370px) {
    .quick { grid-template-columns: repeat(3, minmax(0, 1fr)); }
    h1 { font-size: 21px; }
  }
</style>
