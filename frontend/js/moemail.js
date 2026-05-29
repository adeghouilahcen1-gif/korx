// ===== MoeMail Configuration Management =====

let moemailConfigs = [];
let moemailConfigStatus = {}; // Store test status for each config

// Load MoeMail configs
async function loadMoeMailConfigs() {
  try {
    const configs = await window.go.main.App.GetMoeMailConfigs();
    moemailConfigs = configs || [];
    // Load status
    loadMoeMailConfigStatus();
    updateMoeMailUI();
    return configs;
  } catch (e) {
    console.error('[MoeMail] Failed to load configs:', e);
    moemailConfigs = [];
    return [];
  }
}

// Load MoeMail config status
function loadMoeMailConfigStatus() {
  try {
    const saved = localStorage.getItem('moemail-config-status');
    if (saved) {
      moemailConfigStatus = JSON.parse(saved);
    }
  } catch (e) {
    console.error('[MoeMail] Failed to load status:', e);
    moemailConfigStatus = {};
  }
}

// Save MoeMail config status
function saveMoeMailConfigStatus() {
  try {
    localStorage.setItem('moemail-config-status', JSON.stringify(moemailConfigStatus));
  } catch (e) {
    console.error('[MoeMail] Failed to save status:', e);
  }
}

// Update MoeMail UI
function updateMoeMailUI() {
  // Count available configs
  let activeCount = 0;
  moemailConfigs.forEach(cfg => {
    const status = moemailConfigStatus[cfg.name];
    if (status && status.tested && status.success) {
      activeCount++;
    }
  });

  // Update modal count
  const modalCount = document.getElementById('moemail-count');
  if (modalCount) modalCount.textContent = moemailConfigs.length;

  // Update settings page summary
  const summaryEl = document.getElementById('settings-moemail-summary');
  if (summaryEl) {
    if (moemailConfigs.length === 0) {
      summaryEl.textContent = 'Not Configured';
    } else {
      summaryEl.textContent = moemailConfigs.length + ' configured, ' + activeCount + ' available';
    }
  }

  // Update config list
  renderMoeMailConfigList();
}

