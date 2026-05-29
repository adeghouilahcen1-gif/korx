// ===== Outlook Account Management =====

var outlookCurrentPage = 1;
var outlookPageSize = 10;
var outlookAllAccounts = [];

function openAddOutlookModal() {
  document.getElementById('add-outlook-modal').classList.add('show');
}

function closeAddOutlookModal() {
  document.getElementById('add-outlook-modal').classList.remove('show');
  document.getElementById('cfg-outlook-data').value = '';
}

async function addOutlookAccounts() {
  var data = document.getElementById('cfg-outlook-data').value.trim();
  if (!data) {
    showToast('Please enter Outlook account data first', 'error');
    return;
  }
  try {
    var result = await window.go.main.App.AddOutlookAccounts(data);
    if (result.error) {
      showToast(result.error, 'error');
      return;
    }

    closeAddOutlookModal();
    await loadOutlookAccountsList();
    showToast('Successfully added ' + result.added + ' accounts, total: ' + result.total);
  } catch(e) {
    showToast('Add failed: ' + e.message, 'error');
  }
}

async function importOutlookFile() {
  try {
    var filePath = await window.go.main.App.SelectOutlookFile();
    if (!filePath) {
      return;
    }

    var result = await window.go.main.App.ImportOutlookFile(filePath);
    if (result.error) {
      showToast(result.error, 'error');
      return;
    }

    await loadOutlookAccountsList();
    closeAddOutlookModal();
    showToast('Successfully imported ' + result.added + ' accounts, total: ' + result.total);
  } catch(e) {
    showToast('Import failed: ' + e.message, 'error');
  }
}

async function loadOutlookAccountsList() {
  try {
    var accounts = await window.go.main.App.GetOutlookAccounts();
    outlookAllAccounts = accounts || [];
    renderOutlookPage();
  } catch(e) {
    console.error('Failed to load account list:', e);
  }
}

function renderOutlookPage() {
  var accounts = outlookAllAccounts;
  var tbody = document.getElementById('parsed-outlook-body');
  var pager = document.getElementById('outlook-pager');
  var countEl = document.getElementById('outlook-count');

  if (countEl) countEl.textContent = accounts ? accounts.length : 0;

  if (accounts && accounts.length > 0) {
    var total = accounts.length;
    var totalPages = Math.ceil(total / outlookPageSize);
    if (outlookCurrentPage > totalPages) outlookCurrentPage = totalPages;
    if (outlookCurrentPage < 1) outlookCurrentPage = 1;

    var start = (outlookCurrentPage - 1) * outlookPageSize;
    var end = Math.min(start + outlookPageSize, total);
    var pageAccounts = accounts.slice(start, end);

    var html = '';
    pageAccounts.forEach(function(acc, i) {
      var globalIdx = start + i;
      var status = acc.registered ? (acc.success ? 'Success' : 'Failed') : 'Unregistered';
      var statusColor = acc.registered ? (acc.success ? 'var(--success)' : 'var(--danger)') : 'var(--text-muted)';
      var addedTime = acc.addedAt ? acc.addedAt.substring(5, 16) : '-';
      html += '<tr><td>' + (globalIdx+1) + '</td><td>' + acc.email + '</td>';
      html += '<td style="color:' + statusColor + ';font-weight:600;">' + status + '</td>';
      html += '<td style="font-size:11px;color:var(--text-muted);font-family:var(--font-mono);">' + addedTime + '</td>';
      html += '<td style="text-align:right;"><a href="javascript:void(0)" onclick="deleteOutlookAccount(\'' + acc.email + '\')" style="color:var(--danger);">Delete</a></td></tr>';
    });
    tbody.innerHTML = html;

    if (totalPages > 1) {
      pager.style.display = 'flex';
      document.getElementById('outlook-pager-info').textContent = 'Page ' + outlookCurrentPage + ' / ' + totalPages + ' (Total: ' + total + ')';
      document.getElementById('outlook-pager-prev').disabled = outlookCurrentPage <= 1;
      document.getElementById('outlook-pager-next').disabled = outlookCurrentPage >= totalPages;
    } else {
      pager.style.display = 'none';
    }
  } else {
    tbody.innerHTML = '<tr><td colspan="5" style="text-align:center;color:var(--text-muted);padding:20px;">No email accounts</td></tr>';
    pager.style.display = 'none';
  }
}

function changeOutlookPage(delta) {
  outlookCurrentPage += delta;
  if (outlookCurrentPage < 1) outlookCurrentPage = 1;
  renderOutlookPage();
}

async function deleteOutlookAccount(email) {
  showConfirmModal('Delete Account', 'Confirm delete account ' + email + '?', 'Confirm Delete', async function() {
    try {
      var result = await window.go.main.App.DeleteOutlookAccount(email);
      if (result.error) {
        showToast(result.error, 'error');
        return;
      }
      showToast('Account deleted');
      await loadOutlookAccountsList();
    } catch(e) {
      showToast('Delete failed: ' + e.message, 'error');
    }
  });
}

function clearAllOutlookAccounts() {
  showConfirmModal('Clear Outlook Accounts', 'Confirm clear all Outlook accounts? This action cannot be undone!', 'Confirm Clear', async function() {
    try {
      var result = await window.go.main.App.ClearOutlookAccounts();
      if (result.error) {
        showToast(result.error, 'error');
        return;
      }
      showToast('All accounts cleared');
      await loadOutlookAccountsList();
    } catch(e) {
      showToast('Clear failed: ' + e.message, 'error');
    }
  });
}

function clearRegisteredOutlookAccounts() {
  var registered = outlookAllAccounts.filter(function(a) { return a.registered; }).length;
  if (!registered) {
    showToast('No registered accounts');
    return;
  }
  showConfirmModal('Clear Registered', 'Confirm delete ' + registered + ' registered (success/failed) accounts?', 'Confirm Delete', async function() {
    try {
      var result = await window.go.main.App.ClearRegisteredOutlookAccounts();
      if (result.error) {
        showToast(result.error, 'error');
        return;
      }
      showToast('Deleted ' + (result.removed || 0) + ' accounts');
      await loadOutlookAccountsList();
    } catch(e) {
      showToast('Delete failed: ' + e.message, 'error');
    }
  });
}

function openOutlookModal() {
  switchPage('accounts');
  loadOutlookAccountsList();
}

// ===== Auto-refresh (refresh status every 3 seconds while on Email Pool page) =====
var outlookRefreshTimer = null;

function startOutlookAutoRefresh() {
  stopOutlookAutoRefresh();
  outlookRefreshTimer = setInterval(loadOutlookAccountsList, 3000);
}

function stopOutlookAutoRefresh() {
  if (outlookRefreshTimer) {
    clearInterval(outlookRefreshTimer);
    outlookRefreshTimer = null;
  }
}
