/**
 * Pure TypeScript ISO/IEC 18004 QR Code encoder (Byte mode, Versions 1–20, ECC Level M & L).
 * Runs 100% client-side with zero external network calls so sensitive QRIS payloads never
 * leave the browser.
 */

type EcLevel = "L" | "M";

type VersionSpec = {
  version: number;
  ecCodewordsPerBlock: number;
  blocks1: number;
  dataPerBlock1: number;
  blocks2: number;
  dataPerBlock2: number;
};

// ISO/IEC 18004 Table 9 — ECC Level M (Versions 1–20)
const VERSION_SPECS_M: readonly VersionSpec[] = [
  { version: 1, ecCodewordsPerBlock: 10, blocks1: 1, dataPerBlock1: 16, blocks2: 0, dataPerBlock2: 0 },
  { version: 2, ecCodewordsPerBlock: 16, blocks1: 1, dataPerBlock1: 28, blocks2: 0, dataPerBlock2: 0 },
  { version: 3, ecCodewordsPerBlock: 26, blocks1: 1, dataPerBlock1: 44, blocks2: 0, dataPerBlock2: 0 },
  { version: 4, ecCodewordsPerBlock: 18, blocks1: 2, dataPerBlock1: 32, blocks2: 0, dataPerBlock2: 0 },
  { version: 5, ecCodewordsPerBlock: 24, blocks1: 2, dataPerBlock1: 43, blocks2: 0, dataPerBlock2: 0 },
  { version: 6, ecCodewordsPerBlock: 16, blocks1: 4, dataPerBlock1: 27, blocks2: 0, dataPerBlock2: 0 },
  { version: 7, ecCodewordsPerBlock: 18, blocks1: 4, dataPerBlock1: 31, blocks2: 0, dataPerBlock2: 0 },
  { version: 8, ecCodewordsPerBlock: 22, blocks1: 2, dataPerBlock1: 38, blocks2: 2, dataPerBlock2: 39 },
  { version: 9, ecCodewordsPerBlock: 22, blocks1: 3, dataPerBlock1: 36, blocks2: 2, dataPerBlock2: 37 },
  { version: 10, ecCodewordsPerBlock: 26, blocks1: 4, dataPerBlock1: 43, blocks2: 1, dataPerBlock2: 44 },
  { version: 11, ecCodewordsPerBlock: 30, blocks1: 1, dataPerBlock1: 50, blocks2: 4, dataPerBlock2: 51 },
  { version: 12, ecCodewordsPerBlock: 22, blocks1: 6, dataPerBlock1: 36, blocks2: 2, dataPerBlock2: 37 },
  { version: 13, ecCodewordsPerBlock: 22, blocks1: 8, dataPerBlock1: 37, blocks2: 1, dataPerBlock2: 38 },
  { version: 14, ecCodewordsPerBlock: 24, blocks1: 4, dataPerBlock1: 40, blocks2: 5, dataPerBlock2: 41 },
  { version: 15, ecCodewordsPerBlock: 24, blocks1: 5, dataPerBlock1: 41, blocks2: 5, dataPerBlock2: 42 },
  { version: 16, ecCodewordsPerBlock: 28, blocks1: 7, dataPerBlock1: 45, blocks2: 3, dataPerBlock2: 46 },
  { version: 17, ecCodewordsPerBlock: 28, blocks1: 10, dataPerBlock1: 46, blocks2: 1, dataPerBlock2: 47 },
  { version: 18, ecCodewordsPerBlock: 26, blocks1: 9, dataPerBlock1: 43, blocks2: 4, dataPerBlock2: 44 },
  { version: 19, ecCodewordsPerBlock: 26, blocks1: 3, dataPerBlock1: 44, blocks2: 11, dataPerBlock2: 45 },
  { version: 20, ecCodewordsPerBlock: 26, blocks1: 3, dataPerBlock1: 41, blocks2: 13, dataPerBlock2: 42 },
];

