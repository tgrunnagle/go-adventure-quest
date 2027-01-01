// Helpers of the browser tests for how the pages look

import { expect } from './game.js';

// What the page has to compare pixels
export const addTools = (page) => page.evaluate(() => {
  const luminance = ([r, g, b]) => {
    const [red, green, blue] = [r, g, b].map(part => part / 255).map(part => (part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4));
    return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
  };
  window.theme = {
    luminance,
    // As WCAG 2 has it, from 1 to 21
    contrast: (a, b) => {
      const [low, high] = [luminance(a), luminance(b)].sort((x, y) => x - y);
      return (high + 0.05) / (low + 0.05);
    },
    pixelsOf: async (url) => {
      const image = new Image();
      image.src = url;
      await image.decode();
      const canvas = Object.assign(document.createElement('canvas'), { width: image.width, height: image.height });
      const ctx = canvas.getContext('2d');
      ctx.drawImage(image, 0, 0);
      return (x, y, width, height) => {
        const { data } = ctx.getImageData(x, y, width, height);
        return Array.from({ length: data.length / 4 }, (_, i) => [...data.subarray(4 * i, 4 * i + 4)]);
      };
    },
  };
});
export const screenshot = async (page) => `data:image/png;base64,${(await page.screenshot({ animations: 'disabled' })).toString('base64')}`;

// Each text that shows in a part of the page, with its lowest contrast to a pixel behind it, as {text, contrast}: also what
// is in a field, and the placeholder of an empty one. The pixels are those of the page without its texts
async function textsIn(page, part) {
  await addTools(page);
  await part.evaluate((root) => {
    const texts = [];
    const add = (element, text, rects, color) => {
      // A hovered button is lighter by a filter
      let [opacity, light] = [1, 1];
      for (let at = element; at; at = at.parentElement) {
        const { opacity: ownOpacity, filter } = getComputedStyle(at);
        opacity *= ownOpacity;
        light *= filter.match(/^brightness\(([\d.]+)\)$/)?.[1] ?? 1;
      }
      const [r, g, b, alpha = 1] = color.match(/[\d.]+/g).map(Number);
      for (const { left, top, width, height } of rects) {
        if (width >= 1 && height >= 1) texts.push({ text, color: [r, g, b].map(part => Math.min(255, part * light)), alpha: alpha * opacity, rect: [left, top, width, height].map(Math.round) });
      }
    };
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) {
      const { currentNode: node } = walker;
      const element = node.parentElement;
      if (!node.data.trim() || !element.checkVisibility({ visibilityProperty: true }) || element.closest('option')) continue;
      const range = document.createRange();
      range.selectNodeContents(node);
      add(element, node.data.trim(), range.getClientRects(), getComputedStyle(element).color);
    }
    for (const field of root.querySelectorAll('input:not([type=checkbox]), select')) {
      if (!field.checkVisibility()) continue;
      const { left, top, width, height } = field.getBoundingClientRect();
      // Without the padding, in which a list has its arrow
      const { borderLeftWidth, paddingLeft, paddingRight } = getComputedStyle(field);
      const [border, before, after] = [borderLeftWidth, paddingLeft, paddingRight].map(parseFloat);
      const inside = {
        left: left + border + before, top: top + border, width: width - 2 * border - before - after, height: height - 2 * border,
      };
      const { color } = getComputedStyle(field, field.value ? null : '::placeholder');
      add(field, field.value || field.placeholder, [inside], color);
    }
    window.theme.texts = texts;
    const hidden = document.createElement('style');
    hidden.id = 'without-texts';
    hidden.textContent = '*, ::placeholder { color: transparent !important; text-shadow: none !important; caret-color: transparent !important; }';
    document.head.append(hidden);
  });
  const picture = await screenshot(page);
  return page.evaluate(async (picture) => {
    document.getElementById('without-texts').remove();
    const { contrast, pixelsOf, texts } = window.theme;
    const pixels = await pixelsOf(picture);
    return texts.map(({ text, color, alpha, rect }) => ({
      text,
      // Not Math.min(...), as a large title has more pixels than a call can have arguments
      contrast: pixels(...rect).reduce((low, behind) => Math.min(low, contrast(behind, color.map((part, i) => part * alpha + behind[i] * (1 - alpha)))), Infinity),
    }));
  }, picture);
}

// All texts of a part of the page can be read, and some that have to be there are. It looks again when they cannot: on a busy
// machine the browser first paints a panel without its picture
export async function expectReadable(page, part, ...some) {
  await expect(async () => {
    const texts = await textsIn(page, part);
    for (const text of some) expect(texts.map(({ text }) => text)).toContain(text);
    expect(texts.filter(({ contrast }) => !(contrast >= 4.5))).toEqual([]);
  }).toPass({ timeout: 5000 });
}
