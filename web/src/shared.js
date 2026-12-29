// Dipakai bersama oleh Dashboard dan halaman Pendaftaran Property.
export const page = {
  unsaved: false, // ada isian yang belum disimpan
  flash: '', // pesan yang dibawa ke halaman berikutnya
  jump: '', // bagian yang dituju di halaman berikutnya
  payFor: null, // booking yang mau dicatat pembayarannya di Pencatatan Arus Kas
};

/** true kalau halaman boleh ditinggalkan. */
export function canLeave() {
  return !page.unsaved || confirm('Isian belum disimpan. Tinggalkan halaman ini?');
}

export async function api(method, path, body) {
  let res;
  try {
    res = await fetch(path, {
      method,
      headers: body && { 'Content-Type': 'application/json' },
      body: body && JSON.stringify(body),
    });
  } catch {
    return { status: 0, data: {} };
  }
  return { status: res.status, data: await res.json().catch(() => ({})) };
}

export function problem(status) {
  if (status === 0) return 'Server tidak terjangkau. Pastikan sistem masih menyala, lalu coba lagi.';
  if (status === 401) return 'Sesi sudah berakhir. Buka tab baru dan masuk lagi, lalu kembali ke sini.';
  return 'Ada gangguan di server. Coba lagi.';
}

export const thousands = new Intl.NumberFormat('id-ID');
export const rupiah = new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 });

/** Membaca angka bulat dari isian dan merapikannya jadi 1.500.000. Kosong menjadi null. */
export function readNumber(input) {
  // "150.000,00" yang ditempel dibaca 150000, bukan 15000000.
  const value = Number(input.value.replace(/,\d{0,2}$/, '').replace(/\D/g, '').slice(0, 12)) || null;
  input.value = value === null ? '' : thousands.format(value);
  return value;
}