// Render config list (modal + settings page inline)
function renderMoeMailConfigList() {
  // Modal table
  const tbody = document.getElementById('moemail-config-body');
  if (tbody) {
    if (moemailConfigs.length === 0) {
      tbody.innerHTML = '<tr><td colspan="5" style="text-align:center;color:var(--text-muted);padding:24px;">No configs</td></tr>';
    } else {
      tbody.innerHTML = moemailConfigs.map((cfg, idx) => {
        const status = moemailConfigStatus[cfg.name] || { tested: false };
        let statusHtml = '';
        if (!status.tested) {
          statusHtml = '<span style="color:var(--text-muted);font-weight:600;font-size:12px;">Untested</span>';
        } else if (status.success) {
          statusHtml = '<span style="color:var(--success);font-weight:600;font-size:12px;">Available</span>';
        } else {
          statusHtml = '<span style="color:var(--danger);font-weight:600;font-size:12px;">Unavailable</span>';
        }
        return `<tr>
          <td>${idx + 1}</td>
          <td>${escapeHtml(cfg.name)}</td>
          <td style="font-family:var(--font-mono);font-size:11px;color:var(--text-muted);">${escapeHtml(cfg.url)}</td>
          <td>${statusHtml}</td>
          <td style="text-align:right;white-space:nowrap;">
            <a href="javascript:void(0)" onclick="testMoeMailConfigByIndex(${idx})" style="color:var(--primary);margin-right:12px;font-size:12px;">Test</a>
            <a href="javascript:void(0)" onclick="deleteMoeMailConfig(${idx})" style="color:var(--danger);font-size:12px;">Delete</a>
          </td>
        </tr>`;
      }).join('');
    }
  }

  // Settings page inline list
  const inlineList = document.getElementById('moemail-inline-list');
  if (inlineList) {
    if (moemailConfigs.length === 0) {
      inlineList.innerHTML = `
        <div class="moemail-empty-state">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z"></path>
            <polyline points="22,6 12,13 2,6"></polyline>
          </svg>
          <div>No configs yet. Add a MoeMail config above.</div>
        </div>
      `;
    } else {
      inlineList.innerHTML = moemailConfigs.map((cfg, idx) => {
        const status = moemailConfigStatus[cfg.name] || { tested: false };
        let dotClass = 'untested';
        let statusLabel = 'Untested';
        let statusClass = 'untested';
        let domainsHtml = '';

        if (status.tested && status.success) {
          dotClass = 'success';
          statusLabel = 'Available';
          statusClass = 'success';
          const domains = status.domains || [];
          if (domains.length > 0) {
            domainsHtml = '<div class="moemail-domain-tags">' +
              domains.map(d => '<span class="moemail-domain-tag">' + escapeHtml(d) + '</span>').join('') +
              '</div>';
          }
        } else if (status.tested) {
          dotClass = 'error';
          statusLabel = 'Unavailable';
          statusClass = 'error';
        }

        return `
          <div class="moemail-config-item">
            <div class="moemail-config-main">
              <div class="moemail-status-dot ${dotClass}"></div>
              <div class="moemail-config-info">
                <div class="moemail-config-name">${escapeHtml(cfg.name)}</div>
                <div class="moemail-config-details">
                  <span class="moemail-config-url">${escapeHtml(cfg.url)}</span>
                  <span class="moemail-config-status ${statusClass}">${statusLabel}</span>
                </div>
                ${domainsHtml}
              </div>
            </div>
            <div class="moemail-config-actions">
              <button onclick="testMoeMailConfigByIndex(${idx})" class="btn btn-secondary btn-sm">
                <svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <path d="M22 11.08V12a10 10 0 11-5.93-9.14"/>
                  <polyline points="22 4 12 14.01 9 11.01"/>
                </svg>
                Test
              </button>
              <button onclick="deleteMoeMailConfig(${idx})" class="btn btn-secondary btn-sm" style="color:var(--danger);">
                <svg viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                  <polyline points="3 6 5 6 21 6"/>
                  <path d="M19 6v14a2 2 0 01-2 2H7a2 2 0 01-2-2V6m3 0V4a2 2 0 012-2h4a2 2 0 012 2v2"/>
                </svg>
                Delete
              </button>
            </div>
          </div>
        `;
      }).join('');
    }
  }
}

// Auto-generate config name
function generateMoeMailName() {
  let idx = moemailConfigs.length + 1;
  let name = 'Config ' + idx;
  while (moemailConfigs.some(c => c.name === name)) {
    idx++;
    name = 'Config ' + idx;
  }
  return name;
}

// Inline add MoeMail config
async function inlineAddMoeMail() {
  var name = document.getElementById('moemail-inline-name').value.trim();
  var url = document.getElementById('moemail-inline-url').value.trim();
  var apikey = document.getElementById('moemail-inline-apikey').value.trim();
  if (!url || !apikey) {
    showToast('Please fill in API URL and API Key', 'error');
    return;
  }
  if (!name) {
    name = generateMoeMailName();
  }
  if (moemailConfigs.some(c => c.name === name)) {
    showToast('Config name already exists', 'error');
    return;
  }
  moemailConfigs.push({ name: name, url: url, apiKey: apikey });
  const saveResult = await window.go.main.App.SaveMoeMailConfigs(JSON.stringify(moemailConfigs));
  if (saveResult.error) {
    moemailConfigs.pop();
    showToast('Save failed: ' + saveResult.error, 'error');
    return;
  }
  document.getElementById('moemail-inline-name').value = '';
  document.getElementById('moemail-inline-url').value = '';
  document.getElementById('moemail-inline-apikey').value = '';
  showToast('Added: ' + name);
  updateMoeMailUI();
}

