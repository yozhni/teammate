/** One message rendered in the chat panel. */
export interface ChatMessage {
  role: "user" | "assistant";
  text: string;
  error?: boolean;
  cancelled?: boolean;
}

/** Messages the extension sends to the webview. */
export type HostMessage =
  | { type: "history"; messages: ChatMessage[] }
  | { type: "user"; text: string }
  | { type: "assistantStart"; id: number }
  | { type: "chunk"; id: number; text: string }
  | {
      type: "assistantEnd";
      id: number;
      text: string;
      error?: string;
      cancelled?: boolean;
    }
  | { type: "running"; running: boolean }
  | { type: "cancelling" }
  | { type: "insert"; text: string };

/** Messages the webview sends to the extension. */
export type WebviewMessage =
  | { type: "send"; text: string }
  | { type: "cancel" }
  | { type: "insertSelection" }
  | { type: "ready" };
