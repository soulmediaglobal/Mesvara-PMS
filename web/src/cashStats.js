// Hitungan Pencatatan Arus Kas dan Intisari. Saldo pocket dihitung server di cash.go.
export const OWN = 'Kas Operasional Property';
export const PAYERS = [OWN, 'Manajemen']; // yang ditanggung pemilik memakai kategori sendiri
export const INVEST = 'belanja:Investasi';
/** Dana investasi pemilik, bukan deposit tamu. */
const isFund = (r) => r.kind.startsWith('titip') && r.category !== 'Deposit Tamu';

// Tiga jenis di form. Tiap kategori menentukan kind yang disimpan server. pocket false: uangnya tidak berpindah.
export const FLOWS = [
  { key: 'masuk', label: 'Uang masuk' },
  { key: 'keluar', label: 'Uang keluar' },
  { key: 'pindah', label: 'Pindah kas' },
];
export const MONEY_IN = [
  { key: 'bayar', label: 'Pembayaran tamu langsung', group: 'Penyewaan', kind: 'bayar', ownerSide: true },
  { key: 'setor', label: 'Setoran dari pemilik', group: 'Dari pemilik', kind: 'setor' },
  { key: 'titip:Investasi Awal', label: 'Investasi awal pemilik', group: 'Dari pemilik', kind: 'titip', category: 'Investasi Awal' },
  { key: 'titip:Investasi Tambahan', label: 'Tambahan investasi pemilik', group: 'Dari pemilik', kind: 'titip', category: 'Investasi Tambahan' },
  { key: 'titip:Deposit Tamu', label: 'Deposit tamu', group: 'Lainnya', kind: 'titip', category: 'Deposit Tamu' },
  { key: 'pakai:Deposit Tamu', label: 'Deposit tamu tidak dikembalikan', group: 'Lainnya', kind: 'titip_pakai', category: 'Deposit Tamu', pocket: false },
  { key: 'masuk', label: 'Pendapatan lain', group: 'Lainnya', kind: 'masuk', ownerSide: true },
];
export const MONEY_OUT = [
  { key: 'bagi:Pemilik', label: 'Bagi hasil ke pemilik', group: 'Ke pemilik', kind: 'bagi', category: 'Pemilik' },
  { key: 'balik:Dana Pemilik', label: 'Sisa investasi dikembalikan', group: 'Ke pemilik', kind: 'titip_kembali', category: 'Dana Pemilik' },
  { key: INVEST, label: 'Belanja dari investasi pemilik', group: 'Lainnya', kind: 'keluar', category: 'Lainnya', payer: 'Pemilik' },
  { key: 'bagi:Manajemen', label: 'Bagi hasil manajemen', group: 'Lainnya', kind: 'bagi', category: 'Manajemen' },
  { key: 'balik:Deposit Tamu', label: 'Deposit tamu dikembalikan', group: 'Lainnya', kind: 'titip_kembali', category: 'Deposit Tamu' },
  { key: 'pakai:Dana Pemilik', label: 'Dana pemilik sudah terpakai', old: true, group: 'Lainnya', kind: 'titip_pakai', category: 'Dana Pemilik', pocket: false },
];
/** Isian form untuk mengubah satu transaksi: jenis dan kategorinya. */
export function choiceOf(r) {
  if (['pindah', 'cair'].includes(r.kind)) return ['pindah', ''];
  if (r.kind === 'keluar') return ['keluar', r.payer === 'Pemilik' ? INVEST : `opex:${r.category}`];
  const found = [['masuk', MONEY_IN], ['keluar', MONEY_OUT]].map(([flow, list]) => [flow, list.find((c) => c.kind === r.kind && (!c.category || c.category === r.category))?.key]).find(([, key]) => key);
  return found ?? ['masuk', 'masuk'];
}

