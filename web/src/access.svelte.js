// Hak akses akun yang sedang masuk, dikirim server (access.go). Hanya untuk menyusun tampilan, yang menjaga tetap server.
const now = $state({ map: {} });

export function setAccess(user) {
  now.map = user?.access ?? {};
}
/** Boleh dibuka, walau mungkin hanya sebagian isinya. */
export const sees = (area) => !!now.map[area];
/** Boleh dilihat lengkap. */
export const reads = (area) => ['lihat', 'ubah'].includes(now.map[area]);
export const edits = (area) => now.map[area] === 'ubah';
