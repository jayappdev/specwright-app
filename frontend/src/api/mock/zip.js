// @ts-nocheck: the browser preview's stand-in data is not type checked (jsconfig.json).
// A minimal zip writer (stored, no compression) for the preview's download.
const CRC_T = (() => {
  const t = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    t[n] = c >>> 0;
  }
  return t;
})();
const crc32 = (d) => {
  let c = 0xffffffff;
  for (let i = 0; i < d.length; i++) c = CRC_T[(c ^ d[i]) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
};
export function zipStore(entries) {
  const enc = new TextEncoder(),
    parts = [],
    central = [];
  let off = 0;
  const le = (n, b) => {
    const a = new Uint8Array(b);
    for (let i = 0; i < b; i++) a[i] = (n >>> (8 * i)) & 0xff;
    return a;
  };
  for (const e of entries) {
    const name = enc.encode(e.name),
      crc = crc32(e.data),
      sz = e.data.length;
    const head = [
      le(0x04034b50, 4),
      le(20, 2),
      le(0x0800, 2),
      le(0, 2),
      le(0, 2),
      le(0x21, 2),
      le(crc, 4),
      le(sz, 4),
      le(sz, 4),
      le(name.length, 2),
      le(0, 2),
      name,
    ];
    central.push([
      le(0x02014b50, 4),
      le(20, 2),
      le(20, 2),
      le(0x0800, 2),
      le(0, 2),
      le(0, 2),
      le(0x21, 2),
      le(crc, 4),
      le(sz, 4),
      le(sz, 4),
      le(name.length, 2),
      le(0, 2),
      le(0, 2),
      le(0, 2),
      le(0, 2),
      le(0, 4),
      le(off, 4),
      name,
    ]);
    parts.push(...head, e.data);
    off += head.reduce((n, a) => n + a.length, 0) + sz;
  }
  const cd = central.flat(),
    cdLen = cd.reduce((n, a) => n + a.length, 0);
  const all = [
    ...parts,
    ...cd,
    le(0x06054b50, 4),
    le(0, 2),
    le(0, 2),
    le(entries.length, 2),
    le(entries.length, 2),
    le(cdLen, 4),
    le(off, 4),
    le(0, 2),
  ];
  const out = new Uint8Array(all.reduce((n, a) => n + a.length, 0));
  let p = 0;
  for (const a of all) {
    out.set(a, p);
    p += a.length;
  }
  return out;
}