// Inline test MoeMail config
async function inlineTestMoeMail() {
  var url = document.getElementById('moemail-inline-url').value.trim();
  var apikey = document.getElementById('moemail-inline-apikey').value.trim();
  if (!url || !apikey) {
    showToast('Please fill in API URL and Key', 'error');
    return;
  }
  var btn = document.getElementById('moemail-inline-test-btn');
  var statusEl = document.getElementById('moemail-inline-status');
  btn.disabled = true; btn.textContent = 'Testing...';
  statusEl.textContent = '';
  try {
    var result = await window.go.main.App.TestMoeMailConnection(JSON.stringify({url: url, apiKey: apikey}));
    if (result.success) {
      statusEl.style.color = 'var(--success)';
      statusEl.textContent = 'Connected, ' + (result.domainCount || 0) + ' domains';
    } else {
      statusEl.style.color = 'var(--danger)';
      statusEl.textContent = result.error || 'Connection failed';
    }
  } catch(e) {
    statusEl.style.color = 'var(--danger)';
    statusEl.textContent = 'Test failed';
  }
  btn.disabled = false; btn.textContent = 'Test';
}

// Open MoeMail modal
function openMoeMailModal() {
  loadMoeMailConfigs();
  document.getElementById('moemail-modal').classList.add('show');
  // Clear input fields
  document.getElementById('moemail-name').value = '';
  document.getElementById('moemail-url').value = 'https://moemail.app';
  document.getElementById('moemail-apikey').value = '';
  document.getElementById('moemail-test-result').style.display = 'none';
}

// Close MoeMail modal
function closeMoeMailModal() {
  document.getElementById('moemail-modal').classList.remove('show');
}

// Test connection
async function testMoeMailConnection() {
  const name = document.getElementById('moemail-name').value.trim();
  const url = document.getElementById('moemail-url').value.trim();
  const apiKey = document.getElementById('moemail-apikey').value.trim();
  const resultDiv = document.getElementById('moemail-test-result');

  if (!url || !apiKey) {
    resultDiv.style.display = 'block';
    resultDiv.style.color = 'var(--danger)';
    resultDiv.textContent = 'Please fill in URL and API Key';
    return;
  }

  resultDiv.style.display = 'block';
  resultDiv.style.color = 'var(--text-muted)';
  resultDiv.textContent = 'Testing...';

  try {
    const config = { name: name || 'Test', url, apiKey };
    const result = await window.go.main.App.TestMoeMailConnection(JSON.stringify(config));
    
    if (result.error) {
      resultDiv.style.color = 'var(--danger)';
      // Optimize error message display
      let errorMsg = result.error;
      if (errorMsg.includes('403')) {
        errorMsg = 'API Key insufficient permissions, check account permissions or purchase API quota';
      } else if (errorMsg.includes('401')) {
        errorMsg = 'API Key invalid, please verify';
      } else if (errorMsg.includes('404')) {
        errorMsg = 'API URL incorrect, please check the URL';
      } else if (errorMsg.includes('timeout') || errorMsg.includes('connection')) {
        errorMsg = 'Connection timeout, check network or URL';
      }
      resultDiv.textContent = errorMsg;
    } else {
      resultDiv.style.color = 'var(--success)';
      const domains = result.domains || [];
      if (domains.length > 0) {
        resultDiv.textContent = 'Connected! Available domains: ' + domains.join(', ');
      } else {
        resultDiv.textContent = 'Connected!';
      }
    }
  } catch (e) {
    resultDiv.style.color = 'var(--danger)';
    resultDiv.textContent = 'Test failed: ' + e;
  }
}

