// Hitungan ringkasan dan kalender booking. Semua tanggal berupa teks YYYY-MM-DD, dan akhir rentang (to) tidak ikut dihitung.
import { otaNet } from './shared.js';

export const shift = (on, n) => new Date(Date.parse(`${on}T00:00:00Z`) + n * 864e5).toISOString().slice(0, 10);
export const between = (a, b) => Math.round((Date.parse(b) - Date.parse(a)) / 864e5);
export const monthOf = (on) => `${on.slice(0, 7)}-01`;
/** Maju n bulan. 31 Januari jadi hari terakhir Februari, sama dengan addMonths di booking.go. */
export function addMonths(on, n) {
  const [y, m, d] = on.split('-').map(Number);
  const last = new Date(Date.UTC(y, m + n, 0)).getUTCDate();
  return new Date(Date.UTC(y, m - 1 + n, Math.min(d, last))).toISOString().slice(0, 10);
}
const later = (a, b) => (a > b ? a : b);
const sooner = (a, b) => (a < b ? a : b);

export const PERIODS = ['Harian', 'Mingguan', 'Bulanan', 'Tahunan'];
/** Rentang periode yang memuat tanggal on. Minggu dimulai hari Senin. */
export function periodOf(kind, on) {
  if (kind === 'Harian') return [on, shift(on, 1)];
  if (kind === 'Mingguan') {
    const monday = shift(on, -((new Date(`${on}T00:00:00Z`).getUTCDay() + 6) % 7));
    return [monday, shift(monday, 7)];
  }
  if (kind === 'Bulanan') return [monthOf(on), addMonths(monthOf(on), 1)];
  return [`${on.slice(0, 4)}-01-01`, `${Number(on.slice(0, 4)) + 1}-01-01`];
}

/** Yang bisa terisi tiap malam: seluruh property kalau disewa utuh, atau tiap kamar tidur. */
export function slotsOf(property) {
  const rooms = property.roomList.filter((r) => r.kind === 'Kamar Tidur').map((r) => r.id);
  return property.rentMode === 'utuh' || !rooms.length ? [null] : rooms;
}
const takes = (b, slot) => b.roomId === null || slot === null || b.roomId === slot;
const covers = (b, on) => b.startOn <= on && on < b.endOn;

/** Isi satu malam: jumlah slot yang terisi tamu, diblokir, dan semuanya. */
export function nightOf(bookings, slots, on) {
  const here = bookings.filter((b) => !b.cancelled && covers(b, on));
  let guest = 0;
  let blocked = 0;
  for (const slot of slots) {
    const mine = here.filter((b) => takes(b, slot));
    if (mine.some((b) => b.kind === 'tamu')) guest++;
    else if (mine.length) blocked++;
  }
  return { guest, blocked, all: slots.length };
}

/**
 * Ringkasan booking tamu dari from sampai sebelum to. Yang melewati batas rentang dibagi menurut jumlah malamnya.
 * since: tanggal mulai operasional. Malam kosong sebelum itu tidak dihitung.
 */
export function summarize(bookings, slots, from, to, since = from) {
  const out = { nights: 0, available: 0, gross: 0, commission: 0, net: 0, missing: 0, sources: [] };
  const active = bookings.filter((b) => !b.cancelled && b.startOn < to && b.endOn > from);
  for (let on = from; on < to; on = shift(on, 1)) {
    const n = nightOf(active, slots, on);
    out.nights += n.guest;
    out.available += on < since ? n.guest : n.all - n.blocked;
  }
  const sources = new Map();
  for (const b of active) {
    if (b.kind !== 'tamu') continue;
    const length = between(b.startOn, b.endOn);
    const first = between(b.startOn, later(b.startOn, from));
    const last = between(b.startOn, sooner(b.endOn, to));
    const part = (amount) => Math.round((amount * last) / length) - Math.round((amount * first) / length); // jumlah semua bagian tetap pas
    const total = b.total ?? 0;
    const gross = part(total);
    const commission = part(total - otaNet(total, b.commission ?? 0));
    const name = b.source || 'Langsung';
    if (name !== 'Langsung' && b.commission === null) out.missing++;
    const s = sources.get(name) ?? { name, nights: 0, net: 0 };
    s.nights += (last - first) * (b.roomId === null ? slots.length : 1);
    s.net += gross - commission;
    sources.set(name, s);
    out.gross += gross;
    out.commission += commission;
  }
  out.net = out.gross - out.commission;
  out.sources = [...sources.values()].sort((a, b) => b.nights - a.nights || b.net - a.net || a.name.localeCompare(b.name));
  // Persen dibulatkan supaya jumlahnya tetap 100.
  const all = out.sources.reduce((n, s) => n + s.nights, 0);
  for (const s of out.sources) s.percent = Math.floor((s.nights * 100) / all);
  const rest = 100 - out.sources.reduce((n, s) => n + s.percent, 0);
  [...out.sources].sort((a, b) => ((b.nights * 100) % all) - ((a.nights * 100) % all)).slice(0, all ? rest : 0).forEach((s) => s.percent++);
  return out;
}
