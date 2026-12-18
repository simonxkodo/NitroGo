// Tests for frontend/rate.js. Run: node scripts/test-rate.mjs
import { RateMeter, formatDuration } from "../frontend/rate.js";

let failed = 0;
const check = (name, ok, detail = "") => {
  if (!ok) { failed++; console.error(`✗ ${name} ${detail}`); }
};
const near = (a, b, tol) => Math.abs(a - b) <= tol;
const MB = 1024 * 1024;

// Steady 10 MB/s, updates every 100 ms.
{
  const m = new RateMeter();
  for (let t = 0; t <= 1500; t += 100) m.add(t * 10 * MB / 1000, t);
  check("no estimate during warm-up", m.speed(1500) === 0 && m.eta(100 * MB, 1500) === null);
  for (let t = 1600; t <= 6000; t += 100) m.add(t * 10 * MB / 1000, t);
  check("steady speed", near(m.speed(6000), 10 * MB, 0.01 * MB), m.speed(6000));
  // 60 MB done of 100 MB: 4 s left.
  check("eta", near(m.eta(100 * MB, 6000), 4, 0.05), m.eta(100 * MB, 6000));
  check("not stalled", !m.stalled(6000));
  const avg = m.average(6000);
  check("average", near(avg.seconds, 6, 0.001) && near(avg.speed, 10 * MB, 0.01 * MB), JSON.stringify(avg));
}

// Speed drops from 10 to 2 MB/s: the window follows within ~5 s.
{
  const m = new RateMeter();
  let done = 0;
  for (let t = 0; t <= 10000; t += 100) { m.add(done, t); done += 1 * MB; }      // 10 MB/s
  for (let t = 10100; t <= 16000; t += 100) { done += 0.2 * MB; m.add(done, t); } // 2 MB/s
  check("follows a slowdown", near(m.speed(16000), 2 * MB, 0.25 * MB), m.speed(16000) / MB);
}

// No data for a while: stalled, and the speed falls towards zero.
{
  const m = new RateMeter();
  for (let t = 0; t <= 3000; t += 100) m.add(t * MB / 1000, t);
  check("stalled after a pause", m.stalled(8000) && !m.stalled(3500));
  check("speed falls during a pause", m.speed(8000) < m.speed(3000) / 2, `${m.speed(8000)} vs ${m.speed(3000)}`);
}

// After a pause the speed is measured afresh, not averaged with the pause.
{
  const m = new RateMeter();
  let done = 0;
  for (let t = 0; t <= 5000; t += 100) { m.add(done, t); done += 0.5 * MB; } // 5 MB/s
  // 6 s with no updates (the receiver stops reading), then 5 MB/s again.
  check("stalled during the pause", m.stalled(11000));
  check("nothing shown just after resuming", (m.add(done, 11000), m.speed(11300) === 0));
  for (let t = 11100; t <= 12500; t += 100) { done += 0.5 * MB; m.add(done, t); }
  check("speed right after a pause", near(m.speed(12500), 5 * MB, 0.6 * MB), m.speed(12500) / MB);
  check("not stalled after resuming", !m.stalled(12500));
}

// Very short transfer: no average.
{
  const m = new RateMeter();
  m.add(0, 0); m.add(5 * MB, 300);
  check("no average under 1 s", m.average(300) === null);
}

const cases = [
  [0.2, "1 s"], [8.1, "9 s"], [59.2, "1 min"], [61, "1 min 5 s"], [250, "4 min 10 s"],
  [599, "10 min"], [601, "11 min"], [3599, "1 h"], [3700, "1 h 2 min"], [7200, "2 h"],
];
for (const [s, want] of cases) {
  const got = formatDuration(s);
  check(`formatDuration(${s})`, got === want, `= "${got}", want "${want}"`);
}
check("durations not rounded up", formatDuration(61, false) === "1 min" && formatDuration(250, false) === "4 min 10 s",
  formatDuration(61, false));

if (failed) process.exit(1);
console.log("rate.js OK");
