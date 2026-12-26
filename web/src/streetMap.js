// Peta jalan untuk latar VillaMap. Dimuat terpisah, hanya saat Dashboard dibuka.
import { Map, setWorkerUrl } from 'maplibre-gl';
import workerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url';
import 'maplibre-gl/dist/maplibre-gl.css';
import { unflat } from './mapDiy.js';

// Gaya peta jalan dengan warna Mesvara. Datanya dari OpenFreeMap (skema OpenMapTiles, data OpenStreetMap).
const HOST = 'https://tiles.openfreemap.org';
const label = ['coalesce', ['get', 'name:id'], ['get', 'name:latin'], ['get', 'name']];
const grow = (...stops) => ['interpolate', ['exponential', 1.5], ['zoom'], ...stops];
const oneOf = (...list) => ['match', ['get', 'class'], list, true, false];
const base = (id, type, layer, paint, more = {}) => ({ id, type, source: 'peta', 'source-layer': layer, paint, ...more });
const road = (id, classes, color, width, minzoom = 0) => base(id, 'line', 'transportation', { 'line-color': color, 'line-width': width }, { minzoom, filter: oneOf(...classes), layout: { 'line-cap': 'round', 'line-join': 'round' } });
const text = (id, layer, filter, size, color, more = {}) => base(id, 'symbol', layer, { 'text-color': color, 'text-halo-color': '#10181a', 'text-halo-width': 1.4 }, { filter, ...more, layout: { 'text-field': label, 'text-font': ['Noto Sans Regular'], 'text-size': size, 'text-max-width': 8, ...more.layout } });

const STYLE = {
  version: 8,
  glyphs: `${HOST}/fonts/{fontstack}/{range}.pbf`,
  sources: { peta: { type: 'vector', url: `${HOST}/planet` } },
  layers: [
    { id: 'latar', type: 'background', paint: { 'background-color': '#172124' } },
    base('hijau', 'fill', 'landcover', { 'fill-color': '#1b2a28' }, { filter: oneOf('wood', 'grass') }),
    base('taman', 'fill', 'landuse', { 'fill-color': '#1c2d2a' }, { filter: oneOf('cemetery', 'pitch', 'stadium') }),
    base('air', 'fill', 'water', { 'fill-color': '#0e2430' }),
    base('sungai', 'line', 'waterway', { 'line-color': '#1f4352', 'line-width': grow(9, 0.6, 14, 1.6, 18, 5) }),
    base('bangunan', 'fill', 'building', { 'fill-color': '#212c2f', 'fill-outline-color': '#2b383b' }, { minzoom: 14 }),
    base('landasan', 'line', 'aeroway', { 'line-color': '#2d3a3d', 'line-width': grow(10, 1, 16, 24) }, { minzoom: 10, filter: ['==', ['geometry-type'], 'LineString'] }),
    road('gang', ['path', 'track'], '#2b383b', grow(14, 0.6, 18, 3), 14),
    road('jalan-kecil', ['minor', 'service'], '#37474a', grow(12, 0.5, 14, 1.4, 18, 11), 12),
    road('jalan-sedang', ['tertiary', 'secondary'], '#485a5c', grow(9, 0.5, 12, 1.4, 14, 3, 18, 16), 9),
    road('jalan-besar', ['primary', 'trunk', 'motorway'], '#6b6146', grow(6, 0.6, 11, 1.8, 14, 4, 18, 20), 6),
    road('rel', ['rail'], '#39464a', grow(10, 0.6, 16, 2), 10),
    base('batas', 'line', 'boundary', { 'line-color': '#55615f', 'line-width': 1, 'line-dasharray': [3, 2] }, { filter: ['all', ['<=', ['get', 'admin_level'], 6], ['!=', ['get', 'maritime'], 1]] }),
    text('nama-jalan', 'transportation_name', oneOf('primary', 'secondary', 'tertiary', 'trunk', 'motorway', 'minor'), 11, '#a09f93', { minzoom: 13, layout: { 'symbol-placement': 'line' } }),
    text('nama-desa', 'place', oneOf('village', 'suburb', 'quarter', 'neighbourhood', 'hamlet'), 11.5, '#8b9594', { minzoom: 11.5 }),
    text('nama-kota', 'place', oneOf('city', 'town'), 13, '#c3bfb1', { minzoom: 5 }),
  ],
};

setWorkerUrl(workerUrl);

// eye = { zoom, x, y } dari VillaMap. Satuan petanya sama dengan flat() di mapDiy.js.
const camera = (eye, width, height) => {
  const [x, y] = [(width / 2 - eye.x) / eye.zoom, (height / 2 - eye.y) / eye.zoom];
  return { center: unflat(x, y), zoom: Math.log2((eye.zoom * 1e4 * 360) / 512) };
};

// Gerakan jari dan mouse tetap diurus VillaMap, peta ini hanya mengikuti.
export function streets(box, eye, width, height, { ready, failed }) {
  let alive = true;
  let done = false;
  let drawn = false; // sudah ada potongan peta yang benar-benar datang
  const map = new Map({ container: box, style: STYLE, ...camera(eye, width, height), interactive: false, attributionControl: false, fadeDuration: 150, renderWorldCopies: false });
  const stop = () => {
    if (!alive) return;
    alive = false;
    clearTimeout(timer);
    map.remove();
  };
  const give = () => {
    if (!alive || done) return;
    stop();
    failed();
  };
  const timer = setTimeout(give, 15000);
  // Gagal sebelum pertama kali tampil: kembali ke gambar kecamatan. Sesudahnya, potongan yang gagal cukup dibiarkan kosong.
  map.on('error', (e) => e.sourceId && !e.tile && give());
  map.on('data', (e) => { if (e.dataType === 'source' && e.tile) drawn = true; });
  map.on('load', () => {
    if (!alive) return;
    if (!drawn) return give();
    done = true;
    clearTimeout(timer);
    ready();
  });
  return { follow: (next, w, h) => alive && map.jumpTo(camera(next, w, h)), resize: () => alive && map.resize(), stop };
}
