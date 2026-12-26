<script>
  import { STAGES, day } from './shared.js';

  // current: tahap yang sedang berjalan, 1 sampai 6. history: tanggal tiap tahap dari server.
  // selected dan onSelect: tahap yang isinya sedang dibuka.
  // stages dan title: untuk alur lain dengan 6 tahap. skip: tahap yang tidak perlu dikerjakan.
  let { current, history = [], selected, onSelect, stages: list = STAGES, skip = [], title = 'Status pendaftaran' } = $props();

  let stages = $derived(
    list.map((stage, i) => {
      const n = i + 1;
      const record = history.findLast((h) => h.stage === n);
      if (skip.includes(n) && !record) return { ...stage, n, state: 'todo', status: 'Tidak perlu' };
      if (n < current) return { ...stage, n, state: 'done', status: 'Selesai', date: record?.finishedOn ? day(record.finishedOn) : 'Tanggal belum diisi' };
      if (n > current) return { ...stage, n, state: 'todo', status: 'Belum' };
      return { ...stage, n, state: 'current', status: 'Sedang berjalan' };
    }),
  );
</script>

<section aria-label={title}>
  <ol>
    {#each stages as { n, label, icon, state, status, date } (n)}
      <li class={state} aria-current={state === 'current' ? 'step' : undefined}>
        <svelte:element this={onSelect && state !== 'todo' ? 'button' : 'div'} class={['step', onSelect && n === selected && 'selected']}
          type={onSelect && state !== 'todo' ? 'button' : undefined} aria-pressed={onSelect && state !== 'todo' ? n === selected : undefined}
          onclick={onSelect && state !== 'todo' ? () => onSelect(n) : undefined} role={onSelect && state !== 'todo' ? undefined : 'presentation'}>
          <span class="icon" aria-hidden="true">
            <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5"
              stroke-linecap="round" stroke-linejoin="round"><path d={icon} /></svg>
            {#if state === 'done'}
              <svg class="check" width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor"
                stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 10.2 2.7 2.7L14 7.5" /></svg>
            {/if}
          </span>
          <span class="text">
            <strong>{label}</strong>
            <small>{status}</small>
            {#if date}<small class="date">{date}</small>{/if}
          </span>
        </svelte:element>
      </li>
    {/each}
  </ol>
</section>

<style>
  section { container-type: inline-size; padding: 32px 20px 28px; background: rgb(15 20 19 / 0.88); border: 1px solid #3f3922; border-radius: 12px; }
  ol { display: grid; grid-template-columns: repeat(6, 1fr); margin: 0; padding: 0; list-style: none; }
  li { position: relative; }
  .step { display: flex; flex-direction: column; align-items: center; gap: 14px; width: 100%; padding: 0 6px; text-align: center; border-radius: 8px; }
  button.step:hover strong, .step.selected strong { text-decoration: underline; text-decoration-color: #d8ae52; text-underline-offset: 6px; }
  button.step:focus-visible { outline: 2px solid #ebcd88; outline-offset: 6px; }

  /* Garis dari tahap sebelumnya ke tahap ini. */
  li + li::before { content: ''; position: absolute; top: 27px; right: calc(50% + 36px); left: calc(-50% + 36px); height: 2px; background: #3f3f38; }
  li.done::before, li.current::before { background: #d8ae52; }

  .icon { position: relative; display: grid; flex: none; place-items: center; width: 56px; height: 56px; border: 1.5px solid #4c4b42; border-radius: 50%; color: #96938a; }
  .done .icon { color: #1b1810; background: #d8ae52; border-color: #d8ae52; }
  .current .icon { color: #ebcd88; background: rgb(216 174 82 / 0.14); border-color: #ebcd88; box-shadow: 0 0 0 5px rgb(216 174 82 / 0.14), 0 0 22px rgb(216 174 82 / 0.4); }
  .check { position: absolute; right: -4px; bottom: -3px; color: #ebcd88; background: #15191a; border: 1px solid #d8ae52; border-radius: 50%; }

  .text { display: grid; gap: 4px; }
  strong { font-size: 14px; font-weight: 500; line-height: 1.35; color: #a5a298; }
  small { font-size: 13px; color: #96938a; }
  .done strong { color: #e4dfd3; }
  .current strong { font-weight: 600; color: #f6f0e5; }
  .current small { color: #ebcd88; }
  small.date { color: #bdb8ab; }

  @container (max-width: 760px) {
    ol { grid-template-columns: 1fr; gap: 28px; }
    .step { flex-direction: row; gap: 18px; padding: 0; text-align: left; }
    li + li::before { top: -22px; right: auto; left: 27px; width: 2px; height: 16px; }
  }
</style>
