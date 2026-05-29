// ===== UI Utils: Toast / Window Control / Theme / Health Check / Email Provider =====

// Toast notification
function showToast(msg, type) {
  // Container
  var container = document.getElementById('toast-container');
  if (!container) {
    container = document.createElement('div');
    container.id = 'toast-container';
    document.body.appendChild(container);
  }

  var toast = document.createElement('div');
  toast.className = 'toast-item' + (type === 'error' ? ' toast-error' : ' toast-success');

  // Icon
  var icon = type === 'error'
    ? '<svg viewBox="0 0 24 24" class="toast-icon"><circle cx="12" cy="12" r="10"/><path d="M15 9l-6 6M9 9l6 6"/></svg>'
    : '<svg viewBox="0 0 24 24" class="toast-icon"><circle cx="12" cy="12" r="10"/><path d="M9 12l2 2 4-4"/></svg>';

  toast.innerHTML = icon + '<span class="toast-msg">' + msg + '</span>' +
    '<div class="toast-progress"><div class="toast-progress-bar"></div></div>';

  container.appendChild(toast);

  // Trigger enter animation
  requestAnimationFrame(function() { toast.classList.add('show'); });

  // Auto dismiss
  setTimeout(function() {
    toast.classList.remove('show');
    toast.classList.add('hide');
    setTimeout(function() { toast.remove(); }, 400);
  }, 3000);
}

// Window control
function closeApp() {
  try {
    if (window.runtime && window.runtime.Quit) { window.runtime.Quit(); }
    else { window.close(); }
  } catch (e) { console.error('Failed to close window:', e); }
}

function minimizeApp() {
  try {
    if (window.runtime && window.runtime.WindowMinimise) { window.runtime.WindowMinimise(); }
  } catch (e) { console.error('Failed to minimize window:', e); }
}

function maximizeApp() {
  try {
    if (window.runtime && window.runtime.WindowToggleMaximise) { window.runtime.WindowToggleMaximise(); }
  } catch (e) { console.error('Failed to maximize window:', e); }
}

// Theme toggle (View Transition circular expansion animation)
function toggleTheme(e) {
  // Inject style to disable all transitions, prevent theme switch flicker
  var lockStyle = document.createElement('style');
  lockStyle.textContent = '*, *::before, *::after { transition-duration: 0s !important; }';
  document.head.appendChild(lockStyle);

  var applyTheme = function() {
    var html = document.documentElement;
    var isDark = html.getAttribute('data-theme') === 'dark';
    if (isDark) {
      html.removeAttribute('data-theme');
      localStorage.setItem('kiro-theme', 'light');
      document.getElementById('theme-icon-light').style.display = '';
      document.getElementById('theme-icon-dark').style.display = 'none';
    } else {
      html.setAttribute('data-theme', 'dark');
      localStorage.setItem('kiro-theme', 'dark');
      document.getElementById('theme-icon-light').style.display = 'none';
      document.getElementById('theme-icon-dark').style.display = '';
    }
  };

  var unlockTransitions = function() {
    setTimeout(function() { lockStyle.remove(); }, 100);
  };

  // Fall back to direct toggle if View Transition not supported
  if (!document.startViewTransition) {
    applyTheme();
    unlockTransitions();
    return;
  }

  var transition = document.startViewTransition(applyTheme);
  transition.finished.then(unlockTransitions);
  transition.ready.then(function() {
    var clientX = 0;
    var clientY = innerHeight;
    var radius = Math.hypot(
      Math.max(clientX, innerWidth - clientX),
      Math.max(clientY, innerHeight - clientY)
    );
    document.documentElement.animate(
      { clipPath: [
        'circle(0% at ' + clientX + 'px ' + clientY + 'px)',
        'circle(' + radius + 'px at ' + clientX + 'px ' + clientY + 'px)'
      ]},
      {
        duration: 500,
        easing: 'ease-in-out',
        pseudoElement: '::view-transition-new(root)'
      }
    );
  });
}

