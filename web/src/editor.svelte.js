import { api, explain, page } from './shared.js';

/** Satu form yang sedang dibuka di tab Profile. Bagian lain harus menunggu, supaya isian tidak saling menimpa. */
export class Editor {
  key = $state(''); // bagian yang sedang diubah
  form = $state(null);
  saving = $state(false);
  failure = $state('');
  stale = $state(false);
  errors = $state.raw({});
  #before = $state('');
  changed = $derived(!!this.form && JSON.stringify(this.form) !== this.#before);
  #onSaved;
  #onReload;

  constructor(onSaved, onReload) {
    this.#onSaved = onSaved;
    this.#onReload = onReload;
  }
  open(key, form) {
    if (this.changed && !confirm('Isian yang belum disimpan akan hilang. Lanjut?')) return;
    this.form = { ...form };
    this.#before = JSON.stringify(this.form);
    this.key = key;
    this.failure = '';
    this.stale = false;
    this.errors = {};
  }
  close = () => {
    this.key = '';
    this.form = null;
    this.failure = '';
    this.stale = false;
    this.errors = {};
  };
  reload = () => {
    this.close();
    this.#onReload();
  };
  /** Mengirim ke server. key: tempat pesan gagal ditampilkan, untuk tombol yang tidak membuka form. */
  async send(method, path, body, message, key = this.key) {
    if (this.saving) return;
    this.saving = true;
    this.failure = '';
    const { status, data } = await api(method, path, body);
    this.saving = false;
    if (status === 200) {
      this.close();
      page.unsaved = false;
      this.#onSaved(data.property, message);
      return;
    }
    this.key = key;
    ({ failure: this.failure, stale: this.stale, errors: this.errors } = explain(status, data));
  }
}
