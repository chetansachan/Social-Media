import { NextRequest, NextResponse } from "next/server";

const GATEWAY = process.env.GATEWAY_URL ?? "http://localhost:8080/query";
const GATEWAY_ORIGIN = new URL(GATEWAY).origin;

/**
 * The media upload proxy.
 *
 * Post media is stored by the backend (post-service keeps the bytes in
 * Postgres and the gateway serves them at /media/{id}), and this handler is
 * the same-origin door to it. Keeping the browser on /api/media means the
 * upload needs no CORS preflight and the composer can post a File directly,
 * exactly as it posted to Cloudinary before.
 *
 * The response is the gateway's own JSON, so `secure_url` still names the URL
 * the post stores as its mediaUrl. The gateway caps uploads at 10 MB and
 * answers 413 with a readable message past that.
 */
export async function POST(request: NextRequest) {
  const form = await request.formData().catch(() => null);
  const file = form?.get("file");
  if (!(file instanceof File)) {
    return NextResponse.json({ message: "Attach a file to upload." }, { status: 400 });
  }

  const body = new FormData();
  body.append("file", file, file.name || "upload");

  let upstream: Response;
  try {
    upstream = await fetch(`${GATEWAY_ORIGIN}/media`, {
      method: "POST",
      body,
      cache: "no-store",
      // A 10 MB file over a cold free instance needs more than the 10 s the
      // GraphQL proxy allows.
      signal: AbortSignal.timeout(60_000),
    });
  } catch {
    return NextResponse.json(
      { code: "GATEWAY_DOWN", message: "Cannot reach the gateway." },
      { status: 503 },
    );
  }

  const payload = (await upstream.json().catch(() => null)) as {
    secure_url?: string;
    message?: string;
  } | null;

  return NextResponse.json(payload ?? { message: "Upload failed." }, {
    status: upstream.status,
  });
}