/** Nominal tanpa biaya yang ditambahkan. */
export const main = (r) => (r.feeAdded ? r.amount - r.fee : r.amount);
/** Biaya yang ditanggung property. Biaya yang dipotong dari pihak luar ditanggung penerimanya, dan biaya dana pemilik ditanggung pemilik. */
export function feeCost(r) {
  if (!r.fee || r.kind === 'cair' || isFund(r)) return 0;
  if (['pindah', 'masuk', 'bayar', 'titip', 'setor'].includes(r.kind)) return r.fee;
  return r.feeAdded && (r.kind !== 'keluar' || r.payer === OWN) ? r.fee : 0;
}
/** Sisa titipan. Dana pemilik juga berkurang oleh belanja yang ditanggung pemilik dari dompet manajemen. Sama dengan ownerMoney di cash.go. */
export function held({ rows, pockets }, category) {
  const funds = category === 'Dana Pemilik';
  const ours = new Set(pockets.filter((p) => p.party === 'manajemen').map((p) => p.id));
  return rows.reduce((n, r) => {
    if (r.kind === 'keluar') return funds && r.payer === 'Pemilik' && r.counted && ours.has(r.fromId) ? n - r.amount : n;
    if (funds ? !isFund(r) : !r.kind.startsWith('titip') || r.category !== category) return n;
    if (r.kind === 'titip') return n + r.amount - (funds ? r.fee : 0);
    return ['titip_kembali', 'titip_pakai'].includes(r.kind) ? n - main(r) : n;
  }, 0);
}
/** Biaya yang memakai kas property, tapi belum disebut dibayar dari pocket mana. */
export const lacksPocket = (r) => r.kind === 'keluar' && r.fromId === null && r.payer === OWN && !r.ownerSide;
export const lacksProof = (r) => r.kind === 'keluar' && !r.proof;

/** Pengaruh satu baris ke satu pocket, atau ke semua uang kalau pocket kosong. */
export function effect(r, pocket = null) {
  const received = r.amount - r.fee - r.cut;
  if (pocket !== null) return (r.toId === pocket ? received : 0) - (r.fromId === pocket ? r.amount : 0);
  return (r.toId !== null ? received : 0) - (r.fromId !== null ? r.amount : 0);
}

/** Persen pemilik di satu tanggal. PKS yang paling baru mulai yang dipakai. known false kalau tanggalnya di luar semua PKS. */
export function shareAt(shares, on) {
  const inside = shares.filter((s) => s.from <= on && on <= s.until).at(-1);
  const near = inside ?? shares.filter((s) => s.from <= on).at(-1) ?? shares[0];
  return { owner: near?.owner ?? null, known: !!inside };
}

/**
 * Ke mana pendapatan terbagi: gross = ota + opex + pemilik + manajemen. Yang tanggalnya belum tiba tidak dihitung.
 * Bagi hasil = (gross - ota - opex) x persen di PKS. Kalau hasilnya minus, belum ada yang dibagi.
 */
