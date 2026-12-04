import { startQrConnect } from '@tencent-connect/qqbot-connector';

const emit = (obj) => {
  process.stdout.write(JSON.stringify(obj) + '\n');
};

let finished = false;
function finish(code) {
  if (finished) return;
  finished = true;
  setTimeout(() => process.exit(code), 100);
}

emit({ event: 'ready' });

const stop = startQrConnect({
  onQrDisplayed(url) {
    emit({ event: 'qr', url });
  },
  onQrExpired() {
    emit({ event: 'expired' });
  },
  onSuccess(credentials) {
    const first = Array.isArray(credentials) ? credentials[0] : credentials;
    if (!first || !first.appId || !first.appSecret) {
      emit({ event: 'error', message: 'SDK 未返回有效的 AppID/AppSecret' });
      finish(1);
      return;
    }
    emit({ event: 'success', app_id: first.appId, app_secret: first.appSecret });
    finish(0);
  },
  onFailure(err) {
    emit({ event: 'error', message: (err && err.message) || String(err) });
    finish(1);
  },
}, { displayQrCodeToConsole: false, source: 'GroupGuard' });

function cancel() {
  try { stop(); } catch (_) { /* 已结束 */ }
  finish(0);
}

process.stdin.resume();
process.stdin.on('data', (buf) => {
  if (String(buf).trim() === 'cancel') cancel();
});
process.on('SIGTERM', cancel);
process.on('SIGINT', cancel);