// ISO/IEC 18004 Table 9 — ECC Level L (Versions 1–20, fallback for extra-long payloads)
const VERSION_SPECS_L: readonly VersionSpec[] = [
  { version: 1, ecCodewordsPerBlock: 7, blocks1: 1, dataPerBlock1: 19, blocks2: 0, dataPerBlock2: 0 },
  { version: 2, ecCodewordsPerBlock: 10, blocks1: 1, dataPerBlock1: 34, blocks2: 0, dataPerBlock2: 0 },
  { version: 3, ecCodewordsPerBlock: 15, blocks1: 1, dataPerBlock1: 55, blocks2: 0, dataPerBlock2: 0 },
  { version: 4, ecCodewordsPerBlock: 20, blocks1: 1, dataPerBlock1: 80, blocks2: 0, dataPerBlock2: 0 },
  { version: 5, ecCodewordsPerBlock: 26, blocks1: 1, dataPerBlock1: 108, blocks2: 0, dataPerBlock2: 0 },
  { version: 6, ecCodewordsPerBlock: 18, blocks1: 2, dataPerBlock1: 68, blocks2: 0, dataPerBlock2: 0 },
  { version: 7, ecCodewordsPerBlock: 20, blocks1: 2, dataPerBlock1: 78, blocks2: 0, dataPerBlock2: 0 },
  { version: 8, ecCodewordsPerBlock: 24, blocks1: 2, dataPerBlock1: 97, blocks2: 0, dataPerBlock2: 0 },
  { version: 9, ecCodewordsPerBlock: 30, blocks1: 2, dataPerBlock1: 116, blocks2: 0, dataPerBlock2: 0 },
  { version: 10, ecCodewordsPerBlock: 18, blocks1: 2, dataPerBlock1: 68, blocks2: 2, dataPerBlock2: 69 },
  { version: 11, ecCodewordsPerBlock: 20, blocks1: 4, dataPerBlock1: 81, blocks2: 0, dataPerBlock2: 0 },
  { version: 12, ecCodewordsPerBlock: 24, blocks1: 2, dataPerBlock1: 92, blocks2: 2, dataPerBlock2: 93 },
  { version: 13, ecCodewordsPerBlock: 26, blocks1: 4, dataPerBlock1: 107, blocks2: 0, dataPerBlock2: 0 },
  { version: 14, ecCodewordsPerBlock: 30, blocks1: 3, dataPerBlock1: 115, blocks2: 1, dataPerBlock2: 116 },
  { version: 15, ecCodewordsPerBlock: 22, blocks1: 5, dataPerBlock1: 87, blocks2: 1, dataPerBlock2: 88 },
  { version: 16, ecCodewordsPerBlock: 24, blocks1: 5, dataPerBlock1: 98, blocks2: 1, dataPerBlock2: 99 },
  { version: 17, ecCodewordsPerBlock: 28, blocks1: 1, dataPerBlock1: 107, blocks2: 5, dataPerBlock2: 108 },
  { version: 18, ecCodewordsPerBlock: 30, blocks1: 5, dataPerBlock1: 120, blocks2: 1, dataPerBlock2: 121 },
  { version: 19, ecCodewordsPerBlock: 28, blocks1: 3, dataPerBlock1: 113, blocks2: 4, dataPerBlock2: 114 },
  { version: 20, ecCodewordsPerBlock: 28, blocks1: 3, dataPerBlock1: 107, blocks2: 5, dataPerBlock2: 108 },
];

// ISO/IEC 18004 Annex E — Alignment pattern center coordinates (index = version)
const ALIGNMENT_CENTERS: readonly (readonly number[])[] = [
  [],
  [],
  [6, 18],
  [6, 22],
  [6, 26],
  [6, 30],
  [6, 34],
  [6, 22, 38],
  [6, 24, 42],
  [6, 26, 46],
  [6, 28, 50],
  [6, 30, 54],
  [6, 32, 58],
  [6, 34, 62],
  [6, 26, 46, 66],
  [6, 26, 48, 70],
  [6, 26, 50, 74],
  [6, 30, 54, 78],
  [6, 30, 56, 82],
  [6, 30, 58, 86],
  [6, 34, 62, 90],
];

// GF(256) log/exp tables with primitive polynomial 0x11d
const GF_EXP = new Uint8Array(512);
const GF_LOG = new Uint8Array(256);
(() => {
  let x = 1;
  for (let i = 0; i < 255; i++) {
    GF_EXP[i] = x;
    GF_LOG[x] = i;
    x <<= 1;
    if (x & 0x100) x ^= 0x11d;
  }
  for (let i = 255; i < 512; i++) {
    GF_EXP[i] = GF_EXP[i - 255];
  }
})();