export function flowOf(rows, shares, otaOf) {
  const out = { gross: 0, ota: 0, opex: 0, result: 0, owner: 0, management: 0, unshared: 0, outside: false, noRate: 0, noProof: 0, categories: [], sources: [] };
  const categories = new Map();
  const sources = new Map();
  const source = (name, gross, cut) => {
    const s = sources.get(name) ?? { name, gross: 0, cut: 0 };
    s.gross += gross;
    s.cut += cut;
    sources.set(name, s);
  };
  let ownerPart = 0;
  for (const r of rows) {
    if (r.future) continue;
    let gross = 0;
    let ota = 0;
    let opex = 0;
    if (r.kind === 'booking') {
      gross = r.gross;
      ota = r.gross - r.amount;
      source(r.category, gross, ota);
      if (r.noRate) out.noRate++;
    } else if (r.kind === 'cair') {
      ota = r.cut + r.fee;
      source(otaOf(r.fromId), 0, ota);
    } else if (r.kind === 'bayar' || r.kind === 'kembali') {
      gross = r.kind === 'bayar' ? r.amount : -r.amount;
      source(r.category || 'Langsung', gross, 0);
    } else if (r.kind === 'masuk' || (r.kind === 'titip_pakai' && r.category === 'Deposit Tamu')) {
      gross = r.amount;
      source('Lainnya', gross, 0);
    } else if (r.kind === 'keluar' && r.payer === OWN) {
      opex = main(r);
      categories.set(r.category, (categories.get(r.category) ?? 0) + opex);
    }
    const fee = feeCost(r);
    if (fee) {
      opex += fee;
      categories.set('Biaya Transfer', (categories.get('Biaya Transfer') ?? 0) + fee);
    }
    if (lacksProof(r)) out.noProof++;
    if (!gross && !ota && !opex) continue;
    out.gross += gross;
    out.ota += ota;
    out.opex += opex;
    const share = shareAt(shares, r.doneOn);
    if (!share.known) out.outside = true;
    ownerPart += ((gross - ota - opex) * (share.owner ?? 0)) / 100;
  }
  out.result = out.gross - out.ota - out.opex;
  out.ownerPart = ownerPart;
  if (out.result > 0) {
    if (shares.length) {
      out.owner = Math.min(out.result, Math.max(0, Math.round(ownerPart)));
      out.management = out.result - out.owner;
    } else out.unshared = out.result;
  }
  out.categories = [...categories].map(([name, amount]) => ({ name, amount })).sort((a, b) => b.amount - a.amount);
  out.sources = [...sources.values()].filter((s) => s.gross || s.cut).sort((a, b) => b.gross - a.gross);
  return out;
}
/** Bagi hasil yang sudah dibayar, per penerima. */
export const sharedTo = (rows, name) => rows.reduce((n, r) => n + (r.kind === 'bagi' && r.category === name && !r.future ? main(r) : 0), 0);

/** Yang diterima (plus) atau dibayarkan (minus) pemilik dari uang villa ini, menurut satu transaksi. Investasi dan deposit tidak ikut. */
export function ownerMove(r) {
  if (r.kind === 'setor') return -r.amount;
  if (r.kind === 'bagi' && r.category === 'Pemilik') return r.ownerSide ? 0 : main(r); // catatan lama: dibayar dari uang yang sudah dipegang pemilik
  if (!r.ownerSide) return 0;
  if (r.kind === 'booking') return r.amount;
  if (['bayar', 'masuk', 'cair'].includes(r.kind)) return r.amount - r.fee - r.cut;
  return ['keluar', 'kembali', 'bagi'].includes(r.kind) ? -r.amount : 0;
}

/**
 * Tagihan ke pemilik sejak mulai pencatatan: yang dia terima, dikurangi haknya dan yang sudah dia setor. Minus berarti manajemen yang harus transfer.
 * Yang disetor menutup OPEX dulu, jadi yang belum lunas dianggap hak manajemen lebih dulu. null kalau pencatatan belum dimulai atau persen di PKS belum ada.
 */
