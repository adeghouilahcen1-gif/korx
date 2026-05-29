// ===== Task Control + Update System + Status Polling =====

function formatTime(seconds) {
  seconds = Math.round(seconds);
  if (seconds < 60) return seconds + 's';
  var m = Math.floor(seconds / 60);
  var s = seconds % 60;
  if (m < 60) return m + 'm ' + s + 's';
  var h = Math.floor(m / 60);
  m = m % 60;
  return h + 'h ' + m + 'm';
}

// Task modal (kept for compatibility, migrated to register page)
function openKiroTaskModal() { switchPage('register'); }
function closeKiroTaskModal() {}

var updateInfo = null;
var _prevRunning = false;
window._kiroLogs = [];

function _escapeLogHtml(s) {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

// Parse a log line into HTML with highlighted spans.
// Pattern: "HH:MM:SS [prefix] [step] rest"
function _formatLogLine(line) {
  var raw = line.replace(/\r?\n$/, '');
  if (!raw) return '';

  // Line-level classification
  var low = raw.toLowerCase();
  var cls = 'log-line';
  if (raw.indexOf('注册成功') >= 0 || raw.indexOf('已验活') >= 0 || raw.indexOf('[OK]') >= 0 || raw.indexOf('registered') >= 0 || raw.indexOf('verified') >= 0) {
    cls += ' log-line-success';
  } else if (raw.indexOf('失败') >= 0 || raw.indexOf('错误') >= 0 || raw.indexOf('异常') >= 0 ||
             raw.indexOf('被拦截') >= 0 || raw.indexOf('被封') >= 0 || raw.indexOf('blocked') >= 0 ||
             low.indexOf('error') >= 0 || low.indexOf('failed') >= 0) {
    cls += ' log-line-error';
  } else if (raw.indexOf('⚠') >= 0 || raw.indexOf('熔断') >= 0 || raw.indexOf('重试') >= 0 || low.indexOf('retry') >= 0 || low.indexOf('warn') >= 0) {
    cls += ' log-line-warn';
  } else if (raw.indexOf('[DEBUG]') >= 0) {
    cls += ' log-line-debug';
  }

  // Segment highlighting: timestamp + [tag] + [step] + rest
  var html = '';
  var rest = raw;

  var m = rest.match(/^(\d{2}:\d{2}:\d{2})\s*/);
  if (m) {
    html += '<span class="log-time">' + _escapeLogHtml(m[1]) + '</span>';
    rest = rest.slice(m[0].length);
  }

  // Match [xxx] prefixes, all bracket tags after timestamp
  while (true) {
    var t = rest.match(/^(\[[^\]]+\])\s*/);
    if (!t) break;
    var label = t[1];
    // Pure numeric steps like [1] [12.5] use step color, others use tag color
    var inner = label.slice(1, -1);
    var isStep = /^\d+(\.\d+)?(\/\d+)?$/.test(inner);
    html += '<span class="' + (isStep ? 'log-step' : 'log-tag') + '">' +
      _escapeLogHtml(label) + '</span>';
    rest = rest.slice(t[0].length);
  }

  html += _escapeLogHtml(rest);
  return '<span class="' + cls + '">' + html + '</span>';
}

function renderUnifiedLogs() {
  var box = document.getElementById('unified-log-box');
  if (!box) return;

  // Bind line-level click-to-copy on first render (event delegation, survives innerHTML rewrites)
  if (!box.dataset.copyBound) {
    box.addEventListener('click', function(e) {
      var line = e.target.closest('.log-line');
      if (!line || !box.contains(line)) return;
      // If user is selecting text, prioritize selection over line copy
      var sel = window.getSelection && window.getSelection();
      if (sel && sel.toString().length > 0) return;
      var text = line.textContent.replace(/\u00A0/g, ' ').trim();
      if (!text) return;
      navigator.clipboard.writeText(text).then(function() {
        line.classList.add('log-copied');
        setTimeout(function() { line.classList.remove('log-copied'); }, 600);
        if (typeof showToast === 'function') showToast('Copied', 'success');
      }).catch(function(err) {
        if (typeof showToast === 'function') showToast('Copy failed: ' + err.message, 'error');
      });
    });
    box.dataset.copyBound = '1';
  }

  var wasAtBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 50;

  var logs = window._kiroLogs || [];
  var html;
  if (!logs.length) {
    html = '<span style="color:var(--text-muted);">No logs</span>';
  } else {
    html = logs.map(function(l) {
      return _formatLogLine(l.replace(/^\s+/, ''));
    }).join('\n');
  }

  if (box.innerHTML !== html) {
    box.innerHTML = html;
    if (wasAtBottom) box.scrollTop = box.scrollHeight;
  }
}

