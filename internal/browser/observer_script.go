package browser

// ObserverScript is injected into Chromium pages via CDP (Page.addScriptToEvaluateOnNewDocument)
// and sends structured telemetry back to Go via window.MuseWebBridge(JSON.stringify(...)).
// Ported faithfully from gustitriprayoga/muse-multi (MuseWebViewManager.kt).
const ObserverScript = `(function() {
  if (!location.hostname || location.hostname.indexOf('muse.ai') === -1) return;
  if (window.__museWebObserverBootstrapped) return;
  window.__museWebObserverBootstrapped = true;

  var FALLBACK_SUB_ACTION_ID = '406cd44441421b58cea8309747129141947de9f499';

  function sendBridge(type, payload) {
    try {
      if (typeof window.MuseWebBridge === 'function') {
        window.MuseWebBridge(JSON.stringify({ type: type, payload: payload }));
      }
    } catch (e) {}
  }

  function parseSubscriptionObject(sub) {
    if (!sub || typeof sub !== 'object') return null;
    var usage = sub.usage || {};
    var weeklyPct = typeof usage.percentUsed === 'number' ? Math.round(usage.percentUsed) : null;
    if (weeklyPct === null && typeof sub.usageRowValueLabel === 'string') {
      var wm = sub.usageRowValueLabel.match(/(\d{1,3})\s*%/);
      if (wm) weeklyPct = parseInt(wm[1], 10);
    }

    var resetText = '';
    if (typeof sub.statusSubtitle === 'string' && sub.statusSubtitle.trim()) {
      resetText = sub.statusSubtitle
        .replace(/^weekly\s+limit\s+resets?(?:\s+on)?\s+/i, '')
        .replace(/^resets?(?:\s+on)?\s+/i, '')
        .trim();
    } else if (typeof usage.resetsAt === 'number' && usage.resetsAt > 0) {
      try {
        var d = new Date(usage.resetsAt * 1000);
        resetText = d.toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
      } catch (e) {}
    }

    var planName = '';
    if (typeof sub.usageRowLabel === 'string' && sub.usageRowLabel.trim()) {
      planName = sub.usageRowLabel.trim();
    } else if (sub.tier && typeof sub.tier.name === 'string') {
      planName = sub.tier.name.trim();
    }

    var addPct = null;
    var addLeft = '';
    if (typeof sub.topupRowValueLabel === 'string' && sub.topupRowValueLabel.trim()) {
      var am = sub.topupRowValueLabel.match(/(\d{1,3})\s*%\s*used(?:\s*\(([^)]+)\))?/i);
      if (am) {
        addPct = parseInt(am[1], 10);
        if (am[2]) addLeft = am[2].trim();
      } else {
        addLeft = sub.topupRowValueLabel.trim();
      }
    }
    if (addPct === null && typeof sub.topupTotal === 'number' && sub.topupTotal > 0 && typeof sub.topupBalance === 'number') {
      addPct = Math.max(0, Math.min(100, Math.round((1 - (sub.topupBalance / sub.topupTotal)) * 100)));
    }
    var addPermanent = !!(
      (typeof sub.topupTotal === 'number' && sub.topupTotal > 0) ||
      (typeof sub.topupBalance === 'number' && sub.topupBalance > 0) ||
      (typeof sub.topupRowLabel === 'string' && sub.topupRowLabel.trim())
    );

    if (weeklyPct === null && addPct === null) return null;
    return {
      plan_name: planName,
      weekly_used_percent: weeklyPct,
      weekly_reset_text: resetText,
      additional_used_percent: addPct,
      additional_left_text: addLeft,
      additional_permanent: addPermanent
    };
  }

  function parseRscText(text) {
    if (!text || text.indexOf('"subscription"') === -1) return null;
    var lines = text.split(/\r?\n/);
    for (var i = 0; i < lines.length; i++) {
      var line = lines[i].trim();
      var colonIdx = line.indexOf(':');
      var jsonPart = colonIdx > 0 && colonIdx <= 4 ? line.slice(colonIdx + 1) : line;
      if (jsonPart.charAt(0) !== '{') continue;
      try {
        var parsed = JSON.parse(jsonPart);
        if (parsed && parsed.subscription) {
          return parseSubscriptionObject(parsed.subscription);
        }
      } catch (e) {}
    }
    return null;
  }

  function extractDomUsage() {
    var body = document.body;
    if (!body) return null;
    var rawText = body.innerText || '';
    if (!rawText || (rawText.indexOf('% used') === -1 && rawText.indexOf('Weekly limit') === -1)) {
      return null;
    }

    var lines = rawText.split(/\r?\n/).map(function(s) { return s.trim(); }).filter(Boolean);
    var usageIdx = -1;
    for (var i = 0; i < lines.length; i++) {
      if (/^usage$/i.test(lines[i])) {
        usageIdx = i;
        break;
      }
    }

    var slice = usageIdx >= 0 ? lines.slice(usageIdx + 1, usageIdx + 24) : lines;
    var endIdx = slice.length;
    for (var j = 0; j < slice.length; j++) {
      if (/^(language|appearance|meta account|redeem invite code)$/i.test(slice[j])) {
        endIdx = j;
        break;
      }
    }
    var block = slice.slice(0, endIdx);
    var addIdx = -1;
    for (var k = 0; k < block.length; k++) {
      if (/additional\s+tokens/i.test(block[k])) {
        addIdx = k;
        break;
      }
    }

    var weeklyLines = addIdx >= 0 ? block.slice(0, addIdx) : block;
    var addLines = addIdx >= 0 ? block.slice(addIdx) : [];

    var weeklyText = weeklyLines.join('\n');
    var addText = addLines.join('\n');

    var weeklyPctMatch = weeklyText.match(/(\d{1,3})\s*%\s*used/i);
    var weeklyResetMatch = weeklyText.match(/weekly\s+limit\s+resets?(?:\s+on)?\s+([^\n]+)/i);
    var planName = '';
    for (var p = 0; p < weeklyLines.length; p++) {
      var line = weeklyLines[p];
      if (/%|\bweekly\b|\bupgrade\b|\bnever expires\b/i.test(line)) continue;
      if (line.length >= 2 && line.length <= 36) {
        planName = line;
        break;
      }
    }

    var addPctMatch = addText.match(/(\d{1,3})\s*%\s*used(?:\s*\(([^)]+)\))?/i);
    var addLeftMatch = addText.match(/\(([^)]*(?:left|tokens)[^)]*)\)/i);
    var addPermanent = /never\s+expires/i.test(addText);

    var weeklyPct = weeklyPctMatch ? parseInt(weeklyPctMatch[1], 10) : null;
    var addPct = addPctMatch ? parseInt(addPctMatch[1], 10) : null;
    if (weeklyPct === null && addPct === null) return null;

    return {
      plan_name: planName,
      weekly_used_percent: weeklyPct,
      weekly_reset_text: weeklyResetMatch ? weeklyResetMatch[1].trim() : '',
      additional_used_percent: addPct,
      additional_left_text: addPctMatch && addPctMatch[2]
        ? addPctMatch[2].trim()
        : (addLeftMatch ? addLeftMatch[1].trim() : ''),
      additional_permanent: addPermanent
    };
  }

  function emitQuota(parsed, isManual) {
    if (!parsed) return false;
    var key = JSON.stringify(parsed);
    if (isManual || window.__museLastUsagePayload !== key) {
      window.__museLastUsagePayload = key;
      sendBridge('usage', { quota: parsed, is_manual: !!isManual });
    }
    return true;
  }

  async function resolveSubscriptionActionId() {
    if (window.__museSubActionId) return window.__museSubActionId;
    try {
      var scripts = document.querySelectorAll('script[src*="/_next/static/"]');
      for (var i = 0; i < scripts.length; i++) {
        var src = scripts[i].src;
        if (!src) continue;
        try {
          var res = await window.__museRawFetch(src, { cache: 'force-cache' });
          var txt = await res.text();
          var m = txt.match(/["']([0-9a-f]{40,42})["'][^;\n]{0,120}"fetchSubscriptionAction"/);
          if (m && m[1]) {
            window.__museSubActionId = m[1];
            return m[1];
          }
        } catch (e) {}
      }
    } catch (e) {}
    return FALLBACK_SUB_ACTION_ID;
  }

  async function fetchSessionStatusDirect() {
    try {
      var res = await window.__museRawFetch('/api/session', { credentials: 'include' });
      if (res.status === 401) {
        sendBridge('session', { vm_state: '', vm_name: '', expired: true });
        return false;
      }
      if (res.ok) {
        var sData = await res.json();
        sendBridge('session', {
          vm_state: sData && (sData.vm_state || sData.status) ? String(sData.vm_state || sData.status) : '',
          vm_name: sData && sData.vm_name ? String(sData.vm_name) : '',
          expired: false
        });
        return true;
      }
    } catch (e) {}
    return false;
  }

  async function fetchQuotaDirect(isManual) {
    if (window.__museQuotaFetching) return false;
    window.__museQuotaFetching = true;
    try {
      var actionId = await resolveSubscriptionActionId();
      var res = await window.__museRawFetch('/', {
        method: 'POST',
        credentials: 'include',
        headers: {
          'Accept': 'text/x-component',
          'Content-Type': 'text/plain;charset=UTF-8',
          'Next-Action': actionId
        },
        body: JSON.stringify([{ includeAgreement: false }])
      });
      if (res && res.status === 401) {
        sendBridge('session', { vm_state: '', vm_name: '', expired: true });
        return false;
      }
      if (res && res.ok) {
        var txt = await res.text();
        var parsed = parseRscText(txt);
        if (parsed) {
          return emitQuota(parsed, isManual);
        }
      }
    } catch (e) {
    } finally {
      window.__museQuotaFetching = false;
    }
    return false;
  }

  window.__museSyncUsageNow = async function(isManual) {
    await fetchSessionStatusDirect();
    var ok = await fetchQuotaDirect(isManual);
    if (!ok) {
      var domParsed = extractDomUsage();
      ok = emitQuota(domParsed, isManual);
    }
    if (!ok && isManual) {
      sendBridge('sync_failed', { reason: 'Belum login atau data kuota tidak ditemukan' });
    }
    return ok;
  };

  if (!window.__museRawFetch) {
    window.__museRawFetch = window.fetch.bind(window);
    window.fetch = async function() {
      var args = arguments;
      var url = typeof args[0] === 'string' ? args[0] : (args[0] && args[0].url) || '';
      var res = await window.__museRawFetch.apply(window, args);
      try {
        var ct = '';
        try { ct = (res.headers && res.headers.get('content-type') || '').toLowerCase(); } catch (e) {}
        if (ct.indexOf('text/event-stream') !== -1 || ct.indexOf('image/') !== -1 || ct.indexOf('video/') !== -1 || ct.indexOf('audio/') !== -1 || ct.indexOf('octet-stream') !== -1 || ct.indexOf('wasm') !== -1) {
          if (/\/api\/hatch\/.*(chat|message|run|agent|stream)/i.test(url)) {
            if (window.__musePostChatTimer) clearTimeout(window.__musePostChatTimer);
            window.__musePostChatTimer = setTimeout(function() {
              window.__museSyncUsageNow(false);
            }, 3000);
          }
          return res;
        }
        if (url && url.indexOf('/api/session') !== -1) {
          var sClone = res.clone();
          sClone.json().then(function(sData) {
            sendBridge('session', {
              vm_state: sData && (sData.vm_state || sData.status) ? String(sData.vm_state || sData.status) : '',
              vm_name: sData && sData.vm_name ? String(sData.vm_name) : '',
              expired: res.status === 401
            });
          }).catch(function() {
            if (res.status === 401) {
              sendBridge('session', { vm_state: '', vm_name: '', expired: true });
            }
          });
        } else if (res.status === 401 && url && url.indexOf('muse.ai') !== -1) {
          sendBridge('session', { vm_state: '', vm_name: '', expired: true });
        }
        if (url && (url === '/' || url.indexOf('muse.ai/') !== -1) && url.indexOf('/api/falco') === -1 && ct.indexOf('text/x-component') !== -1) {
          var clone = res.clone();
          clone.text().then(function(txt) {
            var subParsed = parseRscText(txt);
            if (subParsed) {
              emitQuota(subParsed, false);
            }
          }).catch(function() {});
        }
      } catch (e) {}
      return res;
    };
  }

  function installObservers() {
    if (!document.body) {
      setTimeout(installObservers, 300);
      return;
    }

    if (!window.__museUsageObserverInstalled) {
      window.__museUsageObserverInstalled = true;
      var timer = null;
      var observer = new MutationObserver(function() {
        if (timer) clearTimeout(timer);
        timer = setTimeout(function() {
          var domParsed = extractDomUsage();
          if (domParsed) emitQuota(domParsed, false);
        }, 500);
      });
      observer.observe(document.body, { childList: true, subtree: true, characterData: true });
    }

    if (!window.__museExtendedObserversInstalled) {
      window.__museExtendedObserversInstalled = true;
      window.__musePageSettled = false;
      window.__museLastAssistantCount = 0;
      window.__museLastIdentity = '';
      window.__museLastApprovals = -1;
      window.__museLastTasksJson = '';

      function detectIdentity() {
        try {
          var t = document.title || '';
          var m = t.match(/Chat\s*[—\-]\s*(.+)$/i);
          var name = m && m[1] ? m[1].trim() : '';
          if (!name) {
            var idEl = document.querySelector('[data-testid="hatch-status-panel-sliding-surface"] [data-testid*="identity"], header [data-testid*="user"]');
            if (idEl && idEl.textContent) name = idEl.textContent.trim().split('\n')[0].trim();
          }
          if (name && name !== window.__museLastIdentity) {
            window.__museLastIdentity = name;
            sendBridge('identity', { name: name });
          }
        } catch (e) {}
      }

      function detectPanelState() {
        try {
          var panel = document.querySelector('[data-testid="hatch-status-panel-sliding-surface"]');
          if (!panel) return;
          var text = panel.innerText || '';
          var apprMatch = text.match(/Approvals?\s*\(?(\d+)\)?/i);
          var apprCount = apprMatch ? parseInt(apprMatch[1], 10) : 0;
          if (apprCount !== window.__museLastApprovals) {
            window.__museLastApprovals = apprCount;
            sendBridge('approvals', { count: apprCount });
          }
          var tasks = [];
          var headings = panel.querySelectorAll('h3');
          for (var i = 0; i < headings.length; i++) {
            var ht = (headings[i].textContent || '').trim();
            if (/scheduled tasks?/i.test(ht)) {
              tasks.push(ht);
              var nextEl = headings[i].nextElementSibling;
              if (nextEl) {
                var items = nextEl.querySelectorAll('li, [role="listitem"], p');
                for (var j = 0; j < items.length && tasks.length < 6; j++) {
                  var it = (items[j].textContent || '').trim();
                  if (it) tasks.push(it);
                }
              }
            }
          }
          var tJson = JSON.stringify(tasks);
          if (tJson !== window.__museLastTasksJson) {
            window.__museLastTasksJson = tJson;
            sendBridge('tasks', { tasks: tasks });
          }
        } catch (e) {}
      }

      function detectIncomingAssistant() {
        try {
          var msgs = document.querySelectorAll('[aria-label*="Assistant message" i], [data-testid*="assistant-message" i]');
          var count = msgs.length;
          if (!window.__musePageSettled) {
            window.__museLastAssistantCount = count;
            return;
          }
          if (count > window.__museLastAssistantCount) {
            window.__museLastAssistantCount = count;
            var last = msgs[count - 1];
            var preview = last && last.innerText ? last.innerText.trim().slice(0, 140) : 'Pesan baru dari Muse';
            sendBridge('incoming_message', { preview: preview });
          }
        } catch (e) {}
      }

      setTimeout(function() {
        window.__musePageSettled = true;
        detectIdentity();
        detectPanelState();
        var msgs = document.querySelectorAll('[aria-label*="Assistant message" i], [data-testid*="assistant-message" i]');
        window.__museLastAssistantCount = msgs.length;
      }, 2500);

      var extTimer = null;
      var extObserver = new MutationObserver(function() {
        if (extTimer) clearTimeout(extTimer);
        extTimer = setTimeout(function() {
          detectIdentity();
          detectPanelState();
          detectIncomingAssistant();
        }, 600);
      });
      extObserver.observe(document.body, { childList: true, subtree: true, characterData: true });
    }

    if (!window.__museInitialSyncScheduled) {
      window.__museInitialSyncScheduled = true;
      var runInitialSync = function() {
        setTimeout(function() {
          window.__museSyncUsageNow(false);
        }, 3000);
      };
      if (document.readyState === 'complete') {
        runInitialSync();
      } else {
        window.addEventListener('load', runInitialSync, { once: true });
      }
    }
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', installObservers);
  } else {
    installObservers();
  }
})();`
