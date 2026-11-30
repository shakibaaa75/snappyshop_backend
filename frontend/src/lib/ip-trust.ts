/**
 * IP parsing and trusted-proxy ranges for the Next.js server.
 *
 * The TypeScript twin of internal/proxytrust in the Go API: same keywords
 * (loopback, private, cloudflare), same refusal to trust "everything", same
 * rule that one malformed entry rejects a whole X-Forwarded-For list.
 *
 * No Node-only imports and no BigInt literals: this runs in the edge
 * middleware and must compile for any tsconfig target.
 */

/** 4 bytes (IPv4) or 16 bytes (IPv6). IPv4-mapped IPv6 is returned as IPv4. */
export type IpBytes = number[];

export type Cidr = { bytes: IpBytes; bits: number };

export type TrustSpec = { trusted: Cidr[]; cloudflare: Cidr[] };

export const DEFAULT_TRUSTED = "loopback,private,cloudflare";

const CLOUDFLARE = [
  "173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
  "141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
  "197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
  "104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
  "2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
  "2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
];
const PRIVATE = [
  "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10",
  "169.254.0.0/16", "fc00::/7", "fe80::/10",
];
const LOOPBACK = ["127.0.0.0/8", "::1/128"];

function parseV4(s: string): IpBytes | null {
  const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(s);
  if (!m) return null;
  const out: number[] = [];
  for (let i = 1; i <= 4; i++) {
    const n = Number(m[i]);
    if (n > 255) return null;
    out.push(n);
  }
  return out;
}

function parseV6(input: string): IpBytes | null {
  let s = input;
  if (s.includes("%") || !s.includes(":")) return null;
  if (s.includes(".")) {
    const cut = s.lastIndexOf(":");
    const v4 = parseV4(s.slice(cut + 1));
    if (!v4) return null;
    const hex = (a: number, b: number) => ((a << 8) | b).toString(16);
    s = `${s.slice(0, cut + 1)}${hex(v4[0], v4[1])}:${hex(v4[2], v4[3])}`;
  }
  const halves = s.split("::");
  if (halves.length > 2) return null;
  const split = (p: string) => (p === "" ? [] : p.split(":"));
  const head = split(halves[0]);
  const tail = halves.length === 2 ? split(halves[1]) : [];
  let groups: string[];
  if (halves.length === 1) {
    if (head.length !== 8) return null;
    groups = head;
  } else {
    if (head.length + tail.length > 7) return null;
    const zeros = new Array<string>(8 - head.length - tail.length).fill("0");
    groups = [...head, ...zeros, ...tail];
  }
  const out: number[] = [];
  for (const g of groups) {
    if (!/^[0-9a-fA-F]{1,4}$/.test(g)) return null;
    const n = parseInt(g, 16);
    out.push((n >> 8) & 255, n & 255);
  }
  return out;
}

function unmap(b: IpBytes): IpBytes {
  if (b.length !== 16) return b;
  for (let i = 0; i < 10; i++) if (b[i] !== 0) return b;
  return b[10] === 255 && b[11] === 255 ? b.slice(12) : b;
}

/**
 * Validates one address from a header: IPv4 or IPv6 (optionally in brackets),
 * no port, zone, name or empty value, and never an unspecified or multicast
 * address.
 */
export function parseIp(input: string | null | undefined): IpBytes | null {
  if (!input) return null;
  let s = input.trim();
  if (!s || s.length > 47) return null;
  if (s.startsWith("[") && s.endsWith("]")) s = s.slice(1, -1);
  const b = parseV4(s) ?? parseV6(s);
  if (!b) return null;
  const ip = unmap(b);
  if (ip.every((x) => x === 0)) return null; // unspecified
  if (ip.length === 4 && ip[0] >= 224 && ip[0] <= 239) return null; // multicast
  if (ip.length === 16 && ip[0] === 255) return null; // multicast
  return ip;
}

export function ipToString(b: IpBytes): string {
  if (b.length === 4) return b.join(".");
  const groups: string[] = [];
  for (let i = 0; i < 16; i += 2) groups.push(((b[i] << 8) | b[i + 1]).toString(16));
  return groups.join(":");
}

/** A comma separated X-Forwarded-For value. One bad entry rejects it all. */
export function parseChain(value: string | null | undefined): IpBytes[] | null {
  if (!value) return [];
  const out: IpBytes[] = [];
  for (const part of value.split(",")) {
    if (part.trim() === "") continue;
    const ip = parseIp(part);
    if (!ip) return null;
    out.push(ip);
  }
  return out.length > 32 ? null : out;
}

function parseCidr(s: string): Cidr | null {
  const [addr, len] = s.split("/");
  const bytes = parseV4(addr) ?? parseV6(addr);
  if (!bytes) return null;
  const ip = unmap(bytes);
  if (len === undefined) return { bytes: ip, bits: ip.length * 8 };
  if (!/^\d{1,3}$/.test(len)) return null;
  const bits = Number(len);
  // "::ffff:a.b.c.d/96+n" style ranges are not supported; refuse /0.
  if (bits === 0 || bits > bytes.length * 8) return null;
  return { bytes, bits };
}

function cidrContains(c: Cidr, ip: IpBytes): boolean {
  if (c.bytes.length !== ip.length) return false;
  let bits = c.bits;
  for (let i = 0; bits > 0; i++, bits -= 8) {
    const mask = bits >= 8 ? 255 : (255 << (8 - bits)) & 255;
    if ((c.bytes[i] & mask) !== (ip[i] & mask)) return false;
  }
  return true;
}

export function parseTrust(raw: string): TrustSpec {
  const spec: TrustSpec = { trusted: [], cloudflare: [] };
  const add = (list: string[], into: Cidr[][]) => {
    for (const s of list) {
      const c = parseCidr(s);
      if (c) for (const dst of into) dst.push(c);
    }
  };
  for (const item of raw.split(/[\s,]+/).filter(Boolean)) {
    switch (item.toLowerCase()) {
      case "loopback":
        add(LOOPBACK, [spec.trusted]);
        break;
      case "private":
        add(PRIVATE, [spec.trusted]);
        break;
      case "cloudflare":
        add(CLOUDFLARE, [spec.trusted, spec.cloudflare]);
        break;
      default: {
        // An invalid entry is skipped rather than widening trust.
        const c = parseCidr(item);
        if (c) spec.trusted.push(c);
      }
    }
  }
  return spec;
}

export const isTrusted = (s: TrustSpec, ip: IpBytes) =>
  s.trusted.some((c) => cidrContains(c, ip));
export const isCloudflare = (s: TrustSpec, ip: IpBytes) =>
  s.cloudflare.some((c) => cidrContains(c, ip));
