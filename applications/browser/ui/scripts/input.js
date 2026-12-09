export function connectCanvasInput({
  canvas,
  screen,
  point,
  modifiers,
  mac,
  address,
  reload,
  back,
  forward,
  openDatePicker,
  updateCursor,
  onLinkOpened,
  onCopyError,
}) {
  const listeners = [];
  const listen = (event, handler, options) => {
    canvas.addEventListener(event, handler, options);
    listeners.push([event, handler, options]);
  };
  const mouse = (type, event) => screen.call('Input.dispatchMouseEvent', {
    type, ...point(event),
    button: type === 'mouseMoved' ? (event.buttons & 1 ? 'left' : 'none') : buttonNames[event.button] ?? 'none',
    buttons: event.buttons,
    clickCount: type === 'mouseMoved' ? 0 : Math.max(event.detail, 1),
  }).catch(() => {});

  const touch = { id: undefined, x: 0, y: 0, startX: 0, startY: 0, moved: false, velocity: 0, at: 0, glide: 0 };
  let lastTap;
  let primaryDown;
  let pendingMove;

  function wheel(event, deltaY, deltaX = 0) {
    void screen.call('Input.dispatchMouseEvent', {
      type: 'mouseWheel', ...point(event), deltaX, deltaY,
    }).catch(() => {});
  }

  function touchDown(event) {
    cancelAnimationFrame(touch.glide);
    canvas.setPointerCapture(event.pointerId);
    Object.assign(touch, {
      id: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      startX: event.clientX,
      startY: event.clientY,
      moved: false,
      velocity: 0,
      at: performance.now(),
    });
  }

  function touchMove(event) {
    if (event.pointerId !== touch.id) return;
    const dx = touch.x - event.clientX;
    const dy = touch.y - event.clientY;
    if (!touch.moved && Math.hypot(event.clientX - touch.startX, event.clientY - touch.startY) < 8) return;
    touch.moved = true;
    lastTap = undefined;
    const now = performance.now();
    touch.velocity = dy / Math.max(now - touch.at, 1);
    touch.at = now;
    touch.x = event.clientX;
    touch.y = event.clientY;
    wheel(event, dy, dx);
  }

  function touchUp(event) {
    if (event.pointerId !== touch.id) return;
    touch.id = undefined;
    if (!touch.moved) {
      canvas.focus();
      const { clientX, clientY } = event;
      const at = performance.now();
      const doubleTap = lastTap && at - lastTap.at < 350 &&
        Math.hypot(clientX - lastTap.x, clientY - lastTap.y) < 16;
      lastTap = doubleTap ? undefined : { x: clientX, y: clientY, at };
      const tap = { clientX, clientY, button: 0, detail: doubleTap ? 2 : 1 };
      onLinkOpened();
      mouse('mouseMoved', { ...tap, buttons: 0 });
      mouse('mousePressed', { ...tap, buttons: 1 });
      void mouse('mouseReleased', { ...tap, buttons: 0 }).then(() => openDatePicker(tap, { touch: !doubleTap }));
      return;
    }
    let velocity = performance.now() - touch.at < 80 ? touch.velocity : 0;
    let last = performance.now();
    const coast = time => {
      velocity *= Math.pow(0.995, time - last);
      if (Math.abs(velocity) < 0.03) return;
      wheel(event, velocity * (time - last));
      last = time;
      touch.glide = requestAnimationFrame(coast);
    };
    touch.glide = requestAnimationFrame(coast);
  }

  function flushMove() {
    if (!pendingMove) return;
    const event = pendingMove;
    pendingMove = undefined;
    mouse('mouseMoved', event);
    if (!event.buttons) void updateCursor(event);
  }

  listen('pointercancel', event => {
    if (event.pointerId === touch.id) touch.id = undefined;
  });
  listen('pointerdown', event => {
    if (event.pointerType === 'touch') return touchDown(event);
    if (event.button === 2) return;
    primaryDown = event.button === 0 ? { x: event.clientX, y: event.clientY } : undefined;
    canvas.focus();
    canvas.setPointerCapture(event.pointerId);
    flushMove();
    mouse('mousePressed', event);
  });
  listen('pointerup', event => {
    if (event.pointerType === 'touch') return touchUp(event);
    if (event.button === 2) return;
    const down = primaryDown;
    primaryDown = undefined;
    const clicked = event.button === 0 && down &&
      Math.hypot(event.clientX - down.x, event.clientY - down.y) < 5;
    if (event.button === 1 || clicked) onLinkOpened();
    flushMove();
    const released = mouse('mouseReleased', event);
    if (clicked && !modifiers(event)) {
      void released.then(() => openDatePicker(event));
    }
  });
  listen('pointermove', event => {
    if (event.pointerType === 'touch') return touchMove(event);
    if (!pendingMove) requestAnimationFrame(flushMove);
    pendingMove = event;
  });
  listen('contextmenu', event => event.preventDefault());
  listen('wheel', event => {
    event.preventDefault();
    const unit = event.deltaMode === 1 ? 40 : event.deltaMode === 2 ? canvas.clientHeight : 1;
    void screen.call('Input.dispatchMouseEvent', {
      type: 'mouseWheel', ...point(event), deltaX: event.deltaX * unit, deltaY: event.deltaY * unit,
    }).catch(() => {});
  }, { passive: false });

  const textKeys = { Enter: '\r', Tab: '\t' };
  function key(type, event) {
    const command = event.ctrlKey || event.metaKey;
    const text = !command && (event.key.length === 1 ? event.key : textKeys[event.key]);
    void screen.call('Input.dispatchKeyEvent', {
      type: type === 'keyDown' && !text ? 'rawKeyDown' : type,
      modifiers: modifiers(event),
      key: event.key,
      code: event.code,
      windowsVirtualKeyCode: event.keyCode,
      ...(type === 'keyDown' && text && { text, unmodifiedText: text }),
      autoRepeat: event.repeat,
    }).catch(() => {});
  }

  listen('keydown', event => {
    const command = mac ? event.metaKey : event.ctrlKey;
    if (command && event.code === 'KeyL') { event.preventDefault(); address.focus(); address.select(); return; }
    if (command && event.code === 'KeyR') { event.preventDefault(); reload.click(); return; }
    if (command && event.code === 'BracketLeft') { event.preventDefault(); back.click(); return; }
    if (command && event.code === 'BracketRight') { event.preventDefault(); forward.click(); return; }
    if (command && event.code === 'KeyV') return;
    if (event.isComposing) return;
    event.preventDefault();
    key('keyDown', event);
  });
  listen('keyup', event => {
    if (event.isComposing) return;
    event.preventDefault();
    key('keyUp', event);
  });
  listen('paste', event => {
    event.preventDefault();
    const text = event.clipboardData?.getData('text/plain');
    if (text) void screen.call('Input.insertText', { text }).catch(() => {});
  });
  listen('compositionend', event => {
    if (event.data) void screen.call('Input.insertText', { text: event.data }).catch(() => {});
  });
  listen('keydown', async event => {
    if (!(mac ? event.metaKey : event.ctrlKey) || !['KeyC', 'KeyX'].includes(event.code)) return;
    try {
      const text = await readPageSelection(screen);
      if (text) await navigator.clipboard.writeText(text);
    } catch {
      onCopyError();
    }
  });

  function cancelMomentum() {
    cancelAnimationFrame(touch.glide);
  }

  function dispose() {
    cancelMomentum();
    for (const [event, handler, options] of listeners) canvas.removeEventListener(event, handler, options);
  }

  return { cancelMomentum, dispose };
}

const buttonNames = ['left', 'middle', 'right'];

export async function readPageSelection(screen) {
  const { result, exceptionDetails } = await screen.call('Runtime.evaluate', {
    expression: `(() => {
      const field = document.activeElement;
      if (typeof field?.selectionStart === 'number') {
        return field.value.slice(field.selectionStart, field.selectionEnd);
      }
      return String(getSelection());
    })()`,
    returnByValue: true,
  });
  if (exceptionDetails) throw new Error('Could not read the page selection.');
  return result.value;
}
