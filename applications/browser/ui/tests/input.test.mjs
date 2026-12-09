import assert from 'node:assert/strict';
import test from 'node:test';
import { connectCanvasInput } from '../scripts/input.js';

globalThis.requestAnimationFrame ??= callback => setTimeout(() => callback(performance.now()), 0);
globalThis.cancelAnimationFrame ??= handle => clearTimeout(handle);

class Canvas {
  listeners = new Map();
  focused = false;
  clientHeight = 300;

  addEventListener(type, handler, options) {
    const listeners = this.listeners.get(type) ?? [];
    listeners.push({ handler, options });
    this.listeners.set(type, listeners);
  }

  removeEventListener(type, handler) {
    this.listeners.set(type, (this.listeners.get(type) ?? []).filter(item => item.handler !== handler));
  }

  dispatch(type, event) {
    for (const { handler } of this.listeners.get(type) ?? []) handler(event);
  }

  focus() { this.focused = true; }
  setPointerCapture() {}
}

function fixture() {
  const canvas = new Canvas();
  const calls = [];
  const screen = { call: (method, params) => { calls.push({ method, params }); return Promise.resolve({ result: { value: '' } }); } };
  let datePickerOpens = 0;
  let cursorUpdates = 0;
  let openedLinks = 0;
  let copyErrors = 0;
  const button = () => ({ click() {} });
  const input = connectCanvasInput({
    canvas,
    screen,
    point: event => ({ x: event.clientX - 10, y: event.clientY - 20, modifiers: 0 }),
    modifiers: () => 0,
    mac: false,
    address: { focus() {}, select() {} },
    reload: button(),
    back: button(),
    forward: button(),
    openDatePicker: async () => { datePickerOpens++; },
    updateCursor: async () => { cursorUpdates++; },
    onLinkOpened: () => { openedLinks++; },
    onCopyError: () => { copyErrors++; },
  });
  return {
    canvas, calls, input,
    get datePickerOpens() { return datePickerOpens; },
    get cursorUpdates() { return cursorUpdates; },
    get openedLinks() { return openedLinks; },
    get copyErrors() { return copyErrors; },
  };
}

test('canvas mouse events preserve page coordinates and order', async () => {
  const view = fixture();
  view.canvas.dispatch('pointerdown', {
    pointerType: 'mouse', pointerId: 1, button: 0, buttons: 1, detail: 1,
    clientX: 30, clientY: 50, metaKey: false, ctrlKey: false,
  });
  view.canvas.dispatch('pointerup', {
    pointerType: 'mouse', pointerId: 1, button: 0, buttons: 0, detail: 1,
    clientX: 30, clientY: 50, metaKey: false, ctrlKey: false,
  });
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.deepEqual(view.calls.map(call => call.params.type), ['mousePressed', 'mouseReleased']);
  assert.deepEqual(view.calls[0].params, {
    type: 'mousePressed', x: 20, y: 30, modifiers: 0, button: 'left', buttons: 1, clickCount: 1,
  });
  assert.equal(view.datePickerOpens, 1);
  view.input.dispose();
});

test('touch taps become clicks and touch drags become wheel input', async () => {
  const tap = fixture();
  tap.canvas.dispatch('pointerdown', { pointerType: 'touch', pointerId: 1, clientX: 20, clientY: 30 });
  tap.canvas.dispatch('pointerup', { pointerType: 'touch', pointerId: 1, clientX: 20, clientY: 30 });
  await Promise.resolve();
  assert.deepEqual(tap.calls.map(call => call.params.type), ['mouseMoved', 'mousePressed', 'mouseReleased']);
  assert.equal(tap.canvas.focused, true);

  const drag = fixture();
  drag.canvas.dispatch('pointerdown', { pointerType: 'touch', pointerId: 2, clientX: 20, clientY: 50 });
  drag.canvas.dispatch('pointermove', { pointerType: 'touch', pointerId: 2, clientX: 20, clientY: 30 });
  assert.equal(drag.calls.at(-1).params.type, 'mouseWheel');
  assert.equal(drag.calls.at(-1).params.deltaY, 20);
  tap.input.dispose();
  drag.input.dispose();
});

test('dispose removes input listeners', () => {
  const view = fixture();
  assert(view.canvas.listeners.get('pointerdown').length > 0);
  view.input.dispose();
  assert.equal(view.canvas.listeners.get('pointerdown').length, 0);
});
