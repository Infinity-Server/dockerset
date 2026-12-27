// Emphasize changes near empty and full without altering the numeric reading.
export function visualRatio(fraction) {
  const k = 1.1;
  const t = Number.isFinite(fraction) ? Math.max(0, Math.min(1, fraction)) : 0;
  return t + k * t * (1 - t) * (1 - 2 * t);
}

export function metric(group, id, label) {
  const element = document.getElementById('metric').content.firstElementChild.cloneNode(true);
  element.id = id;
  group.append(element);
  const reading = element.querySelector('.reading');
  const fill = element.querySelector('.progress-fill');
  return (text, fraction, state) => {
    element.hidden = !text;
    reading.textContent = label + ' ☉ ' + text;
    if (state) element.dataset.state = state;
    const ratio = state ? 1 : visualRatio(fraction);
    fill.style.width = (1 - ratio) * 100 + '%';
  };
}
