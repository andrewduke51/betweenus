'use strict';
const el = id => document.getElementById(id);
const say = text => { el('status').textContent = text; };
const encode = bytes => btoa(String.fromCharCode(...new Uint8Array(bytes)));
const decode = text => Uint8Array.from(atob(text), c => c.charCodeAt(0));
let fragment = location.hash.slice(1);
if (fragment) history.replaceState(null, '', '/');
el(fragment ? 'open' : 'compose').hidden = false;
window.addEventListener('hashchange', () => location.reload());
window.addEventListener('pagehide', () => {
  fragment = "";
  for (const id of ['message','link']) el(id).value = '';
  el('plain').textContent = '';
});
async function post(path, body) {
  return fetch(path, {
    method:'POST', credentials:'omit', redirect:'error', cache:'no-store',
    headers:{'Content-Type':'application/json'}, body:JSON.stringify(body),
    signal:AbortSignal.timeout(12000)
  });
}
function unavailable(response) {
  say(response?.status === 429 ? 'Too many attempts. Wait a minute.' :
    'Connection or service problem. A reveal may already have been consumed. Try again.');
}
el('create').onclick = async function () {
  const bytes = new TextEncoder().encode(el('message').value);
  if (!bytes.length || bytes.length > 4096) return say('Enter 1 to 4096 bytes.');
  this.disabled = true;
  say('');
  try {
    const key = crypto.getRandomValues(new Uint8Array(32));
    const iv = crypto.getRandomValues(new Uint8Array(12));
    const aes = await crypto.subtle.importKey('raw',key,'AES-GCM',false,['encrypt']);
    const ciphertext = await crypto.subtle.encrypt({name:'AES-GCM',iv}, aes, bytes);
    const r = await post('/wrap',{nonce:encode(iv), ciphertext:encode(ciphertext), ttl:Number(el('ttl').value)});
    if (!r.ok) return unavailable(r);
    const {token} = await r.json();
    el('link').value = location.origin + '/#' + new URLSearchParams({token,key:encode(key)});
    el('message').value = '';
    el('compose').hidden = true;
    el('share').hidden = false;
  } catch { unavailable(); } finally { this.disabled = false; }
};
el('copy').onclick = async () => {
  try { await navigator.clipboard.writeText(el('link').value); say('Copied.'); }
  catch { el('link').select(); say('Copy the selected link manually.'); }
};
el('reveal').onclick = async function () {
  this.disabled = true;
  say('');
  const params = new URLSearchParams(fragment);
  const token = params.get('token');
  let key;
  try {
    const bytes = decode(params.get('key') || '');
    if (bytes.length !== 32 || !/^[\w.-]{16,512}$/.test(token || '')) throw Error();
    key = await crypto.subtle.importKey('raw',bytes,'AES-GCM',false,['decrypt']);
  } catch { return say('This link is incomplete or malformed.'); }
  let payload;
  try {
    const r = await post('/reveal',{token});
    if (r.status === 410) {
      fragment = "";
      el('title').textContent = 'Poof!';
      el('hint').textContent = 'This link was used, expired or is invalid.';
      this.hidden = true;
      return;
    }
    if (!r.ok) { this.disabled = false; return unavailable(r); }
    payload = await r.json();
    fragment = "";
  } catch { this.disabled = false; return unavailable(); }
  this.hidden = true;
  try {
    const raw = await crypto.subtle.decrypt({name:'AES-GCM',iv:decode(payload.nonce)},key,decode(payload.ciphertext));
    el('plain').textContent = new TextDecoder().decode(raw);
    el("clear").hidden = false;
  } catch { say('The message could not be authenticated. Ask for a new link.'); }
};
el("clear").onclick = () => { el("plain").textContent = ""; location.replace("/"); };

el('ttl').addEventListener('change', () => {
  el('duration').textContent = '· ' + el('ttl').selectedOptions[0].textContent;
});
