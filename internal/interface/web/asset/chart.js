'use strict';

/*
 * Numbers drawn: how many there are of each kind of something, as bars that lead to what they
 * count, and what was opened and finished over a span of days, as pairs of columns.
 */

/**
 * How many there are of each kind of something, as the bars of one `.count-bars`: each as long as
 * its count is against the largest, between its name with the `sign` before it and the count, both
 * in the text's own colours. One made of `parts` shows each in its tone, and says what they are in
 * words of its own. Pressed, a bar opens what it counts; one that narrows what is on show says what
 * it `asks` for and whether that is on show already.
 */
function countBars(counted) {
  const most = Math.max(1, ...counted.map(({ count }) => count));

  return counted.map(({ name, sign, count, parts = [{ count }], said, asks, pressed, open }) => {
    const words = `${name}: ${fmtCount(count)}${said ? ` (${said})` : ''}`;
    const fill = el('span', { class: 'count-bar-fill' }, ...parts.filter((part) => part.count).map((part) => {
      const drawn = el('span', { 'data-tone': part.tone });
      drawn.style.flexGrow = String(part.count);

      return drawn;
    }));
    fill.style.width = `${(count / most) * 100}%`;

    return el('button', {
      type: 'button', class: 'count-bar', 'aria-label': words, title: words,
      'data-asks': asks, 'aria-pressed': pressed === undefined ? undefined : String(pressed), onclick: open,
    },
    el('span', { class: 'count-bar-name' }, sign, name),
    el('span', { class: 'count-bar-track' }, fill),
    el('span', { class: 'count-bar-count', text: fmtCount(count) }));
  });
}

/** A day as a chart's axis writes it. */
function chartDayNumber(iso) {
  const [y, m, d] = iso.split('-').map(Number);

  return new Intl.DateTimeFormat(activeLocale(), { day: 'numeric', timeZone: 'UTC' })
    .format(new Date(Date.UTC(y, m - 1, d)));
}

/** A day as a chart's tooltip and its table write it. */
function chartDayName(iso) {
  const [y, m, d] = iso.split('-').map(Number);

  return new Intl.DateTimeFormat(activeLocale(), {
    weekday: 'short', day: 'numeric', month: 'short', timeZone: 'UTC',
  }).format(new Date(Date.UTC(y, m - 1, d)));
}

/** An element of the chart, in SVG's namespace. */
function svgEl(name, attributes = {}) {
  const node = document.createElementNS('http://www.w3.org/2000/svg', name);
  for (const [key, value] of Object.entries(attributes)) node.setAttribute(key, String(value));
  return node;
}

/** The smallest clean number at or above a count, for the top of the axis. */
function chartTop(max) {
  for (let scale = 1; ; scale *= 10) {
    for (const step of [1, 2, 4, 5]) {
      if (step * scale >= Math.max(max, 1)) return step * scale;
    }
  }
}

/** A column grown from the baseline: square at the foot, its top corners rounded. */
function columnPath(x, top, width, baseline) {
  const r = Math.min(4, width / 2, baseline - top);

  return `M${x},${baseline}V${top + r}Q${x},${top} ${x + r},${top}H${x + width - r}`
    + `Q${x + width},${top} ${x + width},${top + r}V${baseline}Z`;
}

/** Days as the chart's buckets, one each. */
function dailyBuckets(days) {
  return days.map((day) => ({
    axis: chartDayNumber(day.day), name: chartDayName(day.day), opened: day.opened, closed: day.closed,
  }));
}

/**
 * A span's days as the chart's buckets: one a day up to a month, a week each
 * up to a quarter - counted back from the last day, so the last week ends on
 * it - and a calendar month each over a longer span, so that a year is still a
 * row of columns a screen holds.
 */
function spanBuckets(days) {
  if (days.length <= 31) return dailyBuckets(days);

  const named = (iso, options) => {
    const [y, m, d] = iso.split('-').map(Number);
    return new Intl.DateTimeFormat(activeLocale(), { ...options, timeZone: 'UTC' })
      .format(new Date(Date.UTC(y, m - 1, d)));
  };

  const groups = [];

  if (days.length <= 93) {
    for (let end = days.length; end > 0; end -= 7) groups.unshift(days.slice(Math.max(0, end - 7), end));

    return groups.map((week) => ({
      axis: named(week[0].day, { day: 'numeric', month: 'short' }),
      name: `${chartDayName(week[0].day)} – ${chartDayName(week[week.length - 1].day)}`,
      opened: week.reduce((sum, day) => sum + day.opened, 0),
      closed: week.reduce((sum, day) => sum + day.closed, 0),
    }));
  }

  for (const day of days) {
    const month = day.day.slice(0, 7);
    if (groups.length === 0 || groups[groups.length - 1].month !== month) groups.push({ month, days: [] });
    groups[groups.length - 1].days.push(day);
  }

  return groups.map((group) => ({
    axis: named(group.days[0].day, { month: 'short' }),
    name: named(group.days[0].day, { month: 'long', year: 'numeric' }),
    opened: group.days.reduce((sum, day) => sum + day.opened, 0),
    closed: group.days.reduce((sum, day) => sum + day.closed, 0),
  }));
}

/** What each chart was last given and the width it was drawn at, to draw it again. */
const chartsDrawn = new WeakMap();

