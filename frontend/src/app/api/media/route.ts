import { NextRequest, NextResponse } from "next/server";
import {
  ACCESS_COOKIE,
  REFRESH_COOKIE,
  clearAuthCookies,
  refreshSession,
  setAuthCookies,
} from "@/lib/server/auth";

const GATEWAY = process.env.GATEWAY_URL ?? "http://localhost:8080/query";
const GATEWAY_ORIGIN = new URL(GATEWAY).origin;

/**
 * The media upload proxy.
 *
 * Post media is stored by the backend — post-service keeps the bytes in
 * Postgres and the gateway serves them at /media/{id} — and this handler is
 * the same-origin door to it. Keeping the browser on /api/media means the
 * upload needs no CORS preflight and the composer can post a File directly,
 * exactly as it posted to Cloudinary before.
 *
 * Uploading costs database space for as long as the post lives, so the
 * gateway only accepts a signed-in request: the bearer token is attached here
 * from the httpOnly cookie and never reaches JavaScript. A 15-minute access
 * token can expire between opening the composer and picking a file, so a 401
 * rotates the pair and replays the upload once — the same contract as
 * /api/graphql.
 *
 * The response is the gateway's own JSON, so `secure_url` still names the URL
 * the post stores as its mediaUrl.
 */
export async function POST(request: NextRequest) {
  const form = await request.formData().catch(() => null);
  const file = form?.get("file");
  if (!(file instanceof File)) {
    return NextResponse.json({ message: "Attach a file to upload." }, { status: 400 });
  }

  const accessToken = request.cookies.get(ACCESS_COOKIE)?.value;
  const refreshToken = request.cookies.get(REFRESH_COOKIE)?.value;
  if (!accessToken && !refreshToken) {
    return NextResponse.json(
      { code: "UNAUTHENTICATED", message: "Sign in to upload media." },
      { status: 401 },
    );
  }

  const attempt = (token: string | undefined) => {
    const body = new FormData();
    body.append("file", file, file.name || "upload");
    return fetch(`${GATEWAY_ORIGIN}/media`, {
      method: "POST",
      headers: token ? { Authorization: `Bearer ${token}` } : {},
      body,
      cache: "no-store",
      // A 25 MB file over a cold free instance needs more than the 10 s the
      // GraphQL proxy allows.
      signal: AbortSignal.timeout(60_000),
    });
  };

  let upstream: Response;
  try {
    upstream = await attempt(accessToken);
  } catch {
    return NextResponse.json(
      { code: "GATEWAY_DOWN", message: "Cannot reach the gateway." },
      { status: 503 },
    );
  }

  let rotated: { accessToken: string; refreshToken: string } | null = null;
  if (upstream.status === 401 && refreshToken) {
    rotated = await refreshSession(refreshToken);
    if (rotated) {
      try {
        upstream = await attempt(rotated.accessToken);
      } catch {
        return NextResponse.json(
          { code: "GATEWAY_DOWN", message: "Cannot reach the gateway." },
          { status: 503 },
        );
      }
    }
  }

  const payload = (await upstream.json().catch(() => null)) as {
    secure_url?: string;
    message?: string;
    code?: string;
  } | null;

  if (upstream.status === 401) {
    return clearAuthCookies(
      NextResponse.json(
        { code: "UNAUTHENTICATED", message: "Your session has expired. Sign in again." },
        { status: 401 },
      ),
    );
  }

  const response = NextResponse.json(payload ?? { message: "Upload failed." }, {
    status: upstream.ok ? 200 : upstream.status,
  });
  if (rotated) setAuthCookies(response, rotated.accessToken, rotated.refreshToken);
  return response;
}