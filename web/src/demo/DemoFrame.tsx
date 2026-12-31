import { type ComponentProps, useEffect, useState } from "react";

/** A frame on a file of the demo's server: a frame's own request would go past the service worker. */
export function DemoFrame({ src = "", ...props }: ComponentProps<"iframe">) {
  const [file, setFile] = useState<string>();
  useEffect(() => {
    let url = "";
    let gone = false;
    void fetch(src)
      .then((res) => (res.ok ? res.blob() : Promise.reject(new Error(String(res.status)))))
      .then((blob) => {
        if (!gone) setFile((url = URL.createObjectURL(blob)));
      })
      .catch(console.error);
    return () => {
      gone = true;
      URL.revokeObjectURL(url);
    };
  }, [src]);
  return <iframe src={file} {...props} />;
}