function copyLogs() {
  var box = document.getElementById('unified-log-box');
  if (!box) return;
  
  var text = box.textContent;
  if (!text || text === 'No logs') {
    showToast('No logs to copy', 'error');
    return;
  }
  
  navigator.clipboard.writeText(text).then(function() {
    showToast('Logs copied to clipboard', 'success');
  }).catch(function(e) {
    showToast('Copy failed: ' + e.message, 'error');
  });
}

function notifyTaskComplete(taskName, success, failed, total) {
  var msg = taskName + ' task complete! Success ' + success + ' / Failed ' + failed + ' / Total ' + total;
  showToast(msg, success > 0 ? 'success' : 'error');
  // Sound alert (3 short beeps), controlled by settings toggle
  var soundEnabled = document.getElementById('cfg-sound');
  if (soundEnabled && soundEnabled.checked) {
    try {
      var ctx = new (window.AudioContext || window.webkitAudioContext)();
      [0, 200, 400].forEach(function(delay) {
        var osc = ctx.createOscillator();
        var gain = ctx.createGain();
        osc.connect(gain);
        gain.connect(ctx.destination);
        osc.frequency.value = 880;
        gain.gain.value = 0.3;
        osc.start(ctx.currentTime + delay / 1000);
        osc.stop(ctx.currentTime + delay / 1000 + 0.1);
      });
    } catch(e) {}
  }
}

async function startTask() {
  try {
    var cfg = getFormConfig();

    if (cfg.useOutlook) {
      saveConfig();
    }

    var result = await window.go.main.App.StartTask(cfg);
    if (result.error) {
      showToast(result.error, 'error');
      return;
    }
    updateUIStatus(true);
    showToast('Task started');
  } catch(e) {
    showToast('Start failed: ' + e.message, 'error');
  }
}

var _confirmCallback = null;

function showConfirmModal(title, message, btnText, callback) {
  document.getElementById('confirm-title').textContent = title;
  document.getElementById('confirm-message').textContent = message;
  document.getElementById('confirm-action-btn').textContent = btnText || 'Confirm';
  _confirmCallback = callback;
  document.getElementById('confirm-modal').classList.add('show');
}

function closeConfirmModal() {
  document.getElementById('confirm-modal').classList.remove('show');
  _confirmCallback = null;
}

function confirmAction() {
  var cb = _confirmCallback;
  closeConfirmModal();
  if (cb) cb();
}

async function stopTask() {
  try {
    var result = await window.go.main.App.StopTask();
    if (result.error) { 
      showToast(result.error, 'error'); 
      return; 
    }
    document.getElementById('btn-stop').disabled = true;
    showToast('Stopping task...');
  } catch(e) {
    showToast('Stop failed: ' + (e.message || e), 'error');
  }
}

// ===== Update System =====

if (window.runtime) {
  window.runtime.EventsOn('update-available', function(data) {
    updateInfo = data;
    showUpdateModal(data);
  });
  window.runtime.EventsOn('update-progress', function(progress, downloaded, total) {
    updateDownloadProgress(progress, downloaded, total);
  });
}

