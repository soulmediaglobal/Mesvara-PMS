<!-- Tombol di bar atas Beranda untuk mengganti latar header. -->
<script>
  import { BACKDROPS, backdrop, loadBackdrop, setBackdrop } from './latar.svelte.js';

  let { userId } = $props();
  const id = $props.id(); // tombolnya ada di bar laptop dan bar HP
  $effect.pre(() => loadBackdrop(userId));
</script>

<button type="button" class="open" popovertarget={id}>
  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 5h16v14H4ZM4 16l4.5-4.5 4 4L15 13l5 4.5M15.5 9.5h.01" /></svg>
  <span>Ganti latar</span>
</button>
<div {id} popover>
  <p>Latar header</p>
  <div class="grid" role="group" aria-label="Latar header">
    {#each BACKDROPS as b (b.key)}
      <button type="button" aria-pressed={b === backdrop()} onclick={() => setBackdrop(userId, b.key)}><img src={b.small} alt="" width="136" height="72" /><span>{b.label}</span></button>
    {/each}
  </div>
  <p class="note">Hanya mengubah tampilan di browser ini.</p>
</div>

<style>
  button { font: inherit; color: #d4cfc3; cursor: pointer; }
  button:focus-visible { outline: 2px solid #ebcd88; outline-offset: 2px; }
  .open { display: flex; align-items: center; gap: 8px; min-height: 40px; padding: 0 14px; font-size: 14px; font-weight: 500; background: none; border: 1px solid transparent; border-radius: 8px; }
  .open:hover { color: #f6f0e5; background: rgb(216 174 82 / 0.14); }
  [popover] { text-align: left; position: fixed; inset: 66px max(24px, calc((100vw - 1360px) / 2)) auto auto; width: 460px; box-sizing: border-box; margin: 0; padding: 16px; color: #f6f0e5; background: #11181a; border: 1px solid #6b5a2b; border-radius: 12px; box-shadow: 0 16px 40px rgb(0 0 0 / 0.5); }
  p { margin: 0 0 12px; font-size: 14px; font-weight: 600; }
  .note { margin: 12px 0 0; font-size: 13px; font-weight: 400; color: #b5b0a4; }
  .grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
  .grid button { display: grid; gap: 6px; padding: 0; font-size: 13px; text-align: left; background: none; border: 0; border-radius: 9px; }
  .grid img { display: block; width: 100%; height: auto; box-sizing: border-box; border: 2px solid #3b4240; border-radius: 9px; }
  .grid button:hover img { border-color: #8b7a4e; }
  .grid button[aria-pressed='true'] { font-weight: 600; color: #ebcd88; }
  .grid button[aria-pressed='true'] img { border-color: #cfa953; }
  @media (max-width: 900px) {
    .open { justify-content: center; width: 44px; min-height: 44px; padding: 0; }
    .open span { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
    [popover] { inset: 66px 16px auto; width: auto; }
    .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  }
</style>
