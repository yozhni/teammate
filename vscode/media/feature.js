// TeamMate feature webview. Every value is inserted with textContent; this
// file never assigns HTML, so model or test output cannot inject markup.
(function () {
  const vscode = acquireVsCodeApi();
  const state = document.getElementById("state");
  const events = document.getElementById("events");
  const report = document.getElementById("report");
  const approval = document.getElementById("approval");
  const approvalSummary = document.getElementById("approval-summary");
  const approveButton = document.getElementById("approve");
  const rejectButton = document.getElementById("reject");
  const cancelButton = document.getElementById("cancel");

  let approvalId = undefined;

  function setRunning(next) {
    cancelButton.hidden = !next;
  }

  function appendEvent(text, isError) {
    const item = document.createElement("li");
    item.textContent = text;
    if (isError) {
      item.className = "error";
    }
    events.appendChild(item);
  }

  function resolveApproval(approved) {
    if (approvalId === undefined) {
      return;
    }
    vscode.postMessage({ type: approved ? "approve" : "reject", id: approvalId });
  }

  window.addEventListener("message", (event) => {
    const message = event.data || {};
    switch (message.type) {
      case "state":
        if (typeof message.detail === "string") {
          state.textContent = message.detail;
        }
        if (typeof message.running === "boolean") {
          setRunning(message.running);
        }
        break;
      case "event":
        if (typeof message.line === "string") {
          appendEvent(message.line, false);
        }
        break;
      case "approval":
        approvalId = message.id;
        approvalSummary.textContent = Array.isArray(message.lines) ? message.lines.join("\n") : "";
        approveButton.disabled = false;
        rejectButton.disabled = false;
        approval.hidden = false;
        approval.scrollIntoView({ block: "nearest" });
        break;
      case "approvalResolved":
        approvalId = undefined;
        approval.hidden = true;
        appendEvent(message.approved ? "Plan approved." : "Plan rejected.", false);
        break;
      case "report":
        if (Array.isArray(message.lines)) {
          report.textContent = message.lines.join("\n");
        }
        break;
      case "error":
        if (typeof message.message === "string") {
          appendEvent(message.message, true);
        }
        break;
      default:
        break;
    }
  });

  approveButton.addEventListener("click", () => {
    approveButton.disabled = true;
    rejectButton.disabled = true;
    resolveApproval(true);
  });

  rejectButton.addEventListener("click", () => {
    approveButton.disabled = true;
    rejectButton.disabled = true;
    resolveApproval(false);
  });

  cancelButton.addEventListener("click", () => {
    vscode.postMessage({ type: "cancel" });
  });

  vscode.postMessage({ type: "ready" });
})();