/**
 * Draws a chart again once its card's width changes: a screen or a tab that was
 * hidden when the numbers came has no width to draw at, and a window resized
 * has a different one.
 */
const chartWidths = new ResizeObserver((entries) => {
  for (const entry of entries) {
    const drawn = chartsDrawn.get(entry.target);

    if (drawn && Math.round(entry.contentRect.width) !== drawn.width) {
      drawColumns(entry.target, drawn.tbody, drawn.buckets);
    }
  }
});

/**
 * Buckets as pairs of columns, opened beside finished, with a tooltip per
 * bucket and a table of the same numbers under it. Drawn at the width the card
 * has, so the axis text stays its size on a telephone.
 */
function drawColumns(holder, tbody, buckets) {
  if (!holder || !tbody) return;

  chartsDrawn.set(holder, { tbody, buckets, width: Math.round(holder.clientWidth) });
  chartWidths.observe(holder);

  fillTable(tbody, buckets.map((bucket) => el('tr', {},
    el('td', { class: 'text', text: bucket.name }),
    el('td', { class: 'num', text: fmtCount(bucket.opened) }),
    el('td', { class: 'num', text: fmtCount(bucket.closed) }))), 3, '');

  const width = holder.clientWidth;
  if (!width || buckets.length === 0) return;

  const height = 180;
  const left = 32;
  const bottom = 24;
  const top = chartTop(Math.max(...buckets.map((bucket) => Math.max(bucket.opened, bucket.closed))));
  const plot = { x: left, y: 8, w: width - left - 4, h: height - 8 - bottom };
  const slot = plot.w / buckets.length;
  const bar = Math.max(1, Math.min(12, (slot - 2 - 6) / 2));
  const baseline = plot.y + plot.h;
  const y = (value) => baseline - (value / top) * plot.h;

  // As many axis labels as fit side by side, counted back from the last bucket.
  const every = Math.max(1, Math.ceil((44 * buckets.length) / plot.w));

  const chart = svgEl('svg', {
    viewBox: `0 0 ${width} ${height}`, height, role: 'group',
    'aria-label': holder.closest('.card')?.querySelector('h2')?.textContent ?? '',
  });

  for (const tick of (top % 2 === 0 ? [0, top / 2, top] : [0, top])) {
    chart.append(svgEl('line', {
      class: tick === 0 ? 'chart-axis' : 'chart-grid', x1: plot.x, x2: plot.x + plot.w, y1: y(tick), y2: y(tick),
    }));
    const label = svgEl('text', { class: 'chart-tick', x: plot.x - 6, y: y(tick) + 4, 'text-anchor': 'end' });
    label.textContent = fmtCount(tick);
    chart.append(label);
  }

  const tip = el('div', { class: 'chart-tip', hidden: true });
  const columns = [];

  buckets.forEach((bucket, i) => {
    const x = plot.x + i * slot + (slot - (2 * bar + 2)) / 2;
    const pair = [];

    for (const [value, series, offset] of [[bucket.opened, 'opened', 0], [bucket.closed, 'closed', bar + 2]]) {
      if (value > 0) {
        const column = svgEl('path', {
          class: `chart-bar chart-bar-${series}`, d: columnPath(x + offset, y(value), bar, baseline),
        });
        pair.push(column);
        chart.append(column);
      }
    }

    columns.push(pair);

    if ((buckets.length - 1 - i) % every === 0) {
      const label = svgEl('text', {
        class: 'chart-tick', x: plot.x + i * slot + slot / 2, y: height - 6, 'text-anchor': 'middle',
      });
      label.textContent = bucket.axis;
      chart.append(label);
    }
  });

  buckets.forEach((bucket, i) => {
    const said = t('overview.dayLoad', '{0}: {1} opened, {2} finished')
      .replace('{0}', bucket.name).replace('{1}', fmtCount(bucket.opened)).replace('{2}', fmtCount(bucket.closed));
    const hit = svgEl('rect', {
      class: 'chart-hit', x: plot.x + i * slot, y: plot.y, width: slot, height: plot.h,
      tabindex: 0, role: 'img', 'aria-label': said,
    });

    const show = () => {
      columns[i].forEach((column) => column.classList.add('lifted'));
      tip.replaceChildren(
        el('div', { class: 'chart-tip-day', text: bucket.name }),
        ...[['opened', bucket.opened, t('overview.opened', 'Opened')],
          ['closed', bucket.closed, t('overview.closed', 'Finished')]].map(([series, value, label]) =>
          el('div', { class: 'chart-tip-row' },
            el('span', { class: `chart-tip-line ${series}` }),
            el('strong', { text: fmtCount(value) }),
            el('span', { text: label }))));
      tip.hidden = false;

      const middle = plot.x + i * slot + slot / 2;
      tip.style.left = `${Math.max(0, Math.min(middle - tip.offsetWidth / 2, width - tip.offsetWidth))}px`;
      tip.style.top = `${Math.max(0, y(Math.max(bucket.opened, bucket.closed)) - tip.offsetHeight - 8)}px`;
    };

    const hide = () => {
      columns[i].forEach((column) => column.classList.remove('lifted'));
      tip.hidden = true;
    };

    hit.addEventListener('pointerenter', show);
    hit.addEventListener('focus', show);
    hit.addEventListener('pointerleave', hide);
    hit.addEventListener('blur', hide);
    chart.append(hit);
  });

  holder.replaceChildren(chart, tip);
}
