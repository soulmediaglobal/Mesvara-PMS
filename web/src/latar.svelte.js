// Pilihan latar header Beranda. Disimpan di browser ini saja, per akun, jadi tidak mengubah tampilan orang lain.
import kawung from './assets/latar/kawung.webp';
import kawungSmall from './assets/latar/kawung-kecil.webp';
import kolam from './assets/latar/kolam.webp';
import kolamSmall from './assets/latar/kolam-kecil.webp';
import merapi from './assets/latar/merapi.webp';
import merapiSmall from './assets/latar/merapi-kecil.webp';
import ruang from './assets/latar/ruang.webp';
import ruangSmall from './assets/latar/ruang-kecil.webp';
import ukiran from './assets/latar/ukiran.webp';
import ukiranSmall from './assets/latar/ukiran-kecil.webp';

// at: bagian gambar yang tetap terlihat setelah dipotong jadi lebar.
export const BACKDROPS = [
  { key: 'kawung', label: 'Kawung', src: kawung, small: kawungSmall, at: '60% 46%' },
  { key: 'merapi', label: 'Senja Merapi', src: merapi, small: merapiSmall, at: '65% 58%' },
  { key: 'ukiran', label: 'Ukiran Jati', src: ukiran, small: ukiranSmall, at: '60% 34%' },
  { key: 'kolam', label: 'Kolam Malam', src: kolam, small: kolamSmall, at: '65% 24%' },
  { key: 'ruang', label: 'Ruang Tamu', src: ruang, small: ruangSmall, at: '65% 38%' },
];

const state = $state({ key: BACKDROPS[0].key });
const slot = (userId) => `latar-beranda-${userId}`;
export const backdrop = () => BACKDROPS.find((b) => b.key === state.key) ?? BACKDROPS[0];
export function loadBackdrop(userId) {
  try {
    state.key = localStorage.getItem(slot(userId)) ?? BACKDROPS[0].key;
  } catch {
    // penyimpanan browser ditutup: pakai yang pertama
  }
}
export function setBackdrop(userId, key) {
  state.key = key;
  try {
    localStorage.setItem(slot(userId), key);
  } catch {
    // tetap berganti, hanya tidak diingat
  }
}
