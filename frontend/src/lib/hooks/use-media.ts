"use client";

import { useMutation } from "@tanstack/react-query";
import { mediaKindOfFile, mediaLimitError, uploadMedia } from "@/lib/media";
import type { MediaKind } from "@/lib/types";

/**
 * Uploads one picked file and returns its URL.
 *
 * One call is the whole transaction: the file goes to `/api/media`, the
 * gateway stores it and answers with a `secure_url`, and the composer keeps
 * that as the post's `mediaUrl`. There is no signature to fetch first — the
 * backend owns the storage, so an upload cannot fail on an expired one.
 *
 * The checks below run before the network for the reason the user cares
 * about: a 60 MB video should be refused in the picker, not after it has been
 * uploaded.
 */
export function useMediaUpload() {
  return useMutation({
    mutationFn: async ({ file, kind }: { file: File; kind: MediaKind }) => {
      // The kind is re-derived from the file, not trusted from the caller: the
      // composer computed it once and the user could have swapped the file since.
      const actual = mediaKindOfFile(file);
      if (!actual) {
        throw new Error(`${file.name || "That file"} is not an image or video.`);
      }
      if (actual !== kind) {
        throw new Error("The attached file changed. Please pick it again.");
      }

      const limitProblem = mediaLimitError(file, actual);
      if (limitProblem) throw new Error(limitProblem);

      return uploadMedia(file);
    },
  });
}