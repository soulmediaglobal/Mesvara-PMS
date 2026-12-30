// Absen akun yang sedang masuk. Jam dan aturannya dari server (attendance.go).
import { api, problem } from './shared.js';

export const absen = $state({ data: null, error: '', offset: 0, allowed: false });

/** Jam server sekarang, dihitung dari selisihnya dengan jam perangkat ini. */
export const serverNow = () => new Date(Date.now() + absen.offset);

export function useAbsen(data) {
  absen.data = data;
  absen.offset = Date.parse(data.now) - Date.now();
  absen.error = '';
}
export async function loadAbsen() {
  const { status, data } = await api('GET', '/api/me/absen');
  if (status === 200) useAbsen(data);
  else absen.error = problem(status);
}

export const duration = (minutes) => { const n = Math.max(0, Math.round(minutes)); return `${n >= 60 ? `${Math.floor(n / 60)} jam ` : ''}${n % 60} menit`; };
export const between = (a, b) => (Date.parse(b) - Date.parse(a)) / 60000;
export const meters = (n) => (n < 1000 ? `${n} m` : `${(n / 1000).toLocaleString('id-ID', { maximumFractionDigits: 1 })} km`);

export const photo = (mark) => `/api/me/absen/${mark.id}/foto`;
export const map = (lat, lng) => `https://www.google.com/maps?q=${lat},${lng}`;

export const letter = (status) => `/api/me/absen/${status.id}/surat`;
export const STATUS = { sakit: 'Sakit', izin: 'Izin', cuti: 'Cuti', libur: 'Libur' };

/** Hal yang perlu dilihat Admin dari satu absen. Kosong berarti wajar. */
export function flags(mark) {
  if (!mark) return [];
  return [
    mark.outside && `Di luar lokasi, ${meters(mark.distance)} dari ${mark.place}`,
    mark.vague && `GPS kurang akurat, bisa meleset ${meters(mark.accuracy)}`,
    mark.clockOff && `Jam HP lebih ${mark.clockOff > 0 ? 'cepat' : 'lambat'} ${duration(Math.abs(mark.clockOff))}`,
  ].filter(Boolean);
}

// Izin kamera dan lokasi. Yang memutuskan browser, jadi di sini hanya bertanya dan membaca jawabannya.
export async function openCamera() {
  if (!navigator.mediaDevices?.getUserMedia) throw Object.assign(new Error(), { name: 'Insecure' });
  return navigator.mediaDevices.getUserMedia({ audio: false, video: { facingMode: 'user', width: { ideal: 1280 }, height: { ideal: 960 } } });
}
export const cameraProblem = (e) =>
  ({ NotAllowedError: 'Izin kamera ditolak.', SecurityError: 'Izin kamera ditolak.', NotFoundError: 'Perangkat ini tidak punya kamera. Absen dari HP.', Insecure: 'Kamera hanya bisa dipakai lewat alamat https.',
    NotReadableError: 'Kamera sedang dipakai aplikasi lain. Tutup dulu, lalu coba lagi.' })[e?.name] ?? 'Kamera belum bisa dibuka. Coba lagi.';
export const locationProblem = (e) =>
  ({ 1: 'Izin lokasi ditolak.', 2: 'Lokasi belum terbaca. Nyalakan GPS atau layanan lokasi, lalu coba lagi.', 3: 'Lokasi terlalu lama terbaca. Coba lagi di tempat yang lebih terbuka.' })[e?.code] ?? 'Lokasi belum bisa dibaca di browser ini.';

const locate = () => new Promise((resolve, reject) => {
  if (!navigator.geolocation) return reject(new Error());
  navigator.geolocation.getCurrentPosition(resolve, reject, { enableHighAccuracy: true, timeout: 20000, maximumAge: 60000 });
});
const KEY = 'absen-izin'; // Safari tidak selalu mengingat izinnya, jadi diingat selama tab ini terbuka
const remembered = () => { try { return sessionStorage.getItem(KEY) === 'ya'; } catch { return false; } };

/** Memeriksa izin tanpa memunculkan pertanyaan. */
export async function checkPermits() {
  const states = await Promise.all(['camera', 'geolocation'].map((name) => navigator.permissions?.query({ name }).then((p) => p.state, () => 'prompt') ?? 'prompt'));
  absen.allowed = states.every((s) => s === 'granted') || (remembered() && !states.includes('denied'));
}
/** Meminta izin. Hasilnya pesan per izin, kosong berarti sudah diizinkan. */
export async function askPermits() {
  const camera = await openCamera().then((stream) => { stream.getTracks().forEach((t) => t.stop()); return ''; }, cameraProblem);
  const location = await locate().then(() => '', locationProblem);
  if (!camera && !location) {
    try { sessionStorage.setItem(KEY, 'ya'); } catch { /* tanpa penyimpanan pun tetap jalan sampai halaman dimuat ulang */ }
    absen.allowed = true;
  }
  return { camera, location };
}
