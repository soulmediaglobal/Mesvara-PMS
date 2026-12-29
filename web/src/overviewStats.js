// Hitungan Dashboard: gabungan semua villa. Uangnya memakai hitungan yang sama dengan Intisari dan Pencatatan Arus Kas.
import { addMonths, between, monthOf, nightOf, shift, slotsOf, summarize } from './bookingStats.js';
import { deltaOf, dueOf, flowOf, held, main, returnOf } from './cashStats.js';
import { agreementNotice, api, day, rupiah } from './shared.js';

const FLOW = ['gross', 'ota', 'opex', 'result', 'owner', 'management', 'unshared'];
const sum = (list, pick) => list.reduce((n, x) => n + pick(x), 0);
const otaOf = (cash) => (id) => cash.pockets.find((p) => p.id === id)?.ota ?? 'OTA';
const link = (v, tab) => `/management-property/${v.slug || v.id}/${tab}`;

/** Aliran uang satu villa dari tanggal from sampai sebelum to. */
export const flowIn = (v, from, to) => flowOf(v.cash.rows.filter((r) => from <= r.doneOn && r.doneOn < to), v.cash.shares, otaOf(v.cash));
/** Gabungan semua villa. lost: hasil villa yang rugi, tidak mengurangi bagian villa lain. */
export function flowAll(villas, from, to) {
  const flows = villas.map((v) => flowIn(v, from, to));
  const out = Object.fromEntries(FLOW.map((k) => [k, sum(flows, (f) => f[k])]));
  const merge = (pick, amount) => {
    const all = new Map();
    for (const x of flows.flatMap(pick)) all.set(x.name, (all.get(x.name) ?? 0) + amount(x));
    return [...all].map(([name, n]) => ({ name, amount: n })).filter((x) => x.amount > 0).sort((a, b) => b.amount - a.amount);
  };
  return { ...out, lost: sum(flows, (f) => Math.min(0, f.result)), sources: merge((f) => f.sources, (x) => x.gross), categories: merge((f) => f.categories, (x) => x.amount) };
}
export function nightsAll(villas, from, to) {
  const all = villas.map((v) => summarize(v.bookings, slotsOf(v.property), from, to, v.operationalOn));
  return { nights: sum(all, (n) => n.nights), available: sum(all, (n) => n.available), gross: sum(all, (n) => n.gross) };
}
export const hasData = (v) => v.cash.rows.length > 0 || v.bookings.some((b) => b.kind === 'tamu');

/** Keadaan arus kas di akhir satu tanggal: transaksi sesudahnya dibuang, dan saldo dompetnya dihitung mundur. */
function cashAt(cash, on) {
  if (on >= cash.today) return cash;
  const later = cash.rows.filter((r) => r.doneOn > on);
  return { ...cash, rows: cash.rows.filter((r) => r.doneOn <= on), pockets: cash.pockets.map((p) => ({ ...p, balance: p.balance - sum(later, (r) => deltaOf(r, new Set([p.id]))) })) };
}
/**
 * Uang yang dipegang manajemen dan yang tertahan di OTA di akhir tanggal on, lalu milik siapa.
 * gap: selisih yang tidak bisa dijelaskan oleh saldo awal, penyesuaian, dan rugi. Seharusnya nol.
 */
export function moneyOf(villas, on) {
  const out = { ops: 0, share: 0, ota: 0, management: 0, owner: 0, funds: 0, opening: 0, gap: 0, total: 0 };
  for (const v of villas) {
    if (!v.cash.startedOn || on < v.cash.startedOn) continue;
    const cash = cashAt(v.cash, on);
    const rows = cash.rows.filter((r) => r.counted);
    const ours = new Set(cash.pockets.map((p) => p.id));
    const box = (test) => sum(cash.pockets.filter(test), (p) => p.balance);
    const ops = box((p) => p.party === 'manajemen' && !p.forShare);
    const share = box((p) => p.forShare);
    const ota = box((p) => p.party === 'ota');
    const owed = dueOf(cash, otaOf(cash));
    const flow = flowOf(rows, cash.shares, otaOf(cash));
    const taken = sum(rows, (r) => (r.kind === 'bagi' && r.category === 'Manajemen' && r.toId === null ? main(r) : 0));
    const own = sum(rows, (r) => (r.kind === 'keluar' && r.payer === 'Manajemen' && ours.has(r.fromId) ? r.amount : 0));
    const due = owed?.amount ?? 0;
    let management = (owed?.earned ?? 0) - taken - own - Math.max(0, due);
    const owner = Math.max(0, -due);
    const funds = held(cash, 'Dana Pemilik') + held(cash, 'Deposit Tamu');
    let opening = ops + share + ota - management - owner - funds;
    const known = sum(cash.pockets, (p) => p.opening ?? 0) + cash.openingDue + Math.min(0, flow.result) + flow.unshared
      + sum(rows, (r) => (r.kind === 'penyesuaian' ? (r.toId !== null ? r.amount : 0) - (r.fromId !== null ? r.amount : 0) : 0));
    const gap = Math.abs(opening - known) <= 5 ? 0 : opening - known; // beberapa rupiah dari pembulatan persen
    if (!gap) { // sisa pembulatannya ikut ke hak manajemen, supaya saldo awal tampil utuh
      management += opening - known;
      opening = known;
    }
    for (const [k, n] of Object.entries({ ops, share, ota, management, owner, funds, opening, gap })) out[k] += n;
  }
  out.total = out.ops + out.share + out.ota;
  return out;
}

