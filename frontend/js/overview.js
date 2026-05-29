// ===== Overview Page Logic =====

var overviewTimer = null;
var taskStatusTimer = null;

// loadOverview loads overview data (including account pool stats, 3s refresh)
async function loadOverview() {
  if (!window.go || !window.go.main || !window.go.main.App) return;
  try {
    var data = await window.go.main.App.GetOverview();
    updateOverviewUI(data);
    // Load MoeMail config stats
    if (typeof loadMoeMailConfigs === 'function') {
      loadMoeMailConfigs();
    }
  } catch (e) {
    console.error('Failed to load overview data:', e);
  }
}

// loadTaskStatus loads real-time task status (in-memory, 1s refresh)
async function loadTaskStatus() {
  if (!window.go || !window.go.main || !window.go.main.App || !window.go.main.App.GetTaskStatus) return;
  try {
    var data = await window.go.main.App.GetTaskStatus();
    updateTaskStatusUI(data);
  } catch (e) {}
}

// updateOverviewUI updates the overview interface
function updateOverviewUI(data) {
  var kiro = data.kiro || {};

  // Kiro status badge
  var kiroStatusEl = document.getElementById('ov-kiro-status');
  if (kiroStatusEl) {
    if (kiro.taskRunning) {
      kiroStatusEl.textContent = 'Running';
      kiroStatusEl.className = 'db-badge db-badge-running';
    } else {
      kiroStatusEl.textContent = 'Idle';
      kiroStatusEl.className = 'db-badge db-badge-idle';
    }
  }

  // Current task success count + success rate (from real-time task status)
  var taskSuccess = kiro.taskSuccess || 0;
  var taskFailed = kiro.taskFailed || 0;
  var taskTotal = taskSuccess + taskFailed;
  setText('ov-kiro-success', taskSuccess);
  var successRate = taskTotal > 0 ? Math.round(taskSuccess / taskTotal * 100) : 0;
  setText('ov-kiro-success-rate', successRate + '%');
}

// Helper functions
function setText(id, text) {
  var el = document.getElementById(id);
  if (el) el.textContent = text;
}

function setWidth(id, width) {
  var el = document.getElementById(id);
  if (el) el.style.width = width;
}

// Update task status card (from fast polling)
function updateTaskStatusUI(data) {
  var kiro = data.kiro || {};
  var kiroStatusEl = document.getElementById('ov-kiro-status');
  if (!kiroStatusEl) return;
  if (kiro.taskRunning) {
    kiroStatusEl.textContent = 'Running';
    kiroStatusEl.className = 'db-badge db-badge-running';
  } else {
    kiroStatusEl.textContent = 'Idle';
    kiroStatusEl.className = 'db-badge db-badge-idle';
  }
}

// Start overview timer refresh
function startOverviewTimer() {
  if (overviewTimer) clearInterval(overviewTimer);
  if (taskStatusTimer) clearInterval(taskStatusTimer);
  loadOverview();
  loadTaskStatus();
  overviewTimer = setInterval(loadOverview, 3000);
  taskStatusTimer = setInterval(loadTaskStatus, 1000);
}

// Stop overview timer refresh
function stopOverviewTimer() {
  if (overviewTimer) {
    clearInterval(overviewTimer);
    overviewTimer = null;
  }
  if (taskStatusTimer) {
    clearInterval(taskStatusTimer);
    taskStatusTimer = null;
  }
}
