import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

import { useSpace } from "@/features/spaces/useSpace";
import { api } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

/** Adds files to the space the app is in, one after the other; a refused one says why and the others go on. */
export function useUpload() {
  const { t } = useTranslation();
  const client = useQueryClient();
  const { id: space } = useSpace();
  const [status, setStatus] = useState("");
  const add = async (files: File[]) => {
    for (const [i, file] of files.entries()) {
      setStatus(t("documents.uploading", { name: file.name, n: i + 1, count: files.length }));
      try {
        await api.addDocument(space, file);
        void client.invalidateQueries({ queryKey: ["documents"] });
      } catch (err) {
        toast.error(t("documents.refused", { name: file.name }), { description: errorMessage(err) });
      }
    }
    setStatus("");
  };
  /** status is "" when nothing is being added. */
  return { status, add };
}