// Add config
async function addMoeMailConfig() {
  const name = document.getElementById('moemail-name').value.trim();
  const url = document.getElementById('moemail-url').value.trim();
  const apiKey = document.getElementById('moemail-apikey').value.trim();
  const resultDiv = document.getElementById('moemail-test-result');

  if (!name) {
    resultDiv.style.display = 'block';
    resultDiv.style.color = 'var(--danger)';
    resultDiv.textContent = 'Please fill in config name';
    return;
  }

  if (!url || !apiKey) {
    resultDiv.style.display = 'block';
    resultDiv.style.color = 'var(--danger)';
    resultDiv.textContent = 'Please fill in URL and API Key';
    return;
  }

  // Check for duplicate name
  if (moemailConfigs.some(cfg => cfg.name === name)) {
    resultDiv.style.display = 'block';
    resultDiv.style.color = 'var(--danger)';
    resultDiv.textContent = 'Config name already exists';
    return;
  }

  // Test connection first
  resultDiv.style.display = 'block';
  resultDiv.style.color = 'var(--text-muted)';
  resultDiv.textContent = 'Testing connection...';

  const newConfig = { name, url, apiKey };

  try {
    const testResult = await window.go.main.App.TestMoeMailConnection(JSON.stringify(newConfig));

    if (testResult.error) {
      resultDiv.style.color = 'var(--danger)';
      // Optimize error message display
      let errorMsg = testResult.error;
      if (errorMsg.includes('403')) {
        errorMsg = 'API Key insufficient permissions, check account permissions or purchase API quota';
      } else if (errorMsg.includes('401')) {
        errorMsg = 'API Key invalid, please verify';
      } else if (errorMsg.includes('404')) {
        errorMsg = 'API URL incorrect, please check the URL';
      } else if (errorMsg.includes('timeout') || errorMsg.includes('connection')) {
        errorMsg = 'Connection timeout, check network or URL';
      }
      resultDiv.textContent = 'Test failed: ' + errorMsg + ', cannot add config';
      return;
    }

    // Test succeeded, add config
    moemailConfigs.push(newConfig);

    const result = await window.go.main.App.SaveMoeMailConfigs(JSON.stringify(moemailConfigs));
    if (result.error) {
      moemailConfigs.pop();
      resultDiv.style.color = 'var(--danger)';
      resultDiv.textContent = 'Save failed: ' + result.error;
      return;
    }

    // Save test status
    const domains = testResult.domains || [];
    moemailConfigStatus[name] = {
      tested: true,
      success: true,
      domains: domains,
      domainCount: domains.length
    };
    saveMoeMailConfigStatus();

    // Clear input fields
    document.getElementById('moemail-name').value = '';
    document.getElementById('moemail-url').value = 'https://moemail.app';
    document.getElementById('moemail-apikey').value = '';

    resultDiv.style.color = 'var(--success)';
    if (domains.length > 0) {
      resultDiv.textContent = 'Added successfully, ' + domains.length + ' domains available';
    } else {
      resultDiv.textContent = 'Added successfully';
    }

    updateMoeMailUI();

    setTimeout(() => {
      resultDiv.style.display = 'none';
    }, 2000);
  } catch (e) {
    resultDiv.style.color = 'var(--danger)';
    resultDiv.textContent = 'Test failed: ' + e + ', cannot add config';
  }
}

