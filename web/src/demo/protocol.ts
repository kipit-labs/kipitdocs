/** A request handed to the demo's server, and its answer. */
export type Ask = { method: string; url: string; headers: [string, string][]; body: ArrayBuffer };
export type Answer = { status: number; headers: [string, string][]; body: Uint8Array<ArrayBuffer> };
/** A file the server asks the page to read; the answer is a Reading, or why it can't be read. */
export type ToRead = { bytes: Uint8Array<ArrayBuffer>; type: string };