export function dueOf(cash, otaOf) {
  if (!cash.startedOn || !cash.shares.length) return null;
  const rows = cash.rows.filter((r) => r.counted);
  const flow = flowOf(rows, cash.shares, otaOf);
  const sum = (test) => rows.reduce((n, r) => n + (test(r) ? ownerMove(r) : 0), 0);
  const minus = (test) => 0 - sum(test); // bukan -sum, supaya nol tidak jadi -0
  const settled = (r) => r.kind === 'setor' || (r.kind === 'bagi' && r.category === 'Manajemen');
  const ota = sum((r) => ['booking', 'cair'].includes(r.kind));
  const guests = sum((r) => ['bayar', 'masuk', 'kembali'].includes(r.kind));
  const shared = sum((r) => r.kind === 'bagi' && r.category === 'Pemilik');
  const spent = minus((r) => r.kind === 'keluar');
  const paid = minus(settled);
  const net = ota + guests + shared - spent - paid; // yang masih ada di pemilik
  const exact = cash.openingDue + net - flow.owner;
  const amount = Math.abs(exact) <= 1 ? 0 : exact; // selisih satu rupiah dari pembulatan persen dianggap lunas
  const management = Math.min(Math.max(0, amount), flow.management);

  // Umur: tagihan tiap bulan dilunasi berurutan, dari yang paling lama.
  const months = new Map();
  for (const r of rows) {
    const m = r.doneOn.slice(0, 7);
    months.set(m, [...(months.get(m) ?? []), r]);
  }
  const queue = cash.openingDue > 0 ? [[cash.startedOn, cash.openingDue]] : [];
  let credit = paid + Math.max(0, -cash.openingDue);
  for (const [, list] of [...months].sort(([a], [b]) => (a < b ? -1 : 1))) {
    const made = list.reduce((n, r) => n + (settled(r) ? 0 : ownerMove(r)), 0) - flowOf(list, cash.shares, otaOf).ownerPart;
    if (made > 0) queue.push([list.find((r) => ownerMove(r) > 0)?.doneOn ?? list[0].doneOn, made]);
    else credit -= made;
  }
  let since = '';
  for (const [on, n] of queue) {
    credit -= n;
    if (credit < -1) {
      since = on;
      break;
    }
  }
  return { amount, opening: cash.openingDue, ota, guests, shared, spent, paid, owner: flow.owner, net, management, opex: Math.max(0, amount) - management, earned: flow.management, since: amount > 0 ? since : '' };
}

/**
 * Arah satu transaksi dilihat dari sekumpulan dompet (mine, Set nomor dompet). OTA yang cair ke dompet manajemen berarti masuk,
 * dan antar dompet di dalam mine berarti pindah. 'lain': belum mengubah isi dompet itu.
 */
export function sideOf(r, mine) {
  const to = mine.has(r.toId);
  const from = mine.has(r.fromId);
  if (!r.counted || (!to && !from)) return 'lain';
  return to && from ? 'pindah' : to ? 'masuk' : 'keluar';
}
/** Perubahan isi dompet mine oleh satu transaksi. Harus sama dengan hitungan saldo di readCashBook (cash.go). */
export const deltaOf = (r, mine) => (r.counted ? (mine.has(r.toId) ? r.amount - r.fee - r.cut : 0) - (mine.has(r.fromId) ? r.amount : 0) : 0);

/** Total masuk dan keluar. Biaya pindah kas ikut keluar, jadi awal + masuk - keluar selalu sama dengan akhir. */
export function totalsOf(rows, mine) {
  const out = { masuk: 0, keluar: 0 };
  for (const r of rows) {
    const n = deltaOf(r, mine);
    if (sideOf(r, mine) === 'masuk') out.masuk += n;
    else out.keluar -= n;
  }
  return out;
}

const before = (on) => new Date(Date.parse(`${on}T00:00:00Z`) - 864e5).toISOString().slice(0, 10);
/** Isi dompet mine di akhir satu tanggal, dihitung mundur dari saldo hari ini. null kalau pencatatan belum dimulai. */
export function balanceAt(cash, mine, on) {
  if (!cash.startedOn || on < before(cash.startedOn)) return null;
  return cash.pockets.reduce((n, p) => n + (mine.has(p.id) ? p.balance : 0), 0) - cash.rows.reduce((n, r) => n + (r.doneOn > on ? deltaOf(r, mine) : 0), 0);
}
/** Posisi di awal dan akhir satu rentang. Akhirnya paling jauh hari ini, awalnya paling cepat saat pencatatan dimulai. */
export function positionOf(cash, mine, from, to) {
  if (!cash.startedOn || to < cash.startedOn || from > cash.today) return { open: null, close: null };
  return { open: balanceAt(cash, mine, before(from > cash.startedOn ? from : cash.startedOn)), close: balanceAt(cash, mine, to < cash.today ? to : cash.today) };
}