/** Yang perlu dibereskan, dari yang paling mendesak. rank kecil di atas. OTA cair tiap tanggal 15, bagi hasil tiap tanggal 20. */
export function actionsOf(villas, today) {
  const list = [];
  const first = monthOf(today);
  for (const v of villas) {
    const { cash } = v;
    const add = (rank, text, more) => list.push({ rank, villa: v.name, key: `${v.id}-${list.length}`, text, amount: 0, note: '', ...more });
    const notice = agreementNotice(v.agreementEnds);
    if (notice) {
      const left = between(today, v.agreementEnds);
      add(left <= 7 ? 0 : 6, left < 0 ? 'PKS sudah berakhir' : 'PKS hampir berakhir', { note: left < 0 ? `Sejak ${day(v.agreementEnds)}` : left === 0 ? 'Hari ini' : `${left} hari lagi, ${day(v.agreementEnds)}`, to: `/pendaftaran-property/${v.villaId}`, action: 'Perpanjang PKS' });
    }
    if (cash.startedOn) {
      const late = cash.pending.map((b) => ({ ...b, days: between(shift(addMonths(monthOf(b.startOn), 1), 14), today) })).filter((b) => b.days > 0);
      if (late.length) add(1, `${late.length} booking OTA belum cair`, { amount: sum(late, (b) => b.amount), note: `Terlambat ${Math.max(...late.map((b) => b.days))} hari`, to: link(v, 'arus-kas'), action: 'Cek pencairan' });

      const owed = dueOf(cash, otaOf(cash));
      if (owed) {
        // Yang sudah jatuh tempo: hak pemilik sampai akhir bulan lalu, atau dua bulan lalu kalau belum tanggal 20.
        const until = shift(Number(today.slice(8)) >= 20 ? first : addMonths(first, -1), -1);
        const right = flowOf(cash.rows.filter((r) => r.counted && r.doneOn <= until), cash.shares, otaOf(cash)).owner;
        const due = Math.min(right - (owed.owner + owed.amount), -owed.amount);
        const ops = sum(cash.pockets.filter((p) => p.party === 'manajemen' && !p.forShare), (p) => p.balance);
        if (due > 1) add(2, 'Bagi hasil pemilik belum ditransfer', { amount: due, note: ops < due ? `Kas kurang ${rupiah.format(due - ops)}` : 'Lewat tanggal 20', to: link(v, 'arus-kas'), action: 'Buka Arus Kas' });
        if (owed.amount > 1) add(3, 'Pemilik belum menyetor', { amount: owed.amount, note: owed.since ? `Sejak ${day(owed.since)}` : '', to: link(v, 'arus-kas'), action: 'Lihat tagihan' });
      }
      const unpaid = cash.unpaid.filter((b) => b.startOn <= today);
      if (unpaid.length) add(4, `${unpaid.length} booking langsung belum tercatat lunas`, { amount: sum(unpaid, (b) => b.amount), note: 'Tamunya sudah check-in', to: link(v, 'arus-kas'), action: 'Catat pembayaran' });
    } else add(7, 'Arus kas belum dimulai', { note: 'Isi tanggal mulai di Dompet', to: `/management-property/${v.slug || v.id}`, action: 'Buka Profile' });

    for (const b of v.bookings) {
      if (b.kind !== 'blokir' || b.cancelled || b.endOn <= today || b.startOn >= shift(today, 14)) continue;
      const nights = Array.from({ length: between(b.startOn, b.endOn) }, (_, i) => shift(b.startOn, i)).filter((on) => on >= today);
      const eve = nights.some((on) => on.endsWith('-12-31'));
      if (eve || nights.some((on) => isWeekend(on))) add(5, `Diblokir di ${eve ? 'malam tahun baru' : 'akhir pekan'}${b.reason ? `, ${b.reason.toLowerCase()}` : ''}`, { note: `${day(b.startOn)} sampai ${day(shift(b.endOn, -1))}`, to: link(v, 'booking'), action: 'Buka kalender' });
    }
  }
  return list.sort((a, b) => a.rank - b.rank || b.amount - a.amount);
}
/** Weekend berarti menginap Jumat dan Sabtu malam, sama dengan harga. */
export const isWeekend = (on) => [5, 6].includes(new Date(`${on}T00:00:00Z`).getUTCDay());

