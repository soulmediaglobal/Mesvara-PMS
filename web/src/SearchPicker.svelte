<!-- Pilihan dengan pencarian, dipakai untuk bank dan channel social media. Yang tidak ada di daftar bisa dipakai apa adanya lewat baris terakhir. -->
<script>
  // items: { name, about }. about ikut dicari. icon: snippet opsional untuk ikon tiap pilihan.
  let { label, items, placeholder, otherAbout, icon, max = 80, value, error, onChange } = $props();

  const id = $props.id();
  let text = $state(null); // null: tidak sedang mencari
  let at = $state(0);
  let list = $state();

  const lower = (s) => s.toLowerCase();
  let query = $derived((text ?? '').trim().replace(/\s+/g, ' '));
  let found = $derived.by(() => {
    const words = lower(query).split(' ').filter(Boolean);
    const rank = (b) => (lower(b.name) === lower(query) ? 0 : lower(b.name).startsWith(lower(query)) ? 1 : words.every((w) => lower(b.name).includes(w)) ? 2 : 3);
    return items.filter((b) => words.every((w) => lower(`${b.name} ${b.about}`).includes(w))).map((b) => [rank(b), b]).sort((a, b) => a[0] - b[0]).map(([, b]) => b);
  });
  let choices = $derived([...found.map((b) => ({ ...b, other: false })), ...(query && !items.some((b) => lower(b.name) === lower(query)) ? [{ name: query, about: otherAbout, other: true }] : [])]);
  let open = $derived(text !== null);

  function pick(choice) {
    onChange(choice.name);
    text = null;
  }
  function type(event) {
    text = event.currentTarget.value;
    at = 0;
  }
  function start() {
    if (open) return;
    text = '';
    at = 0;
  }
  function key(event) {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      if (!open) return start();
      at = Math.min(Math.max(at + (event.key === 'ArrowDown' ? 1 : -1), 0), Math.max(choices.length - 1, 0));
      requestAnimationFrame(() => list?.children[at]?.scrollIntoView({ block: 'nearest' }));
    } else if (event.key === 'Enter' && open) {
      event.preventDefault(); // jangan sampai ikut menyimpan form
      if (choices[at] && query) pick(choices[at]);
    } else if (event.key === 'Escape' && open) text = null;
  }
</script>

<div class="picker">
  <label class="field"><span>{label}</span>
    <div class={icon && value && !open ? 'with' : ''}>{#if icon && value && !open}{@render icon(value)}{/if}
    <input value={text ?? value} type="text" role="combobox" maxlength={max} autocomplete="off" spellcheck="false" placeholder={open && value ? value : placeholder}
      aria-expanded={open} aria-controls="{id}-list" aria-autocomplete="list" aria-activedescendant={open && choices.length ? `${id}-${at}` : undefined} aria-invalid={error ? 'true' : undefined}
      onfocus={start} onclick={start} oninput={type} onkeydown={key} onblur={() => (text = null)} /></div></label>
  {#if open}
    <!-- mousedown ditahan supaya isian tidak kehilangan fokus sebelum pilihannya diklik. -->
    <ul id="{id}-list" role="listbox" aria-label="Pilihan {label}" bind:this={list} onmousedown={(e) => e.preventDefault()}>
      {#each choices as c, i (c.other ? 'lain' : c.name)}
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <li id="{id}-{i}" role="option" aria-selected={i === at} class={[c.other && 'other']} onclick={() => pick(c)}>{#if icon}{@render icon(c.name)}{/if}<div><b>{c.name}</b><small>{c.about}</small></div></li>
      {/each}
    </ul>
  {/if}
  {#if error}<small class="wrong">{error}</small>{/if}
</div>

<style>
  .picker { position: relative; min-width: 0; }
  .picker > .wrong { display: block; margin-top: 7px; }
  ul { position: absolute; z-index: 5; top: 76px; left: 0; right: 0; max-height: 300px; margin: 0; padding: 6px; overflow-y: auto; overscroll-behavior: contain; list-style: none; background: #0c1110; border: 1px solid #a4925f; border-radius: 8px; box-shadow: 0 12px 28px rgb(0 0 0 / 0.5); }
  .with { position: relative; }
  .with :global(.icon) { position: absolute; top: 9px; left: 11px; }
  .with input { padding-left: 50px; }
  li { display: flex; align-items: center; gap: 10px; padding: 9px 10px; border-radius: 6px; cursor: pointer; overflow-wrap: anywhere; }
  li div { display: grid; gap: 2px; min-width: 0; }
  li b { font-size: 15px; font-weight: 600; }
  li small { font-size: 13px; color: #b5b0a4; }
  li:hover, li[aria-selected='true'] { background: #2c2614; }
  .other { border-top: 1px solid #2f2c1e; }
</style>