function gfMul(a: number, b: number): number {
  if (a === 0 || b === 0) return 0;
  return GF_EXP[GF_LOG[a] + GF_LOG[b]];
}

function rsGeneratorPoly(degree: number): Uint8Array {
  let poly = new Uint8Array([1]);
  for (let i = 0; i < degree; i++) {
    const next = new Uint8Array(poly.length + 1);
    const factor = GF_EXP[i];
    for (let j = 0; j < poly.length; j++) {
      next[j] ^= poly[j];
      next[j + 1] ^= gfMul(poly[j], factor);
    }
    poly = next;
  }
  return poly;
}

function rsRemainder(data: Uint8Array, ecCount: number): Uint8Array {
  const gen = rsGeneratorPoly(ecCount);
  const rem = new Uint8Array(ecCount);
  for (let i = 0; i < data.length; i++) {
    const factor = data[i] ^ rem[0];
    rem.copyWithin(0, 1);
    rem[ecCount - 1] = 0;
    if (factor !== 0) {
      for (let j = 0; j < ecCount; j++) {
        rem[j] ^= gfMul(gen[j + 1], factor);
      }
    }
  }
  return rem;
}

function totalDataCapacity(spec: VersionSpec): number {
  return spec.blocks1 * spec.dataPerBlock1 + spec.blocks2 * spec.dataPerBlock2;
}

function selectSpec(byteLen: number): { spec: VersionSpec; level: EcLevel } | null {
  for (const spec of VERSION_SPECS_M) {
    const countBits = spec.version <= 9 ? 8 : 16;
    const neededBits = 4 + countBits + byteLen * 8;
    if (neededBits <= totalDataCapacity(spec) * 8) {
      return { spec, level: "M" };
    }
  }
  for (const spec of VERSION_SPECS_L) {
    const countBits = spec.version <= 9 ? 8 : 16;
    const neededBits = 4 + countBits + byteLen * 8;
    if (neededBits <= totalDataCapacity(spec) * 8) {
      return { spec, level: "L" };
    }
  }
  return null;
}

function buildCodewords(bytes: Uint8Array, spec: VersionSpec): Uint8Array {
  const dataCap = totalDataCapacity(spec);
  const bitBuf: number[] = [];
  const pushBits = (val: number, len: number) => {
    for (let i = len - 1; i >= 0; i--) {
      bitBuf.push((val >>> i) & 1);
    }
  };

  // Byte mode indicator = 0100
  pushBits(0b0100, 4);
  pushBits(bytes.length, spec.version <= 9 ? 8 : 16);
  for (let i = 0; i < bytes.length; i++) {
    pushBits(bytes[i], 8);
  }

  // Terminator (up to 4 zero bits)
  const capBits = dataCap * 8;
  const termLen = Math.min(4, capBits - bitBuf.length);
  pushBits(0, termLen);

  // Align to byte boundary
  while (bitBuf.length % 8 !== 0) {
    bitBuf.push(0);
  }

  const dataBytes = new Uint8Array(dataCap);
  const writtenBytes = bitBuf.length / 8;
  for (let i = 0; i < writtenBytes; i++) {
    let b = 0;
    for (let bit = 0; bit < 8; bit++) {
      b = (b << 1) | bitBuf[i * 8 + bit];
    }
    dataBytes[i] = b;
  }

  // Pad alternating 0xEC, 0x11
  let padIdx = 0;
  for (let i = writtenBytes; i < dataCap; i++) {
    dataBytes[i] = padIdx % 2 === 0 ? 0xec : 0x11;
    padIdx++;
  }

  // Split into RS blocks and compute EC codewords
  const dataBlocks: Uint8Array[] = [];
  const ecBlocks: Uint8Array[] = [];
  let offset = 0;

  for (let i = 0; i < spec.blocks1; i++) {
    const blk = dataBytes.subarray(offset, offset + spec.dataPerBlock1);
    offset += spec.dataPerBlock1;
    dataBlocks.push(blk);
    ecBlocks.push(rsRemainder(blk, spec.ecCodewordsPerBlock));
  }
  for (let i = 0; i < spec.blocks2; i++) {
    const blk = dataBytes.subarray(offset, offset + spec.dataPerBlock2);
    offset += spec.dataPerBlock2;
    dataBlocks.push(blk);
    ecBlocks.push(rsRemainder(blk, spec.ecCodewordsPerBlock));
  }

  // Interleave data codewords, then EC codewords
  const maxDataLen = Math.max(spec.dataPerBlock1, spec.dataPerBlock2);
  const totalOut = dataCap + (spec.blocks1 + spec.blocks2) * spec.ecCodewordsPerBlock;
  const out = new Uint8Array(totalOut);
  let pos = 0;

  for (let i = 0; i < maxDataLen; i++) {
    for (let b = 0; b < dataBlocks.length; b++) {
      if (i < dataBlocks[b].length) {
        out[pos++] = dataBlocks[b][i];
      }
    }
  }
  for (let i = 0; i < spec.ecCodewordsPerBlock; i++) {
    for (let b = 0; b < ecBlocks.length; b++) {
      out[pos++] = ecBlocks[b][i];
    }
  }

  return out;
}

