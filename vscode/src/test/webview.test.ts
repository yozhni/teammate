import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import * as path from "node:path";
import test from "node:test";
import * as vm from "node:vm";

/**
 * Loads the real `media/chat.js` into a stub DOM and returns the pieces the
 * tests interact with. This covers the webview-side half of chat: typing,
 * submitting, Enter, cancel, insert selection and rendering host messages.
 * Delivery over VS Code's webview transport is framework behaviour and is
 * covered by the host suite.
 */

interface FakeText {
  kind: "text";
  textContent: string;
}

interface FakeElement {
  kind: "element";
  tagName: string;
  id: string;
  className: string;
  classList: {
    add: (...names: string[]) => void;
    remove: (...names: string[]) => void;
    contains: (name: string) => boolean;
  };
  children: Array<FakeElement | FakeText>;
  parent?: FakeElement;
  textContent: string;
  value: string;
  disabled: boolean;
  hidden: boolean;
  focused: boolean;
  selectionStart: number;
  selectionEnd: number;
  scrollTop: number;
  scrollHeight: number;
  appendChild: (child: FakeElement | FakeText) => FakeElement | FakeText;
  addEventListener: (type: string, handler: (event: FakeEvent) => void) => void;
  dispatch: (type: string, event: FakeEvent) => void;
  querySelector: (selector: string) => FakeElement | undefined;
  focus: () => void;
  setSelectionRange: (start: number, end: number) => void;
  requestSubmit: () => void;
}

interface FakeEvent {
  data?: unknown;
  key?: string;
  shiftKey?: boolean;
  preventDefault: () => void;
}

interface WebviewHarness {
  posted: Array<Record<string, unknown>>;
  elements: Record<string, FakeElement>;
  send: (message: Record<string, unknown>) => void;
}

/** Returns the text of a node and its descendants. */
function textOf(node: FakeElement | FakeText): string {
  if (node.kind === "text") {
    return node.textContent;
  }
  return node.children.map(textOf).join("");
}

/** Creates an element with the small DOM surface `chat.js` uses. */
function createElement(tagName: string): FakeElement {
  const listeners = new Map<string, Array<(event: FakeEvent) => void>>();
  const classes = new Set<string>();
  const element: FakeElement = {
    kind: "element",
    tagName,
    id: "",
    className: "",
    classList: {
      add: (...names) => names.forEach((name) => classes.add(name)),
      remove: (...names) => names.forEach((name) => classes.delete(name)),
      contains: (name) => classes.has(name),
    },
    children: [],
    textContent: "",
    value: "",
    disabled: false,
    hidden: false,
    focused: false,
    selectionStart: 0,
    selectionEnd: 0,
    scrollTop: 0,
    scrollHeight: 0,
    appendChild(child) {
      if (child.kind === "element") {
        child.parent = element;
      }
      element.children.push(child);
      return child;
    },
    addEventListener(type, handler) {
      const handlers = listeners.get(type) ?? [];
      handlers.push(handler);
      listeners.set(type, handlers);
    },
    dispatch(type, event) {
      for (const handler of listeners.get(type) ?? []) {
        handler(event);
      }
    },
    querySelector(selector) {
      const wanted = selector.replace(/^\./, "").split(".");
      const matches = (candidate: FakeElement): boolean =>
        wanted.every((name) => candidate.classList.contains(name));
      const walk = (candidate: FakeElement): FakeElement | undefined => {
        for (const child of candidate.children) {
          if (child.kind !== "element") {
            continue;
          }
          if (matches(child)) {
            return child;
          }
          const found = walk(child);
          if (found) {
            return found;
          }
        }
        return undefined;
      };
      return walk(element);
    },
    focus() {
      element.focused = true;
    },
    setSelectionRange(start, end) {
      element.selectionStart = start;
      element.selectionEnd = end;
    },
    requestSubmit() {
      element.dispatch("submit", { preventDefault: () => undefined });
    },
  };

  Object.defineProperty(element, "className", {
    get: () => [...classes].join(" "),
    set: (value: string) => {
      classes.clear();
      for (const name of value.split(/\s+/).filter(Boolean)) {
        classes.add(name);
      }
    },
  });
  Object.defineProperty(element, "textContent", {
    get: () => textOf(element),
    set: (value: string) => {
      element.children = [];
      if (value !== "") {
        element.children.push({ kind: "text", textContent: value });
      }
    },
  });

  return element;
}

/** Copies a value out of the VM realm so assertions compare prototypes. */
function plain(value: unknown): unknown {
  return JSON.parse(JSON.stringify(value));
}