/** Satu baris per villa untuk tabel, dari pendapatan terbesar. Balik modal selalu dihitung sejak pencatatan dimulai. */
export function ranking(villas, from, to) {
  return villas.map((v) => {
    const flow = flowIn(v, from, to);
    return { id: v.id, name: v.name, to: link(v, 'intisari'), data: hasData(v), flow, stay: summarize(v.bookings, slotsOf(v.property), from, to, v.operationalOn), back: returnOf(v.cash, otaOf(v.cash)), ratio: flow.gross > 0 ? flow.opex / flow.gross : null };
  }).sort((a, b) => b.data - a.data || b.flow.gross - a.flow.gross || a.name.localeCompare(b.name));
}

/** Tamu hari ini, dan check-in berikutnya. */
export function todayOf(villas, today) {
  const guests = villas.flatMap((v) => v.bookings.filter((b) => b.kind === 'tamu' && !b.cancelled).map((b) => ({ ...b, villa: v.name, to: link(v, 'booking') })));
  const next = guests.filter((b) => b.startOn > today).sort((a, b) => (a.startOn < b.startOn ? -1 : 1))[0];
  return { arrive: guests.filter((b) => b.startOn === today), leave: guests.filter((b) => b.endOn === today), stay: guests.filter((b) => b.startOn < today && today < b.endOn), next };
}
export const ahead = (v, today, days = 30) => Array.from({ length: days }, (_, i) => {
  const on = shift(today, i);
  return { on, ...nightOf(v.bookings, slotsOf(v.property), on) };
});
/** Daftar bulan dari from sampai sebelum to, dan bulan pertama yang ada catatannya. */
export function monthsOf(from, to) {
  const out = [];
  for (let m = monthOf(from); m < to; m = addMonths(m, 1)) out.push(m);
  return out;
}
export const firstMonth = (villas, now) => monthOf([now, ...villas.flatMap((v) => [...v.cash.rows.map((r) => r.doneOn), ...v.bookings.map((b) => b.startOn)])].sort()[0]);

/** Semua villa yang sudah beroperasi, lengkap dengan uang dan bookingnya. Dipakai Dashboard dan Beranda. */
export async function loadVillas(date) {
  const list = await api('GET', '/api/property');
  if (list.status !== 200) return { bad: list.status };
  const running = list.data.properties.filter((u) => u.operationalOn <= date);
  const parts = await Promise.all(running.map(async (u) => {
    const base = `/api/property/${u.id}`;
    const [detail, money] = await Promise.all([api('GET', base), api('GET', `${base}/arus-kas`)]);
    const bad = [detail, money].find((p) => p.status !== 200);
    if (bad) return { bad };
    // Server membatasi 1200 hari sekali ambil, jadi rentang yang panjang dibagi.
    const spans = [];
    for (let from = [u.operationalOn, money.data.cash.startedOn || u.operationalOn].sort()[0]; from <= shift(date, 31); from = shift(from, 1100)) spans.push([from, [shift(from, 1100), shift(date, 32)].sort()[0]]);
    const stays = await Promise.all(spans.map(([from, to]) => api('GET', `${base}/booking?dari=${from}&sampai=${to}`)));
    const failed = stays.find((p) => p.status !== 200);
    if (failed) return { bad: failed };
    return { ...u, property: detail.data.property, cash: money.data.cash, bookings: [...new Map(stays.flatMap((p) => p.data.bookings).map((b) => [b.id, b])).values()] };
  }));
  const bad = parts.find((p) => p.bad);
  if (bad) return { bad: bad.bad.status };
  return { units: list.data.properties, villas: parts };
}