function bchFormatBits(level: EcLevel, mask: number): number {
  // Format indicator bits: L=01, M=00
  const ecBits = level === "L" ? 0b01 : 0b00;
  const data = (ecBits << 3) | mask;
  let rem = data << 10;
  for (let i = 4; i >= 0; i--) {
    if (rem & (1 << (i + 10))) {
      rem ^= 0x537 << i;
    }
  }
  return ((data << 10) | rem) ^ 0x5412;
}

function bchVersionBits(version: number): number {
  let rem = version << 12;
  for (let i = 5; i >= 0; i--) {
    if (rem & (1 << (i + 12))) {
      rem ^= 0x1f25 << i;
    }
  }
  return (version << 12) | rem;
}

function applyMaskBit(mask: number, r: number, c: number): boolean {
  switch (mask) {
    case 0:
      return (r + c) % 2 === 0;
    case 1:
      return r % 2 === 0;
    case 2:
      return c % 3 === 0;
    case 3:
      return (r + c) % 3 === 0;
    case 4:
      return (Math.floor(r / 2) + Math.floor(c / 3)) % 2 === 0;
    case 5:
      return ((r * c) % 2) + ((r * c) % 3) === 0;
    case 6:
      return (((r * c) % 2) + ((r * c) % 3)) % 2 === 0;
    case 7:
      return (((r + c) % 2) + ((r * c) % 3)) % 2 === 0;
    default:
      return false;
  }
}

function computePenalty(modules: Uint8Array, size: number): number {
  let penalty = 0;

  // Rule 1: Adjacent modules in row/col with same color
  for (let r = 0; r < size; r++) {
    let runColor = modules[r * size];
    let runLen = 1;
    for (let c = 1; c < size; c++) {
      const color = modules[r * size + c];
      if (color === runColor) {
        runLen++;
        if (runLen === 5) penalty += 3;
        else if (runLen > 5) penalty += 1;
      } else {
        runColor = color;
        runLen = 1;
      }
    }
  }
  for (let c = 0; c < size; c++) {
    let runColor = modules[c];
    let runLen = 1;
    for (let r = 1; r < size; r++) {
      const color = modules[r * size + c];
      if (color === runColor) {
        runLen++;
        if (runLen === 5) penalty += 3;
        else if (runLen > 5) penalty += 1;
      } else {
        runColor = color;
        runLen = 1;
      }
    }
  }

  // Rule 2: 2x2 blocks of same color
  for (let r = 0; r < size - 1; r++) {
    for (let c = 0; c < size - 1; c++) {
      const v = modules[r * size + c];
      if (
        v === modules[r * size + c + 1] &&
        v === modules[(r + 1) * size + c] &&
        v === modules[(r + 1) * size + c + 1]
      ) {
        penalty += 3;
      }
    }
  }

  // Rule 3: Finder-like 1:1:3:1:1 patterns with 4 light modules on either side
  const isPattern = (line: Uint8Array, i: number): boolean => {
    const a =
      line[i] === 1 &&
      line[i + 1] === 0 &&
      line[i + 2] === 1 &&
      line[i + 3] === 1 &&
      line[i + 4] === 1 &&
      line[i + 5] === 0 &&
      line[i + 6] === 1 &&
      line[i + 7] === 0 &&
      line[i + 8] === 0 &&
      line[i + 9] === 0 &&
      line[i + 10] === 0;
    const b =
      line[i] === 0 &&
      line[i + 1] === 0 &&
      line[i + 2] === 0 &&
      line[i + 3] === 0 &&
      line[i + 4] === 1 &&
      line[i + 5] === 0 &&
      line[i + 6] === 1 &&
      line[i + 7] === 1 &&
      line[i + 8] === 1 &&
      line[i + 9] === 0 &&
      line[i + 10] === 1;
    return a || b;
  };

  const colBuf = new Uint8Array(size);
  for (let r = 0; r < size; r++) {
    const rowSlice = modules.subarray(r * size, (r + 1) * size);
    for (let c = 0; c <= size - 11; c++) {
      if (isPattern(rowSlice, c)) penalty += 40;
    }
  }
  for (let c = 0; c < size; c++) {
    for (let r = 0; r < size; r++) {
      colBuf[r] = modules[r * size + c];
    }
    for (let r = 0; r <= size - 11; r++) {
      if (isPattern(colBuf, r)) penalty += 40;
    }
  }

  // Rule 4: Dark module balance
  let dark = 0;
  for (let i = 0; i < modules.length; i++) {
    dark += modules[i];
  }
  const pct = (dark * 100) / modules.length;
  const k = Math.floor(Math.abs(pct - 50) / 5);
  penalty += k * 10;

  return penalty;
}

