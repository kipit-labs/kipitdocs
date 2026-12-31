/** A file the server asks the page to read; the answer is a Reading, or why it can't be read. */
export type ToRead = { bytes: Uint8Array<ArrayBuffer>; type: string };
