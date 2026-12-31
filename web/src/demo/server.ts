// The demo's server: kipitdocs's own, built for WebAssembly (make demo), in a worker so the page stays smooth.
import { memoryFiles } from "@kipit-labs/kipitidy/demo-files";
import { answerPage, compile, startServer } from "@kipit-labs/kipitidy/demo-worker";

import program from "./gen/server.bin?url";
import runtime from "./gen/wasm_exec.js?url";
import type { ToRead } from "./protocol";
import type { Reading } from "./reader";

const scope = self as unknown as { kipitRead: (bytes: Uint8Array<ArrayBuffer>, type: string) => Promise<Reading> };

/** Has the page read a file (reader.ts): this worker has no canvas everywhere. */
scope.kipitRead = (bytes, type) =>
  new Promise((resolve, reject) => {
    const { port1, port2 } = new MessageChannel();
    port1.onmessage = ({ data }: MessageEvent<Reading | string>) => {
      port1.close();
      if (typeof data === "string") reject(new Error(data));
      else resolve(data);
    };
    (self as unknown as Worker).postMessage({ bytes, type } satisfies ToRead, [port2, bytes.buffer]);
  });

const env = {
  KIPITDOCS_APP_URL: location.origin,
  KIPITDOCS_DATA_DIR: "/data",
  KIPITDOCS_SETUP_TOKEN: "demo",
  KIPITDOCS_ADMIN_MFA: "false", // the admin pages without a second factor to set up
};
answerPage(startServer({ program: compile(program), runtime, env, files: memoryFiles() }).then(([handle]) => handle));