function drawFormatBits(modules: Uint8Array, size: number, bits: number): void {
  const bit = (i: number) => (bits >>> i) & 1;

  // Around top-left finder
  for (let i = 0; i <= 5; i++) modules[i * size + 8] = bit(i);
  modules[7 * size + 8] = bit(6);
  modules[8 * size + 8] = bit(7);
  modules[8 * size + 7] = bit(8);
  for (let i = 9; i < 15; i++) modules[8 * size + (14 - i)] = bit(i);

  // Top-right & bottom-left copies
  for (let i = 0; i < 8; i++) modules[8 * size + (size - 1 - i)] = bit(i);
  for (let i = 8; i < 15; i++) modules[(size - 15 + i) * size + 8] = bit(i);
}

export type QrMatrix = {
  size: number;
  version: number;
  modules: Uint8Array;
};

/**
 * Encodes an ASCII/UTF-8 string (such as an EMVCo QRIS payload) into an ISO/IEC 18004 QR matrix.
 * Returns null only if the string is empty or exceeds Version 20-L capacity (858 bytes).
 */
export function encodeQrMatrix(text: string): QrMatrix | null {
  if (!text) return null;
  const bytes = new TextEncoder().encode(text);
  const selected = selectSpec(bytes.length);
  if (!selected) return null;

  const { spec, level } = selected;
  const version = spec.version;
  const size = version * 4 + 17;
  const baseModules = new Uint8Array(size * size);
  const isFunction = new Uint8Array(size * size);

  const setFn = (r: number, c: number, dark: boolean) => {
    if (r < 0 || r >= size || c < 0 || c >= size) return;
    baseModules[r * size + c] = dark ? 1 : 0;
    isFunction[r * size + c] = 1;
  };

  // 1. Finder patterns + separators
  const drawFinder = (top: number, left: number) => {
    for (let dr = -1; dr <= 7; dr++) {
      for (let dc = -1; dc <= 7; dc++) {
        const r = top + dr;
        const c = left + dc;
        if (r < 0 || r >= size || c < 0 || c >= size) continue;
        const inOuter = dr >= 0 && dr <= 6 && dc >= 0 && dc <= 6;
        const onBorder = dr === 0 || dr === 6 || dc === 0 || dc === 6;
        const inCore = dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4;
        setFn(r, c, inOuter && (onBorder || inCore));
      }
    }
  };
  drawFinder(0, 0);
  drawFinder(0, size - 7);
  drawFinder(size - 7, 0);

  // 2. Alignment patterns
  const centers = ALIGNMENT_CENTERS[version] ?? [];
  for (let i = 0; i < centers.length; i++) {
    for (let j = 0; j < centers.length; j++) {
      const cr = centers[i];
      const cc = centers[j];
      // Skip corners overlapping the 3 finder patterns
      if ((i === 0 && j === 0) || (i === 0 && j === centers.length - 1) || (i === centers.length - 1 && j === 0)) {
        continue;
      }
      for (let dr = -2; dr <= 2; dr++) {
        for (let dc = -2; dc <= 2; dc++) {
          const dist = Math.max(Math.abs(dr), Math.abs(dc));
          setFn(cr + dr, cc + dc, dist !== 1);
        }
      }
    }
  }

  // 3. Timing patterns
  for (let i = 8; i < size - 8; i++) {
    if (!isFunction[6 * size + i]) setFn(6, i, i % 2 === 0);
    if (!isFunction[i * size + 6]) setFn(i, 6, i % 2 === 0);
  }

  // 4. Reserve format information modules + dark module
  for (let i = 0; i <= 8; i++) {
    if (i !== 6) {
      setFn(8, i, false);
      setFn(i, 8, false);
    }
  }
  for (let i = 0; i < 8; i++) {
    setFn(8, size - 1 - i, false);
  }
  for (let i = 0; i < 7; i++) {
    setFn(size - 1 - i, 8, false);
  }
  setFn(4 * version + 9, 8, true);

  // 5. Version information (Version >= 7)
  if (version >= 7) {
    const vBits = bchVersionBits(version);
    for (let i = 0; i < 18; i++) {
      const dark = ((vBits >>> i) & 1) === 1;
      const a = Math.floor(i / 3);
      const b = (i % 3) + size - 11;
      setFn(a, b, dark);
      setFn(b, a, dark);
    }
  }

  // 6. Place interleaved codewords in zigzag order
  const codewords = buildCodewords(bytes, spec);
  const totalBits = codewords.length * 8;
  let bitIdx = 0;
  let upward = true;

  for (let right = size - 1; right >= 1; right -= 2) {
    if (right === 6) right = 5; // Skip vertical timing column
    for (let vert = 0; vert < size; vert++) {
      const r = upward ? size - 1 - vert : vert;
      for (let j = 0; j < 2; j++) {
        const c = right - j;
        if (isFunction[r * size + c]) continue;
        let dark = false;
        if (bitIdx < totalBits) {
          dark = ((codewords[bitIdx >>> 3] >>> (7 - (bitIdx & 7))) & 1) === 1;
          bitIdx++;
        }
        baseModules[r * size + c] = dark ? 1 : 0;
      }
    }
    upward = !upward;
  }

  // 7. Evaluate all 8 masks and select lowest penalty
  let bestMask = 0;
  let bestPenalty = Number.POSITIVE_INFINITY;
  let bestModules = baseModules;

  for (let mask = 0; mask < 8; mask++) {
    const candidate = new Uint8Array(baseModules);
    for (let r = 0; r < size; r++) {
      for (let c = 0; c < size; c++) {
        if (!isFunction[r * size + c] && applyMaskBit(mask, r, c)) {
          candidate[r * size + c] ^= 1;
        }
      }
    }
    drawFormatBits(candidate, size, bchFormatBits(level, mask));
    const penalty = computePenalty(candidate, size);
    if (penalty < bestPenalty) {
      bestPenalty = penalty;
      bestMask = mask;
      bestModules = candidate;
    }
  }

  // Keep bestMask referenced cleanly
  void bestMask;
  return { size, version, modules: bestModules };
}

/**
 * Builds a single SVG path `d` attribute for all dark modules with a 4-module quiet zone.
 */
export function buildQrSvgPath(matrix: QrMatrix, quietZone = 4): {
  viewBoxSize: number;
  pathD: string;
} {
  const { size, modules } = matrix;
  const parts: string[] = [];

  for (let r = 0; r < size; r++) {
    let c = 0;
    while (c < size) {
      if (modules[r * size + c] === 1) {
        const startC = c;
        while (c < size && modules[r * size + c] === 1) {
          c++;
        }
        const runLen = c - startC;
        parts.push(`M${startC + quietZone} ${r + quietZone}h${runLen}v1h-${runLen}z`);
      } else {
        c++;
      }
    }
  }

  return {
    viewBoxSize: size + quietZone * 2,
    pathD: parts.join(""),
  };
}
