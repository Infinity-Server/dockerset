import { createIcon } from './icon.js';

const [{ items }, icons] = await Promise.all([
  fetch('/services').then(res => res.json()),
  fetch('/icons/catalog.json').then(res => res.json())
]);

const services = items.map(({ metadata }) => {
  const annotations = metadata.annotations || {};
  return {
    host: annotations['homelab/host'],
    name: annotations['homelab/name'] || '',
    order: parseInt(annotations['homelab/order'] || Number.MAX_SAFE_INTEGER)
  };
});
services.sort((a, b) => a.order - b.order);

const root = document.getElementById('root');
for (const [index, service] of services.entries()) {
  if (!service.host) continue;

  const item = document.createElement('div');
  item.className = 'item';
  item.innerHTML = '<a><div class="name"></div></a>';
  const slot = index % icons.length;
  item.querySelector('a').prepend(createIcon(icons[slot], slot));
  item.querySelector('a').href = location.protocol + '//' + service.host + '.' + location.host;
  item.querySelector('.name').textContent = service.name;
  root.append(item);
}