const dayFormat = new Intl.DateTimeFormat('id-ID', { timeZone: 'Asia/Jakarta', day: 'numeric', month: 'short', year: 'numeric' });
const minuteFormat = new Intl.DateTimeFormat('id-ID', { timeZone: 'Asia/Jakarta', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
export const day = (value) => dayFormat.format(new Date(value));
export const minute = (value) => minuteFormat.format(new Date(value));

export const today = () => new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Jakarta' }).format(new Date());

/** "Condongcatur, Depok, Sleman" dari kode wilayah. Provinsi hanya disebut kalau belum ada yang lebih kecil. */
export function placeName(wilayah, code) {
  const names = new Map(wilayah.map((w) => [w.code, w.name]));
  const parts = code.split('.');
  return parts.slice(1).map((_, i) => names.get(parts.slice(0, i + 2).join('.'))).reverse().join(', ') || names.get(code) || '';
}
export const operationalStatus = (on) => `${on > today() ? 'Dijadwalkan mulai' : 'Beroperasi sejak'} ${day(on)}`;

/** Pengingat PKS: mulai 30 hari sebelum berakhir, dan setelah lewat. Kosong kalau belum perlu. */
export function agreementNotice(ends) {
  if (!ends) return '';
  const left = Math.round((new Date(ends) - new Date(today())) / 86400000);
  if (left < 0) return `PKS sudah berakhir ${day(ends)}`;
  if (left === 0) return 'PKS berakhir hari ini';
  return left <= 30 ? `PKS berakhir ${left} hari lagi, ${day(ends)}` : '';
}

// Yang boleh ditandai "Belum ada" untuk property yang sudah berjalan. Kunci dan tahapnya sama dengan absentGroups di running.go.
export const ABSENT = [
  { key: 'visit', stage: 2, label: 'Tanggal dan peserta visit' },
  { key: 'photos', stage: 2, label: 'Foto visit' },
  { key: 'share', stage: 2, label: 'Hasil negosiasi' },
  { key: 'estimate', stage: 3, label: 'Estimasi modal awal' },
  { key: 'documents', stage: 4, label: 'Dokumen PKS' },
  { key: 'signed', stage: 4, label: 'Tanggal dan jam tanda tangan' },
  { key: 'tasks', stage: 5, label: 'Checklist kegiatan' },
];
export const absentOf = (villa, stage) => ABSENT.filter((g) => g.stage === stage && villa.absent.includes(g.key)).map((g) => g.key);

// Nama dan urutan tahap dari Ray. Ikon jabat tangan dari Lucide (lisensi ISC).
export const STAGES = [
  { label: 'Permintaan pengelolaan', icon: 'M3 9v11h18V9M3 9l9 6 9-6M12 2v7M9.5 6.5 12 9l2.5-2.5' },
  { label: 'Visit/Negosiasi', icon: 'm11 17 2 2a1 1 0 1 0 3-3m-2-2 2.5 2.5a1 1 0 1 0 3-3l-3.88-3.88a3 3 0 0 0-4.24 0l-.88.88a1 1 0 1 1-3-3l2.81-2.81a5.79 5.79 0 0 1 7.06-.87l.47.28a2 2 0 0 0 1.42.25L21 4m0-1 1 11h-2M3 3 2 14l6.5 6.5a1 1 0 1 0 3-3M3 4h8' },
  { label: 'Proposal Modal Awal', icon: 'M11 21H5V3h9l4 4v3.5M14 3v4h4M8.5 9h3M8.5 13H11M21 17a4 4 0 1 1-8 0 4 4 0 0 1 8 0M17 15.6v2.8' },
  { label: 'Penandatanganan PKS', icon: 'm14.5 3.5 4 4L9 17l-5 1 1-5zM12.3 5.7l4 4M12 20.5c1.4-2 2.4-2 3.4-.6s2.2 1.2 4.6-.9' },
  { label: 'Persiapan Operasional', icon: 'M9 4H5v17h14V4h-4M9 2.5h6v3H9zM8 11l1 1 2-2M13.5 11H16M8 16l1 1 2-2M13.5 16H16' },
  { label: 'Pengelolaan (LIVE)', icon: 'm3 12.5 9-6.5 9 6.5M5.5 11v10h13V11M10 21v-5h4v5M12 1.5V3M5 3.5l1 1.2M19 3.5l-1 1.2' },
];

/** Pesan untuk form yang ditolak server. errors berisi pesan per isian. */
export function explain(status, data) {
  if (status === 422) return { failure: data.fields.form ?? 'Belum tersimpan. Periksa isian yang ditandai.', stale: false, errors: data.fields };
  if (status === 409 || status === 404) return { failure: 'Data ini sudah diubah dari tempat lain.', stale: true, errors: {} };
  return { failure: problem(status), stale: false, errors: {} };
}

export const RENT_MODES = [
  { key: 'utuh', label: 'Utuh', about: 'Satu property disewa sekaligus.' },
  { key: 'kamar', label: 'Per kamar', about: 'Tiap kamar disewa sendiri.' },
  { key: 'dua', label: 'Dua-duanya', about: 'Bisa disewa utuh atau per kamar. Satu kamar terisi, sewa utuh tertutup di tanggal itu.' },
];
export const PRICES = [
  { key: 'weekday', label: 'Weekday', main: true },
  { key: 'weekend', label: 'Weekend', main: true },
  { key: 'weekly', label: 'Mingguan' },
  { key: 'monthly', label: 'Bulanan' },
  { key: 'yearly', label: 'Tahunan' },
];
export const OTA_PRICES = [
  { key: 'setWeekday', base: 'weekday', label: 'Weekday' },
  { key: 'setWeekend', base: 'weekend', label: 'Weekend' },
];
// Komisi disimpan sebagai seperseratus persen: 1750 berarti 17,5%.
/** Perkiraan uang bersih setelah dipotong komisi. */
export const otaNet = (price, commission) => Math.floor((price * (10000 - commission)) / 10000);
/** "Naik 10% dari base price", atau pembanding lain lewat name. Persennya paling banyak satu angka di belakang koma. */
export function compareBase(price, base, name = 'base price') {
  if (price === base) return `Sama dengan ${name}`;
  const diff = Math.round((Math.abs(price - base) / base) * 1000) / 10;
  return `${price > base ? 'Naik' : 'Turun'} ${diff ? String(diff).replace('.', ',') : 'kurang dari 0,1'}% dari ${name}`;
}
export const percent = (commission) => String(commission / 100).replace('.', ',');
/** "17,5" menjadi 1750. Kosong menjadi null, yang tidak terbaca menjadi undefined. */
export function readPercent(text) {
  const value = text.trim().replace('%', '').replace(',', '.').trim();
  if (!value) return null;
  return /^\d{1,2}(\.\d{1,2})?$/.test(value) ? Math.round(Number(value) * 100) : undefined;
}
/** Yang disewakan sesuai cara sewa, lengkap dengan base price-nya. roomId null berarti utuh. */
export function priceRows(property) {
  const rows = [];
  if (['utuh', 'dua'].includes(property.rentMode)) rows.push({ roomId: null, name: 'Utuh' });
  if (['kamar', 'dua'].includes(property.rentMode))
    rows.push(...property.roomList.filter((r) => r.kind === 'Kamar Tidur').map((r) => ({ roomId: r.id, name: r.name, photo: r.photos[0] })));
  return rows.map((row) => {
    const found = property.prices.find((p) => p.roomId === row.roomId);
    return { ...row, ...Object.fromEntries(PRICES.map((p) => [p.key, found?.[p.key] ?? null])) };
  });
}

/** Yang masih kurang dari satu ruangan. Fasilitas boleh kosong. Hasil kosong berarti lengkap. */
export const roomLack = (r) => (r.photos.length ? '' : 'Belum ada foto');
export const roomKind = (r) => (r.subkind ? `${r.kind}, ${r.subkind}` : r.kind);

// Tugas yang sebaiknya selalu ada di tim pengelola.
export const TEAM_ROLES = ['PIC Utama', 'Cleaning Service'];

// Menu Karyawan. Status sama dengan employeeStatuses di employee.go.
export const EMPLOYEE_STATUSES = [
  { key: 'Tetap', about: 'gaji bulanan' },
  { key: 'Kontrak', about: 'ada tanggal berakhir' },
  { key: 'Harian', about: 'dibayar per kunjungan' },
  { key: 'Vendor', about: 'usaha dari luar' },
];

/** Yang masih kurang di tab Profile. Deposit, email, alamat orang, dan listing OTA boleh kosong. */
export function profileLack({ info, profile: { people: p, place, accounts } }) {
  return [
    ['Nama pemilik', p.ownerName], ['Nomor HP pemilik', p.ownerPhone],
    ['Nama pengelola', p.managerSame || p.managerName], ['Nomor HP pengelola', p.managerSame || p.managerPhone],
    ['Rekening utama', accounts.some((a) => a.main)],
    ['Lokasi', place.wilayah.split('.').length === 4], ['Alamat property', place.address], ['Link Google Maps', place.mapUrl],
    ['Jenis', place.kind], ['Jumlah kamar', place.rooms], ['Kapasitas tamu', info.capacity],
    ['Jam check-in', info.checkIn], ['Jam check-out', info.checkOut], ['Nomor HP admin', info.adminPhone], ['Aturan rumah', info.rules],
  ].filter(([, filled]) => !filled).map(([name]) => name);
}

// Rekrutmen. Ikon digambar dengan gaya yang sama dengan STAGES.
export const RECRUIT_STAGES = [
  { label: 'Lamaran Masuk', icon: 'M14 3H6v18h12V7zM14 3v4h4M9 12h6M9 16h4' },
  { label: 'Interview', icon: 'M4 5h12v8H9l-3 3v-3H4zM19 9h1.5v8H19v3l-3-3h-5v-1' },
  { label: 'Penawaran', icon: 'M3 7h18v11H3zM12 15a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5M6 10v5M18 10v5' },
  { label: 'Dokumen dan Kontrak', icon: 'm14.5 3.5 4 4L9 17l-5 1 1-5zM12.3 5.7l4 4M12 20.5c1.4-2 2.4-2 3.4-.6s2.2 1.2 4.6-.9' },
  { label: 'Onboarding', icon: 'M9 4H5v17h14V4h-4M9 2.5h6v3H9zM8 11l1 1 2-2M13.5 11H16M8 16l1 1 2-2M13.5 16H16' },
  { label: 'Aktif', icon: 'M10 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7M3.5 20a6.5 6.5 0 0 1 11-4.7M15 18l2 2 4-4' },
];
export const OUTCOMES = ['Tidak lolos', 'Mengundurkan diri', 'Simpan untuk nanti'];
export const APPLY_SOURCES = ['Instagram', 'WhatsApp', 'Referensi karyawan', 'Situs lowongan', 'Datang langsung'];
/** Harian dan Vendor tidak perlu interview dan onboarding. Sama dengan short di candidate.go. */
export const recruitSkip = (status) => (['Harian', 'Vendor'].includes(status) ? [2, 5] : []);
/** Keterangan "Owner Mesvara" untuk pilihan orang, dari daftar namanya. */
export const ownerNotes = (names) => Object.fromEntries(names.map((name) => [name, 'Owner Mesvara']));
/** Yang masih kurang di satu tahap. Aturannya sama dengan lack di candidate.go. */
export function candidateLack(c, stage) {
  const list = {
    1: [['nama', c.name.trim()], ['nomor HP', c.phone.trim()], ['posisi', c.positionId], ['status kerja', c.status]],
    2: [['tanggal interview', c.interviewOn], ['hasil interview "Lolos"', c.interviewResult === 'Lolos']],
    3: [['gaji atau tarif', c.pay], ['satuannya', c.payPer], ['tanggal mulai kerja', c.startOn], ['jawaban kandidat "Setuju"', c.answer === 'Setuju']],
    4: [['KTP', c.ktp.length], ['kontrak bertanda tangan', c.contract.length],
      ...(c.status === 'Kontrak' ? [['tanggal mulai kontrak', c.contractFrom], ['tanggal berakhir kontrak', c.contractUntil]] : [])],
    5: [['minimal satu kegiatan', c.tasks.length], ['kegiatan yang belum selesai', c.tasks.every((t) => t.done)]],
  }[stage] ?? [];
  return list.filter(([, ok]) => !ok).map(([name]) => name);
}
/** Tanggal yang sama beberapa bulan sesudahnya, untuk mengingatkan batas kontrak dan masa percobaan. */
export function addMonths(date, months) {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCMonth(d.getUTCMonth() + months);
  return d.toISOString().slice(0, 10);
}

/** Pilihan dari Konfigurasi (jenis property, provider internet): yang aktif, dan yang sudah tersimpan di property itu walau sudah dinonaktifkan di Konfigurasi. */
export const activeChoices = (list, saved) => list.filter((k) => k.active || k.id === saved).map((k) => ({ id: k.id, label: k.active ? k.name : `${k.name} (Nonaktif)` }));

/** Data karyawan yang belum diisi, dengan tab tempat mengisinya. Bagian yang tidak boleh dibuka akun ini tidak ikut. */
export const employeeGaps = (e, sees) => [
  ['Foto profil', '', e.photo], ['Nomor HP', 'profile', e.phone], ['Alamat', 'profile', e.address], ['Kontak darurat', 'profile', e.emergencyPhone],
  ...(e.owner ? [] : [['Posisi', 'profile', e.position], ['Status kerja', 'profile', e.status], ['Tanggal masuk', 'profile', e.joinedOn],
    ...(e.status === 'Kontrak' ? [['Tanggal berakhir kontrak', 'profile', e.contractUntil]] : []),
    ['KTP', 'dokumen', e.hasKtp], ['Kontrak bertanda tangan', 'dokumen', e.hasContract], ['Gaji atau tarif', 'gaji', e.hasPay], ['Rekening gaji', 'gaji', e.hasAccount]]),
].filter(([, to, filled]) => !filled && (!['dokumen', 'gaji'].includes(to) || sees(to)));
