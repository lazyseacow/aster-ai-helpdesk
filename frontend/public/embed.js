(function () {
  var script = document.currentScript;
  if (!script) return;
  var key = script.getAttribute('data-aster-key');
  if (!key) return;
  var host = new URL(script.src).origin;
  var button = document.createElement('button');
  button.type = 'button';
  button.textContent = '在线咨询';
  button.setAttribute('aria-label', '打开在线咨询');
  button.style.cssText = [
    'position:fixed', 'right:20px', 'bottom:20px', 'z-index:2147483000',
    'padding:11px 18px', 'border:0', 'border-radius:999px', 'background:#121212',
    'color:#fff', 'font:600 13px/1.2 system-ui,sans-serif', 'cursor:pointer',
    'box-shadow:0 8px 28px rgba(0,0,0,.22)',
  ].join(';');
  var frame = null;
  button.addEventListener('click', function () {
    if (frame) {
      frame.remove();
      frame = null;
      button.textContent = '在线咨询';
      return;
    }
    frame = document.createElement('iframe');
    frame.title = '在线客服';
    frame.src = host + '/embed?key=' + encodeURIComponent(key) + '&origin=' + encodeURIComponent(window.location.origin);
    frame.style.cssText = [
      'position:fixed', 'right:20px', 'bottom:76px', 'z-index:2147483000',
      'width:380px', 'height:600px', 'max-width:calc(100vw - 32px)',
      'max-height:calc(100vh - 100px)', 'border:0', 'border-radius:18px',
      'box-shadow:0 18px 60px rgba(0,0,0,.3)', 'background:#fff',
    ].join(';');
    frame.allow = 'clipboard-write';
    document.body.appendChild(frame);
    button.textContent = '收起';
  });
  document.body.appendChild(button);
})();
