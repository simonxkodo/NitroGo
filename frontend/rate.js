// Speed and time left of a transfer, from its progress updates.
//
// The speed is measured over the last few seconds (a sliding window), so it
// follows real changes (a weaker Wi-Fi, a relayed Tailscale link) without
// jumping at every packet. Nothing is shown during the first moments, when
// a figure would be a guess.

const WINDOW_MS = 5000; // speed = bytes moved in the last 5 seconds
const WARMUP_MS = 2000; // no estimate before 2 seconds of transfer
const STALL_MS = 4000;  // no new bytes for this long: "waiting for data"
const MIN_SPAN_MS = 1000; // a speed needs at least this much to measure

export class RateMeter {
  constructor() {
    this.samples = []; // [{t, done}], oldest first
    this.first = null; // first sample, for the average
    this.lastMove = null; // time of the last sample with new bytes
  }

  // add records that `done` bytes were transferred at time `now` (ms).
  add(done, now) {
    const last = this.samples[this.samples.length - 1];
    if (last && done < last.done) {
      // Restarted from zero (should not happen): start measuring afresh.
      this.samples = [];
      this.first = null;
    }
    if (!this.first) this.first = { t: now, done };
    if (last && done > last.done && this.lastMove !== null && now - this.lastMove >= STALL_MS) {
      // Moving again after a pause: measure from here, or the seconds spent
      // waiting would drag the speed down (and the time left up) for a while.
      this.samples = [{ t: now, done: last.done }];
    }
    if (!last || done > last.done) this.lastMove = now;
    this.samples.push({ t: now, done });
    // Keep the window, plus the sample just before it as its left edge.
    while (this.samples.length > 2 && now - this.samples[1].t >= WINDOW_MS) this.samples.shift();
  }

  // stalled reports whether no bytes moved for a while (at time `now`).
  stalled(now) {
    return this.lastMove !== null && now - this.lastMove >= STALL_MS && now - this.first.t >= WARMUP_MS;
  }

  // speed is in bytes per second over the recent window, measured up to
  // `now`; 0 until there is enough to measure.
  speed(now) {
    if (!this.first || now - this.first.t < WARMUP_MS) return 0;
    const a = this.samples[0];
    const b = this.samples[this.samples.length - 1];
    const span = now - a.t;
    if (span < MIN_SPAN_MS) return 0;
    return ((b.done - a.done) * 1000) / span;
  }

  // eta is the time left in seconds for `size` bytes, or null if unknown.
  eta(size, now) {
    const s = this.speed(now);
    const last = this.samples[this.samples.length - 1];
    if (!last || s <= 0 || size <= last.done) return null;
    return (size - last.done) / s;
  }

  // average is {seconds, speed} over the whole transfer, ended at `end`.
  average(end) {
    if (!this.first) return null;
    const last = this.samples[this.samples.length - 1];
    const seconds = (end - this.first.t) / 1000;
    if (seconds < 1) return null;
    return { seconds, speed: (last.done - this.first.done) / seconds };
  }
}

// formatDuration writes seconds as "8 s", "4 min 10 s", "25 min", "1 h 5 min".
// Times left are rounded up (better to finish early than late), to 5 s
// above a minute and to the minute above 10 minutes, so they do not flicker.
export function formatDuration(seconds, roundUp = true) {
  let s = Math.max(0, seconds);
  const round = (v, step) => (roundUp ? Math.ceil(v / step) * step : Math.round(v / step) * step);
  if (s < 60) {
    const r = Math.max(1, round(s, 1));
    if (r < 60) return `${r} s`;
    s = 60; // 59.2 s rounded up is a minute
  }
  if (s < 600) {
    s = round(s, 5);
    const m = Math.floor(s / 60), r = s % 60;
    return r ? `${m} min ${r} s` : `${m} min`;
  }
  if (s < 3600) {
    const m = round(s, 60) / 60;
    return m >= 60 ? "1 h" : `${m} min`;
  }
  const m = round(s, 60) / 60;
  const h = Math.floor(m / 60), r = m % 60;
  return r ? `${h} h ${r} min` : `${h} h`;
}
