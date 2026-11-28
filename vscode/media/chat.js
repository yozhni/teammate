// TeamMate chat webview. All text is inserted with textContent, never HTML.
(function () {
  const vscode = acquireVsCodeApi();
  const messages = document.getElementById("messages");
  const form = document.getElementById("composer");
  const input = document.getElementById("input");
  const sendButton = document.getElementById("send");
  const cancelButton = document.getElementById("cancel");
  const insertButton = document.getElementById("insert");
  const bubbles = new Map();

  function bubble(role) {
    const element = document.createElement("div");
    element.className = "bubble " + role;
    messages.appendChild(element);
    return element;
  }

  function scrollToEnd() {
    messages.scrollTop = messages.scrollHeight;
  }

  function appendText(element, text) {
    element.appendChild(document.createTextNode(text));
  }

  function renderMessage(message) {
    const element = bubble(message.role);
    appendText(element, message.text);
    if (message.error) {
      element.classList.add("has-error");
    }
    if (message.cancelled) {
      const note = document.createElement("div");
      note.className = "note";
      note.textContent = "Cancelled.";
      element.appendChild(note);
    }
    scrollToEnd();
    return element;
  }

  function setRunning(running) {
    sendButton.disabled = running;
    input.disabled = running;
    cancelButton.hidden = !running;
    cancelButton.disabled = !running;
    if (!running) {
      cancelButton.textContent = "Cancel";
      input.focus();
    }
  }

  function setCancelling() {
    if (cancelButton.hidden) {
      return;
    }
    cancelButton.disabled = true;
    cancelButton.textContent = "Cancelling…";
    const pending = messages.querySelector(".bubble.pending");
    if (pending) {
      pending.textContent = "Cancelling…";
    }
  }

  window.addEventListener("message", (event) => {
    const message = event.data;
    switch (message.type) {
      case "history":
        messages.textContent = "";
        bubbles.clear();
        for (const entry of message.messages) {
          renderMessage(entry);
        }
        break;
      case "user":
        renderMessage({ role: "user", text: message.text });
        break;
      case "assistantStart": {
        const element = bubble("assistant pending");
        element.textContent = "Thinking…";
        bubbles.set(message.id, element);
        scrollToEnd();
        break;
      }
      case "chunk": {
        const element = bubbles.get(message.id);
        if (!element) {
          break;
        }
        if (element.classList.contains("pending")) {
          element.classList.remove("pending");
          element.textContent = "";
        }
        appendText(element, message.text);
        scrollToEnd();
        break;
      }
      case "assistantEnd": {
        const element = bubbles.get(message.id);
        if (!element) {
          break;
        }
        element.classList.remove("pending");
        element.textContent = "";
        appendText(element, message.text);
        if (message.error) {
          const error = document.createElement("div");
          error.className = "error";
          error.textContent = message.error;
          element.appendChild(error);
        }
        if (message.cancelled) {
          const note = document.createElement("div");
          note.className = "note";
          note.textContent = "Cancelled.";
          element.appendChild(note);
        }
        bubbles.delete(message.id);
        scrollToEnd();
        break;
      }
      case "running":
        setRunning(message.running);
        break;
      case "cancelling":
        setCancelling();
        break;
      case "insert": {
        const start = input.selectionStart ?? input.value.length;
        const end = input.selectionEnd ?? input.value.length;
        input.value = input.value.slice(0, start) + message.text + input.value.slice(end);
        const caret = start + message.text.length;
        input.setSelectionRange(caret, caret);
        input.focus();
        break;
      }
      default:
        break;
    }
  });

  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const text = input.value.trim();
    if (text === "" || sendButton.disabled) {
      return;
    }
    vscode.postMessage({ type: "send", text });
    input.value = "";
  });

  input.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && !event.shiftKey) {
      event.preventDefault();
      form.requestSubmit();
    }
  });

  cancelButton.addEventListener("click", () => {
    setCancelling();
    vscode.postMessage({ type: "cancel" });
  });

  insertButton.addEventListener("click", () => {
    vscode.postMessage({ type: "insertSelection" });
  });

  input.focus();
  vscode.postMessage({ type: "ready" });
})();