// Test specific config
async function testMoeMailConfigByIndex(index) {
  if (index < 0 || index >= moemailConfigs.length) return;
  
  const config = moemailConfigs[index];
  try {
    const result = await window.go.main.App.TestMoeMailConnection(JSON.stringify(config));
    if (result.error) {
      // Record test failure status
      moemailConfigStatus[config.name] = { tested: true, success: false, domains: [] };
      saveMoeMailConfigStatus();
      renderMoeMailConfigList();
      updateMoeMailUI();
      
      // Optimize error message display
      let errorMsg = result.error;
      if (errorMsg.includes('403')) {
        errorMsg = 'API Key insufficient permissions';
      } else if (errorMsg.includes('401')) {
        errorMsg = 'API Key invalid';
      } else if (errorMsg.includes('404')) {
        errorMsg = 'API URL incorrect';
      } else if (errorMsg.includes('timeout') || errorMsg.includes('connection')) {
        errorMsg = 'Connection timeout';
      }
      showToast(config.name + ': ' + errorMsg, 'error');
    } else {
      // Record test success status and domain list
      const domains = result.domains || [];
      moemailConfigStatus[config.name] = { 
        tested: true, 
        success: true, 
        domains: domains,
        domainCount: domains.length
      };
      saveMoeMailConfigStatus();
      renderMoeMailConfigList();
      updateMoeMailUI();
      
      if (domains.length > 0) {
        showToast(config.name + ': Connected, ' + domains.length + ' domains available', 'success');
      } else {
        showToast(config.name + ': Connected, but no domains returned', 'warning');
      }
    }
  } catch (e) {
    moemailConfigStatus[config.name] = { tested: true, success: false, domains: [] };
    saveMoeMailConfigStatus();
    renderMoeMailConfigList();
    updateMoeMailUI();
    showToast(config.name + ': Test failed', 'error');
  }
}

// Delete config
async function deleteMoeMailConfig(index) {
  if (index < 0 || index >= moemailConfigs.length) return;
  
  const configName = moemailConfigs[index].name;
  showConfirmModal('Delete Config', 'Confirm delete config "' + configName + '"?', 'Confirm Delete', async function() {
    moemailConfigs.splice(index, 1);

    try {
      const result = await window.go.main.App.SaveMoeMailConfigs(JSON.stringify(moemailConfigs));
      if (result.error) {
        showToast('Delete failed: ' + result.error, 'error');
        await loadMoeMailConfigs();
        return;
      }

      updateMoeMailUI();
      showToast('Deleted successfully', 'success');
    } catch (e) {
      showToast('Delete failed: ' + e, 'error');
      await loadMoeMailConfigs();
    }
  });
}

// Clear all configs
async function clearAllMoeMailConfigs() {
  if (moemailConfigs.length === 0) {
    showToast('No configs to clear', 'info');
    return;
  }

  showConfirmModal('Clear MoeMail Configs', 'Confirm clear all MoeMail configs? This action cannot be undone.', 'Confirm Clear', async function() {
    moemailConfigs = [];

    try {
      const result = await window.go.main.App.SaveMoeMailConfigs(JSON.stringify(moemailConfigs));
      if (result.error) {
        showToast('Clear failed: ' + result.error, 'error');
        await loadMoeMailConfigs();
        return;
      }

      updateMoeMailUI();
      showToast('All configs cleared', 'success');
    } catch (e) {
      showToast('Clear failed: ' + e, 'error');
      await loadMoeMailConfigs();
    }
  });
}

// Auto-test all configs on startup
async function autoTestAllMoeMailConfigs() {
  if (moemailConfigs.length === 0) return;
  console.log('[MoeMail] Auto-testing ' + moemailConfigs.length + ' configs');
  for (let i = 0; i < moemailConfigs.length; i++) {
    const config = moemailConfigs[i];
    try {
      const result = await window.go.main.App.TestMoeMailConnection(JSON.stringify(config));
      if (result.error) {
        moemailConfigStatus[config.name] = { tested: true, success: false, domains: [] };
      } else {
        const domains = result.domains || [];
        moemailConfigStatus[config.name] = { tested: true, success: true, domains: domains, domainCount: domains.length };
      }
    } catch (e) {
      moemailConfigStatus[config.name] = { tested: true, success: false, domains: [] };
    }
  }
  saveMoeMailConfigStatus();
  updateMoeMailUI();
  console.log('[MoeMail] Auto-test complete');
}

// Initialize on page load
document.addEventListener('DOMContentLoaded', async function() {
  await loadMoeMailConfigs();
  autoTestAllMoeMailConfigs();
});
