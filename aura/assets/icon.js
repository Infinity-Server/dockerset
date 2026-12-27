import { sizing } from './icon-sizing.js';

const palette = [
  ['#87fff2', '#45aaff'],
  ['#ffe985', '#ff8466'],
  ['#d6baff', '#a47aff'],
  ['#c7ff86', '#35e6ac'],
  ['#ffabd6', '#ff6782'],
  ['#99edff', '#728cff'],
  ['#ffd89a', '#ff9d32'],
  ['#ff9bf4', '#af80ff']
];

export function createIcon(name, index) {
  const icon = document.createElement('span');
  icon.className = 'icon';
  icon.setAttribute('aria-hidden', 'true');
  const [scale, x, y] = sizing[name] || [1, 0, 0];
  icon.style.transform = `translate(${x}%, ${y}%) scale(${scale})`;
  const [start, end] = palette[index % palette.length];
  icon.style.background = 'linear-gradient(145deg, ' + start + ' 15%, ' + end + ' 85%)';
  const mask = 'url("/icons/' + encodeURIComponent(name) + '.svg") center / contain no-repeat';
  icon.style.webkitMask = mask;
  icon.style.mask = mask;
  return icon;
}