/** Perubahan investasi pemilik oleh satu transaksi, di luar investasi awal. Belanja pemilik tanpa dompet berarti dia membayar sendiri. */
export function investMove(r) {
  if (isFund(r)) return r.kind === 'titip' ? (r.category === 'Investasi Awal' ? 0 : r.amount) : r.kind === 'titip_kembali' ? -main(r) : 0;
  return r.kind === 'keluar' && r.payer === 'Pemilik' && r.fromId === null ? r.amount : 0;
}
/**
 * Modal pemilik: awal, tambahan setelah pencatatan dimulai, dan yang dikembalikan. Modal awal hanya dari satu sumber, supaya tidak dobel:
 * tahap 3 pendaftaran, lalu catatan di Profile, lalu "Investasi awal" di Arus Kas. Tahap 3 yang dipakai beberapa property dibagi lewat catatan di Profile.
 */
export function capitalOf(cash) {
  const rows = cash.rows.filter((r) => r.counted);
  const first = rows.filter((r) => r.kind === 'titip' && r.category === 'Investasi Awal');
  const mustSplit = cash.siblings > 0 && cash.capital > 0;
  const noted = cash.investments.reduce((n, i) => n + i.amount, 0);
  let [source, initial] = ['', null];
  if (cash.capital > 0 && !mustSplit) [source, initial] = ['tahap3', cash.capital];
  else if (cash.investments.length) [source, initial] = ['profile', noted];
  else if (first.length && !mustSplit) [source, initial] = ['kas', first.reduce((n, r) => n + r.amount, 0)];
  const later = rows.filter((r) => investMove(r) > 0);
  const added = later.reduce((n, r) => n + r.amount, 0);
  const returned = 0 - rows.reduce((n, r) => n + Math.min(0, investMove(r)), 0);
  return { rows, first, source, initial, mustSplit, noted, later, added, returned, total: (initial ?? 0) + added - returned };
}
/**
 * Balik modal pemilik sejak mulai pencatatan, per akhir bulan. Haknya sama dengan yang di dueOf, ditambah hak sebelum pencatatan.
 * invest null: investasi awalnya belum diketahui. bep: '' belum, 'awal' sebelum pencatatan, atau bulan tercapainya.
 */
export function returnOf(cash, otaOf) {
  if (!cash.startedOn || !cash.shares.length) return null;
  const { rows, first, source, initial, mustSplit } = capitalOf(cash);
  const opening = cash.openingShared ?? 0;
  const base = source === 'kas' ? 0 : initial; // yang dari Arus Kas masuk di bulan transaksinya
  const points = [{ month: '', earned: opening, invest: base }];
  for (let m = cash.startedOn.slice(0, 7); m <= cash.today.slice(0, 7); m = nextMonth(m)) {
    const upTo = rows.filter((r) => r.doneOn.slice(0, 7) <= m);
    const moved = upTo.reduce((n, r) => n + investMove(r) + (source === 'kas' && first.includes(r) ? r.amount : 0), 0);
    points.push({ month: m, earned: opening + flowOf(upTo, cash.shares, otaOf).owner, invest: base === null ? null : base + moved });
  }
  const { earned, invest } = points.at(-1);
  const back = (p) => p.invest > 0 && p.earned >= p.invest;
  let bep = '';
  if (invest !== null && back(points.at(-1))) {
    const at = points.findLastIndex((p) => !back(p)) + 1; // kalau sempat turun lagi, dihitung dari yang terakhir
    bep = points[at].month || 'awal';
  }
  return { points, earned, invest, source, mustSplit, bep, profit: invest === null ? null : earned - invest };
}
const nextMonth = (m) => (m.endsWith('-12') ? `${Number(m.slice(0, 4)) + 1}-01` : `${m.slice(0, 5)}${String(Number(m.slice(5)) + 1).padStart(2, '0')}`);
