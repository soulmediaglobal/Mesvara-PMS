// Bagian depan URL tiap channel. Yang tidak ada di sini memakai URL lengkap.
export const PREFIXES = {
  Instagram: ['instagram.com/'],
  TikTok: ['tiktok.com/@'],
  Facebook: ['facebook.com/'],
  YouTube: ['youtube.com/@'],
  WhatsApp: ['wa.me/'], // diikuti nomor dengan kode negara, tanpa +
  X: ['x.com/'],
  Threads: ['threads.com/@'],
  LinkedIn: ['linkedin.com/company/', 'linkedin.com/in/'],
  Pinterest: ['pinterest.com/'],
  Telegram: ['t.me/'],
  Snapchat: ['snapchat.com/add/'],
};
const OLD_HOSTS = { 'twitter.com': 'x.com', 'threads.net': 'threads.com', 'telegram.me': 't.me' };

/** Memisahkan link jadi bagian depan dan sisanya. null kalau tidak cocok dengan channel-nya, misalnya facebook.com/profile.php?id=1. */
export function splitUrl(channel, url) {
  const link = url.trim().replace(/^https?:\/\//i, '').replace(/[?#].*$/, (tail) => (/profile\.php/i.test(url) ? tail : ''));
  const slash = link.indexOf('/');
  if (slash < 0) return null;
  let host = link.slice(0, slash).toLowerCase().replace(/^(www|m|web|[a-z]{2})\.(?=[^.]+\.)/, '');
  host = OLD_HOSTS[host] ?? host;
  let path = link.slice(slash + 1).replace(/\/+$/, '');
  if (channel === 'Snapchat') path = path.replace(/^@/, 'add/');
  if (channel === 'TikTok' || channel === 'Threads') path = path.replace(/^(?!@)/, '@');
  for (const prefix of PREFIXES[channel] ?? []) {
    if (`${host}/${path}`.toLowerCase().startsWith(prefix) || `${host}/${path}/`.toLowerCase() === prefix) {
      const handle = `${host}/${path}`.slice(prefix.length);
      return /[/?=]/.test(handle) || handle.toLowerCase() === 'profile.php' ? null : { prefix, handle };
    }
  }
  return null;
}

/** Merapikan yang diketik setelah bagian depan. */
export function cleanHandle(channel, text) {
  if (channel === 'WhatsApp') return text.replace(/\D/g, '').replace(/^0+/, '62').slice(0, 15);
  return text.replace(/\s/g, '').replace(/^@+/, '').replace(/[/?#].*$/, '');
}

export const EMAIL = 'Email'; // channel tanpa URL profil, cukup alamatnya

/** Isian awal satu akun, kosong atau dari akun yang sudah ada. prefix kosong berarti URL diisi lengkap di url. Selain itu URL-nya prefix + handle. */
export function newAccount(a) {
  const split = a && splitUrl(a.channel, a.url);
  return { channel: a?.channel ?? '', prefix: split?.prefix ?? '', handle: split?.handle ?? '', url: a?.url ?? '', username: a?.username ?? '', password: '', had: a?.hasPassword ?? false };
}

// Username mengikuti nama di URL selama belum diganti sendiri.
export function setHandle(form, handle) {
  if (!form.username || form.username === form.handle) form.username = handle;
  form.handle = handle;
}

/** Mengganti channel dan menyesuaikan URL-nya. Nama akun yang sudah diketik ikut terbawa. */
export function changeChannel(form, channel) {
  const typed = form.prefix || form.url.startsWith('mailto:') ? '' : form.url;
  form.channel = channel;
  const split = splitUrl(channel, typed);
  if (split) {
    form.prefix = split.prefix;
    setHandle(form, split.handle);
    return;
  }
  form.prefix = typed ? '' : (PREFIXES[channel]?.[0] ?? '');
  form.url = typed;
  if (form.prefix) setHandle(form, cleanHandle(channel, form.handle));
}

/** Yang dikirim ke server. was: isian sebelum diubah. URL yang tidak diubah dikirim apa adanya, supaya link lama tidak berganti bentuk. */
export function accountBody({ channel, prefix, handle, url, username, password }, was) {
  const same = was && prefix === was.prefix && handle === was.handle;
  return { channel, url: prefix && !same ? handle && `https://${prefix}${handle}` : url, username, password };
}
