/* ==========================================================================
   Post media.
   --------------------------------------------------------------------------
   A post carries exactly one `mediaUrl`. The schema has no media-type field and
   the posts table has no multi-attachment column, so the kind is inferred from
   the URL and a post holds one item. This file owns both halves: inferring a
   kind for rendering, and turning a picked file into a stored URL.

   Uploads go through this app's `/api/media`, which forwards the file to the
   gateway; post-service keeps the bytes in Postgres and the gateway serves
   them at `/media/{id}`. The URL a post stores is short (it has to fit
   `media_url VARCHAR(500)`) and survives a redeploy. The seeded demo posts
   still point at Cloudinary, which is why the URL helpers below also read its
   transformation paths.
   ========================================================================== */

import type { MediaKind } from "./types";

/** Extensions Cloudinary and browsers both treat as video. */
const VIDEO_EXTENSIONS = [
  "mp4",
  "webm",
  "mov",
  "m4v",
  "mkv",
  "avi",
  "mpeg",
  "mpg",
  "ogv",
  "3gp",
] as const;

/** Extensions that name a still image. GIF is separate: it is an image, but it
    is the one image kind that animates, so it gets its own label. */
const STILL_EXTENSIONS = [
  "jpg",
  "jpeg",
  "png",
  "webp",
  "avif",
  "bmp",
  "svg",
  "heic",
  "heif",
] as const;

/**
 * Reads the extension off a URL's path, ignoring any query string.
 *
 * Cloudinary delivers transformations in the path (`/w_600/v123/…`), so the
 * extension is not necessarily the last path segment's; it is still the last
 * segment once the query is stripped.
 */
function extensionOf(rawUrl: string): string {
  try {
    const pathname = new URL(rawUrl).pathname;
    const last = pathname.slice(pathname.lastIndexOf("/") + 1);
    const dot = last.lastIndexOf(".");
    if (dot === -1) return "";
    return last.slice(dot + 1).toLowerCase();
  } catch {
    return "";
  }
}

/**
 * The Cloudinary resource type in the URL's path, when there is one.
 * `/image/upload/…` and `/video/upload/…` are the two that matter.
 */
function cloudinaryResource(rawUrl: string): string {
  const match = /:\/\/res\.cloudinary\.com\/[^/]+\/([^/]+)\//.exec(rawUrl);
  return match?.[1]?.toLowerCase() ?? "";
}

/**
 * Which kind a media URL is.
 *
 * A heuristic, deliberately so: there is no type field in the schema, so the
 * renderer has to guess from what the URL says about itself. The order is
 * specific-to-general — an explicit video path beats an extension, which beats
 * the still-image list — so unknown hosts fall back to image rather than
 * rendering a broken video element.
 *
 * Returns false when there is no media to render, which is how a text post
 * (`mediaUrl: ""`) tells the feed to stand alone.
 */
export function mediaKindOf(mediaUrl: string | null | undefined): MediaKind | false {
  const url = (mediaUrl ?? "").trim();
  if (!url) return false;

  const extension = extensionOf(url);
  const resource = cloudinaryResource(url);

  if (resource === "video") return "video";

  // A GIF is an image that animates. Cloudinary marks animated delivery either
  // in the path or with `f_gif`, so both are caught before the still check.
  if (extension === "gif" || /\/animated\b/.test(url) || /[?&]f=gif\b/i.test(url)) {
    return "gif";
  }

  if (extension && (VIDEO_EXTENSIONS as readonly string[]).includes(extension)) {
    return "video";
  }

  if (extension && (STILL_EXTENSIONS as readonly string[]).includes(extension)) {
    return "image";
  }

  // An empty extension with no recognisable path is almost always an image
  // behind a CDN that hides its name. Rendering <img> degrades to a broken
  // image with a ratio preserved; <video> would render nothing at all.
  return "image";
}

/** The Cloudinary resource type a file should be uploaded as. */
export function resourceTypeFor(kind: MediaKind): "image" | "video" {
  return kind === "video" ? "video" : "image";
}

/** Caps that keep a picked file inside what a post should carry. */
export const MEDIA_LIMITS = {
  /** A GIF is a video in disguise: the same budget, different renderer. */
  imageBytes: 25 * 1024 * 1024,
  /** Videos have the same ceiling: the bytes are stored in Postgres. */
  videoBytes: 25 * 1024 * 1024,
} as const;

/**
 * The kind a picked file is, from its MIME type.
 *
 * A GIF is reported as `gif` rather than `image` so the composer can label it
 * and the feed can pick the right element without re-reading the bytes.
 */
export function mediaKindOfFile(file: File): MediaKind | false {
  const type = file.type.toLowerCase();
  if (!type) return false;
  if (type === "image/gif") return "gif";
  if (type.startsWith("image/")) return "image";
  if (type.startsWith("video/")) return "video";
  return false;
}

/** Human-readable rejection reasons, so the composer can show one string. */
export function mediaLimitError(file: File, kind: MediaKind): string | null {
  const limit = kind === "video" ? MEDIA_LIMITS.videoBytes : MEDIA_LIMITS.imageBytes;
  if (file.size > limit) {
    const megabytes = Math.round(limit / (1024 * 1024));
    return `That file is ${(file.size / (1024 * 1024)).toFixed(1)} MB. ${kind === "video" ? "Video" : "Images"} are limited to ${megabytes} MB.`;
  }
  return null;
}

/**
 * Uploads one file and returns the URL a post stores as its `mediaUrl`.
 *
 * The browser posts to this app's own `/api/media`, which forwards the file to
 * the gateway. The backend answers in Cloudinary's shape (`secure_url`), so
 * nothing downstream of this function knows where the bytes actually live:
 * post-service keeps them in Postgres and the gateway serves them at
 * `/media/{id}`. That is what makes an upload survive a redeploy, which a
 * container's disk would not.
 *
 * The gateway caps an upload at 10 MB and explains itself in `message` when it
 * refuses one, so the reason is surfaced instead of a bare status code.
 */
export async function uploadMedia(file: File): Promise<string> {
  const form = new FormData();
  form.append("file", file, file.name || "upload");

  let response: Response;
  try {
    response = await fetch("/api/media", { method: "POST", body: form });
  } catch {
    throw new Error("The upload did not reach the server. Check your connection.");
  }

  const body = (await response.json().catch(() => null)) as {
    secure_url?: string;
    message?: string;
  } | null;

  if (!response.ok || !body?.secure_url) {
    throw new Error(body?.message ?? `Upload failed (${response.status}).`);
  }

  return body.secure_url;
}