function showUpdateModal(data) {
  document.getElementById('update-current-version').textContent = data.currentVersion || '-';
  document.getElementById('update-latest-version').textContent = data.latestVersion || data.version || '-';
  document.getElementById('update-release-date').textContent = data.releaseDate || '-';
  document.getElementById('update-changelog').textContent = data.changelog || '-';

  // Save release page URL for "Go to Download" button
  window._latestReleaseURL = data.releaseURL || 'https://github.com/huey1in/kirox/releases/latest';

  document.getElementById('update-modal').classList.add('show');
}

async function closeUpdateModal() {
  document.getElementById('update-modal').classList.remove('show');
}

function openReleasePage() {
  var url = window._latestReleaseURL || 'https://github.com/huey1in/kirox/releases/latest';
  if (window.go && window.go.main && window.go.main.App && window.go.main.App.OpenURL) {
    window.go.main.App.OpenURL(url);
  } else {
    window.open(url, '_blank');
  }
}

async function checkUpdateManually() {
  try {
    var result = await window.go.main.App.CheckUpdate();
    if (result.error) {
      showToast(result.error, 'error');
      return;
    }
    if (result.hasUpdate) {
      updateInfo = result;
      showUpdateModal(result);
    } else {
      showToast('Already on the latest version');
    }
  } catch(e) {
    showToast('Update check failed: ' + e.message, 'error');
  }
}

// ===== Status Polling =====

var lastOutlookUpdate = 0;
setInterval(async function() {
  try {
    var s = await window.go.main.App.GetStatus();
    updateUIStatus(s.running);
    // Register page status badge
    var regBadge = document.getElementById('reg-status-badge');
    if (regBadge) {
      regBadge.textContent = s.running ? 'Running' : 'Idle';
      regBadge.className = 'db-badge ' + (s.running ? 'db-badge-running' : 'db-badge-idle');
    }
    document.getElementById('st-progress').textContent = s.completed + '/' + s.total;
    document.getElementById('st-success').textContent = s.success;
    document.getElementById('st-failed').textContent = s.failed;
    if (s.elapsed > 0) document.getElementById('st-elapsed').textContent = formatTime(s.elapsed);
    var pct = s.total > 0 ? Math.round(s.completed / s.total * 100) : 0;
    document.getElementById('progress-bar').style.width = pct + '%';
    // Detect task completion
    if (_prevRunning && !s.running && s.completed > 0) {
      notifyTaskComplete('Kiro', s.success, s.failed, s.completed);
    }
    _prevRunning = s.running;
    // Status indicator
    var dot = document.getElementById('st-dot');
    if (s.running) { dot.classList.add('running'); } else { dot.classList.remove('running'); }
    // Average time
    var avgEl = document.getElementById('st-avg');
    if (s.completed > 0 && s.elapsed > 0) {
      avgEl.textContent = (s.elapsed / s.completed).toFixed(1) + 's';
    } else {
      avgEl.textContent = '-';
    }
    // Success rate
    var rateEl = document.getElementById('st-rate');
    if (s.completed > 0) {
      rateEl.textContent = Math.round(s.success / s.completed * 100) + '%';
      rateEl.style.color = s.success > 0 ? 'var(--success)' : 'var(--danger)';
    } else {
      rateEl.textContent = '-';
      rateEl.style.color = '';
    }
    // Estimated remaining
    var etaEl = document.getElementById('st-eta');
    if (s.running && s.completed > 0 && s.total > s.completed) {
      var avgTime = s.elapsed / s.completed;
      var remaining = (s.total - s.completed) * avgTime;
      etaEl.textContent = formatTime(remaining);
    } else {
      etaEl.textContent = '-';
    }
  } catch(e) {}
  try {
    var kiroLogs = await window.go.main.App.GetLogs() || [];
    window._kiroLogs = kiroLogs;
    renderUnifiedLogs();
  } catch(e) {}

  var now = Date.now();
  if (now - lastOutlookUpdate > 2000) {
    lastOutlookUpdate = now;
    var outlookModal = document.getElementById('outlook-modal');
    if (outlookModal && outlookModal.classList.contains('show')) {
      await loadOutlookAccountsList();
    }
  }
}, 2000);