// Restore theme
(function() {
  var saved = localStorage.getItem('kiro-theme');
  if (saved === 'dark') {
    document.documentElement.setAttribute('data-theme', 'dark');
    var light = document.getElementById('theme-icon-light');
    var dark = document.getElementById('theme-icon-dark');
    if (light) light.style.display = 'none';
    if (dark) dark.style.display = '';
  }
})();

// Keyboard shortcuts
document.addEventListener('keydown', function(e) {
  // Ctrl+Enter start task
  if (e.ctrlKey && e.key === 'Enter') {
    e.preventDefault();
    if (!document.getElementById('btn-start').disabled) startTask();
  }
  // Esc stop task
  if (e.key === 'Escape') {
    if (!document.getElementById('btn-stop').disabled) stopTask();
  }
});

// Currently selected email provider
var selectedEmailProvider = 'outlook';
var selectedMoeMailDomains = [];
var allMoeMailDomains = []; // Store all available domains and their config mappings

// HTML escape function
function escapeHtml(text) {
  const div = document.createElement('div');
  div.textContent = text;
  return div.innerHTML;
}

// Initialize email provider selection (called on page load)
function initEmailProviderSelection() {
  // Default to Outlook
  selectEmailProvider('outlook');
}

// Select email provider
function selectEmailProvider(provider) {
  selectedEmailProvider = provider;

  // Update button styles
  const outlookBtn = document.querySelector('label[onclick*="outlook"]');
  const moemailBtn = document.querySelector('label[onclick*="moemail"]');

  if (provider === 'outlook') {
    outlookBtn.style.borderColor = 'var(--primary)';
    outlookBtn.style.background = 'rgba(59, 130, 246, 0.1)';
    moemailBtn.style.borderColor = 'var(--border)';
    moemailBtn.style.background = 'transparent';
  } else {
    outlookBtn.style.borderColor = 'var(--border)';
    outlookBtn.style.background = 'transparent';
    moemailBtn.style.borderColor = 'var(--primary)';
    moemailBtn.style.background = 'rgba(59, 130, 246, 0.1)';
  }

  // Show/hide MoeMail config selection
  const moemailConfigDiv = document.getElementById('moemail-config-select');
  const hintDiv = document.getElementById('email-provider-hint');

  if (provider === 'moemail') {
    moemailConfigDiv.style.display = 'block';
    hintDiv.textContent = 'Register using MoeMail temporary email. A new email is generated for each task.';
    loadMoeMailDomainsToList();
  } else {
    moemailConfigDiv.style.display = 'none';
    hintDiv.textContent = 'Register using Microsoft email. Configure proxy in Settings.';
  }
}

