import { metric } from './metric.js';

const panel = document.getElementById('nut');
const load = metric(panel, 'load', 'PWR');
const ups = metric(panel, 'ups', 'UPS');
const charge = metric(panel, 'charge', 'BAT');
const error = document.createElement('div');
error.id = 'nut-error';
error.textContent = 'UPS ☉ DATA UNAVAILABLE';
panel.after(error);
error.hidden = true;

function render(d) {
  const flags = d['ups.status'].split(' ');
  const [label, state] = flags.includes('LB') ? ['LOW BATTERY', 'low']
    : flags.includes('OB') ? ['ON BATTERY', 'battery']
    : flags.includes('OL') ? ['ONLINE', 'online'] : [d['ups.status'], 'unknown'];
  const voltage = Number(d['input.voltage']);
  ups(label + (Number.isFinite(voltage) ? ' · ' + voltage + ' V' : ''), 1, state);

  const percent = Number(d['ups.load']?.trim() || NaN);
  const rated = Number(d['ups.realpower.nominal']?.trim() || NaN);
  const watts = Number(d['ups.realpower']?.trim() || NaN);
  const ratio = Number.isFinite(percent) ? percent / 100 : rated > 0 ? watts / rated : NaN;
  const power = Number.isFinite(percent) && Number.isFinite(rated) && rated > 0
    ? Math.round(percent * rated / 100) + ' W'
    : Number.isFinite(watts) ? watts + ' W' : '';
  load([Number.isFinite(ratio) && Math.round(ratio * 100) + '%', power].filter(Boolean).join(' · '), ratio);

  const seconds = Number(d['battery.runtime']);
  const runtime = Number.isFinite(seconds) ? Math.floor(seconds / 60) + 'm ' + seconds % 60 + 's' : '';
  const battery = Number(d['battery.charge']);
  charge([Number.isFinite(battery) && battery + '%', runtime].filter(Boolean).join(' · '), battery / 100);
}

async function update() {
  try {
    const res = await fetch('/nut');
    if (res.status === 204) {
      panel.hidden = error.hidden = true;
      return;
    }
    if (!res.ok) throw new Error();
    render(await res.json());
    error.hidden = true;
    panel.hidden = false;
  } catch {
    panel.hidden = true;
    error.hidden = false;
  }
  setTimeout(update, 10000);
}
update();