/** Runs `media/chat.js` against a fresh stub DOM. */
function loadChat(): WebviewHarness {
  const elements: Record<string, FakeElement> = {
    messages: createElement("main"),
    composer: createElement("form"),
    input: createElement("textarea"),
    send: createElement("button"),
    cancel: createElement("button"),
    insert: createElement("button"),
  };
  elements.cancel.hidden = true;

  const posted: Array<Record<string, unknown>> = [];
  const messageHandlers: Array<(event: FakeEvent) => void> = [];
  const document = {
    getElementById: (id: string) => elements[id] ?? null,
    createElement,
    createTextNode: (text: string): FakeText => ({ kind: "text", textContent: text }),
  };
  const window = {
    addEventListener: (type: string, handler: (event: FakeEvent) => void) => {
      if (type === "message") {
        messageHandlers.push(handler);
      }
    },
  };
  const acquireVsCodeApi = () => ({
    postMessage: (message: Record<string, unknown>) => {
      posted.push(message);
    },
  });

  const source = readFileSync(path.join(__dirname, "..", "..", "media", "chat.js"), "utf8");
  vm.runInNewContext(source, { acquireVsCodeApi, document, window });

  return {
    posted,
    elements,
    send: (message) => {
      for (const handler of messageHandlers) {
        handler({ data: message, preventDefault: () => undefined });
      }
    },
  };
}

test("chat webview announces readiness and focuses the input", () => {
  const chat = loadChat();
  assert.deepEqual(plain(chat.posted), [{ type: "ready" }]);
  assert.equal(chat.elements.input.focused, true);
});

test("submitting typed text posts one send and clears the input", () => {
  const chat = loadChat();
  chat.elements.input.value = "  where is Command?  ";
  chat.elements.composer.requestSubmit();
  assert.deepEqual(plain(chat.posted.at(-1)), { type: "send", text: "where is Command?" });
  assert.equal(chat.elements.input.value, "");
  assert.equal(chat.posted.filter((message) => message.type === "send").length, 1);
});

test("empty or whitespace-only input posts nothing", () => {
  const chat = loadChat();
  chat.elements.input.value = "   ";
  chat.elements.composer.requestSubmit();
  assert.equal(chat.posted.some((message) => message.type === "send"), false);
});

test("Enter submits, Shift+Enter does not", () => {
  const chat = loadChat();
  chat.elements.input.value = "hello";
  let prevented = false;
  chat.elements.input.dispatch("keydown", {
    key: "Enter",
    shiftKey: true,
    preventDefault: () => {
      prevented = true;
    },
  });
  assert.equal(chat.posted.some((message) => message.type === "send"), false);
  assert.equal(prevented, false);

  chat.elements.input.dispatch("keydown", {
    key: "Enter",
    shiftKey: false,
    preventDefault: () => {
      prevented = true;
    },
  });
  assert.equal(prevented, true);
  assert.deepEqual(plain(chat.posted.at(-1)), { type: "send", text: "hello" });
});

test("a running query disables Send and ignores a second submit", () => {
  const chat = loadChat();
  chat.send({ type: "running", running: true });
  assert.equal(chat.elements.send.disabled, true);
  assert.equal(chat.elements.input.disabled, true);
  assert.equal(chat.elements.cancel.hidden, false);

  chat.elements.input.value = "second";
  chat.elements.composer.requestSubmit();
  assert.equal(chat.posted.some((message) => message.type === "send"), false);
});

test("Cancel posts cancel and shows the cancelling state", () => {
  const chat = loadChat();
  chat.send({ type: "running", running: true });
  chat.elements.cancel.dispatch("click", { preventDefault: () => undefined });
  assert.deepEqual(plain(chat.posted.at(-1)), { type: "cancel" });
  assert.equal(chat.elements.cancel.textContent, "Cancelling…");
  assert.equal(chat.elements.cancel.disabled, true);
});

test("Insert selection posts the request", () => {
  const chat = loadChat();
  chat.elements.insert.dispatch("click", { preventDefault: () => undefined });
  assert.deepEqual(plain(chat.posted.at(-1)), { type: "insertSelection" });
});

test("an insert message replaces the current selection and moves the caret", () => {
  const chat = loadChat();
  chat.elements.input.value = "xYz";
  chat.elements.input.selectionStart = 1;
  chat.elements.input.selectionEnd = 2;
  chat.send({ type: "insert", text: "abc" });
  assert.equal(chat.elements.input.value, "xabcz");
  assert.equal(chat.elements.input.selectionStart, 4);
  assert.equal(chat.elements.input.selectionEnd, 4);
});

test("history replaces the message list and renders each entry", () => {
  const chat = loadChat();
  chat.send({
    type: "history",
    messages: [
      { role: "user", text: "hi" },
      { role: "assistant", text: "hello" },
    ],
  });
  assert.equal(chat.elements.messages.children.length, 2);
  assert.equal(chat.elements.messages.textContent, "hihello");
});

test("streamed chunks append to the pending bubble and the end keeps the text", () => {
  const chat = loadChat();
  chat.send({ type: "assistantStart", id: 7 });
  chat.send({ type: "chunk", id: 7, text: "part one " });
  chat.send({ type: "chunk", id: 7, text: "part two" });
  chat.send({ type: "assistantEnd", id: 7, text: "part one part two" });
  assert.equal(chat.elements.messages.textContent, "part one part two");
});

test("an assistant error renders the message and the error note", () => {
  const chat = loadChat();
  chat.send({ type: "assistantStart", id: 3 });
  chat.send({ type: "assistantEnd", id: 3, text: "", error: "boom" });
  assert.match(chat.elements.messages.textContent, /boom/);
  assert.notEqual(chat.elements.messages.querySelector(".error"), undefined);
});
