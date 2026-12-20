// A preview proxy can give Next.js an internal request URL. A fixed relative
// Location keeps the browser on its own origin without trusting proxy headers.
export function consoleError(
  reason: "expired" | "failed" | "unavailable" | "origin" | "private",
) {
  return new Response(null, {
    status: 303,
    headers: {
      Location: `/console?auth=${reason}`,
      "Cache-Control": "no-store",
    },
  });
}