// Load MoeMail domains to list
async function loadMoeMailDomainsToList() {
  const listDiv = document.getElementById('cfg-moemail-domains-list');
  if (!listDiv) return;

  listDiv.innerHTML = '<div style="text-align:center;color:var(--text-muted);font-size:12px;padding:12px;">Loading...</div>';

  try {
    const configs = await window.go.main.App.GetMoeMailConfigs();

    if (!configs || configs.length === 0) {
      listDiv.innerHTML = '<div style="text-align:center;color:var(--text-muted);font-size:12px;padding:12px;">No configs. Please add in Settings first.</div>';
      return;
    }

    let configStatus = {};
    try {
      const saved = localStorage.getItem('moemail-config-status');
      if (saved) configStatus = JSON.parse(saved);
    } catch (e) {}

    allMoeMailDomains = [];
    const domainConfigMap = {};

    for (const cfg of configs) {
      const status = configStatus[cfg.name];
      if (status && status.tested && status.success && status.domains && status.domains.length > 0) {
        for (const domain of status.domains) {
          if (!domainConfigMap[domain]) domainConfigMap[domain] = [];
          domainConfigMap[domain].push(cfg);
        }
      }
    }

    allMoeMailDomains = Object.keys(domainConfigMap).map(domain => ({
      domain: domain,
      configs: domainConfigMap[domain]
    }));

    if (allMoeMailDomains.length === 0) {
      listDiv.innerHTML = '<div style="text-align:center;color:var(--text-muted);font-size:12px;padding:12px;">No available domains. Please test configs first.</div>';
      return;
    }

    let html = `
      <div class="domain-mode-row">
        <div class="domain-mode-btn selected" data-domain="__random__" onclick="toggleMoeMailDomain('__random__')">
          <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="16 3 21 3 21 8"/><line x1="4" y1="20" x2="21" y2="3"/><polyline points="21 16 21 21 16 21"/><line x1="15" y1="15" x2="21" y2="21"/><line x1="4" y1="4" x2="9" y2="9"/></svg>
          Random
        </div>
        <div class="domain-mode-btn" data-domain="__all__" onclick="toggleMoeMailDomain('__all__')">
          <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 014-4h14"/><polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 01-4 4H3"/></svg>
          Round Robin
        </div>
      </div>
      <div class="domain-chips-wrap">
    `;

    html += allMoeMailDomains.map((item) => {
      return `<div class="domain-chip" data-domain="${escapeHtml(item.domain)}" onclick="toggleMoeMailDomain('${escapeHtml(item.domain)}')" title="${item.configs.length} config(s)">${escapeHtml(item.domain)}</div>`;
    }).join('');

    html += '</div>';

    listDiv.innerHTML = html;
    selectedMoeMailDomains = ['__random__'];
    updateDomainOptionStyles();

  } catch (e) {
    console.error('Failed to load MoeMail domains:', e);
    listDiv.innerHTML = '<div style="text-align:center;color:var(--danger);font-size:12px;padding:12px;">Failed to load</div>';
  }
}

// Update domain option visual states
function updateDomainOptionStyles() {
  document.querySelectorAll('.domain-mode-btn').forEach(el => {
    const domain = el.getAttribute('data-domain');
    el.classList.toggle('selected', selectedMoeMailDomains.includes(domain));
  });
  document.querySelectorAll('.domain-chip').forEach(el => {
    const domain = el.getAttribute('data-domain');
    el.classList.toggle('selected', selectedMoeMailDomains.includes(domain));
  });
}

// Toggle domain selection
function toggleMoeMailDomain(domain, el) {
  const isSelected = selectedMoeMailDomains.includes(domain);

  if (domain === '__random__' || domain === '__all__') {
    if (isSelected) {
      selectedMoeMailDomains = selectedMoeMailDomains.filter(d => d !== domain);
    } else {
      selectedMoeMailDomains = [domain];
    }
  } else {
    // Clicking specific domain: clear __random__ and __all__ first
    selectedMoeMailDomains = selectedMoeMailDomains.filter(d => d !== '__random__' && d !== '__all__');
    if (isSelected) {
      selectedMoeMailDomains = selectedMoeMailDomains.filter(d => d !== domain);
    } else {
      selectedMoeMailDomains.push(domain);
    }
  }

  updateDomainOptionStyles();
}

// Select all domains
function selectAllMoeMailDomains() {
  selectedMoeMailDomains = allMoeMailDomains.map(item => item.domain);
  updateDomainOptionStyles();
}

// Close task modal
function closeKiroTaskModal() {
  document.getElementById('kiro-task-modal').classList.remove('show');
}

// ===== Modal overlay close logic (only close when both mousedown and mouseup are on the overlay) =====
(function() {
  var modalCloseMap = {
    'kiro-task-modal': function() { closeKiroTaskModal(); },
    'outlook-modal': function() { if (typeof closeOutlookModal === 'function') closeOutlookModal(); },
    'moemail-modal': function() { if (typeof closeMoeMailModal === 'function') closeMoeMailModal(); }
  };

  var mouseDownTarget = null;

  Object.keys(modalCloseMap).forEach(function(id) {
    var overlay = document.getElementById(id);
    if (!overlay) return;

    overlay.addEventListener('mousedown', function(e) {
      mouseDownTarget = e.target;
    });

    overlay.addEventListener('mouseup', function(e) {
      if (mouseDownTarget === overlay && e.target === overlay) {
        modalCloseMap[id]();
      }
      mouseDownTarget = null;
    });
  });
})();

