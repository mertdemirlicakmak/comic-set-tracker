import { getToken } from "./storage";

// The PDF export is the one thing this app fetches that is not an RPC (spec
// §6.3), so it gets none of the Connect transport's machinery — including the
// interceptor that attaches the bearer token. And a plain <a download> cannot
// carry an Authorization header at all, which is why this is a fetch into a
// blob rather than a link the browser follows.

export type ExportMode = "full" | "beats";

export interface ExportedPDF {
  blob: Blob;
  filename: string;
  // Set when the server rendered a beat sheet that did not fit one page
  // (spec §4.5). The PDF says so on its own face; this is what lets the app
  // say so before it has been opened.
  overflow: boolean;
}

// The header the server sets when a beat sheet ran to a second page. Lowercase
// because Headers.get is case-insensitive and this is the spelling the Go side
// writes.
const OVERFLOW_HEADER = "x-setlist-export-overflow";

export async function fetchSetlistPDF(
  setlistId: string,
  mode: ExportMode,
): Promise<ExportedPDF> {
  const token = getToken();
  const response = await fetch(
    `/export/setlist/${encodeURIComponent(setlistId)}.pdf?mode=${mode}`,
    {
      headers:
        token === null || token === ""
          ? {}
          : { Authorization: `Bearer ${token}` },
    },
  );

  if (!response.ok) {
    // The endpoint answers text/plain on every error path, so the server's own
    // sentence is the best thing to show. A body that is not text — an HTML
    // error page from something in front of the server — must not be splashed
    // across the panel as markup.
    const detail = await response.text().catch(() => "");
    throw new Error(exportErrorMessage(response.status, detail));
  }

  // A 200 is NOT enough. Any GET path the Go server does not recognise falls
  // through to the SPA, which answers index.html with 200 — so a server that
  // predates this endpoint, or a proxy pointed at the wrong port, hands back
  // a perfectly successful page of HTML. Without this check that gets saved
  // as a .pdf that no reader can open, which is a far worse failure than an
  // error message: it looks like the export is broken rather than the wiring.
  const contentType = response.headers.get("Content-Type") ?? "";
  if (!contentType.startsWith("application/pdf")) {
    throw new Error(
      `The server answered with ${contentType === "" ? "no content type" : contentType} instead of a PDF. ` +
        "That is usually a server too old to have the export endpoint, or a dev proxy pointed at the wrong port.",
    );
  }

  return {
    blob: await response.blob(),
    filename: filenameFrom(
      response.headers.get("Content-Disposition"),
      setlistId,
      mode,
    ),
    overflow: response.headers.get(OVERFLOW_HEADER) === "true",
  };
}

// One sentence, saying what the server said and what to do about it. The
// status codes are the ones the export handler actually returns.
function exportErrorMessage(status: number, detail: string): string {
  const said = detail.trim().split("\n")[0] ?? "";
  switch (status) {
    case 401:
      return "The server rejected the token. Sign out and enter the one the server was started with.";
    case 404:
      return "This setlist no longer exists on the server. Reload the setlists screen.";
    case 503:
      return "The server cannot reach its database, so it cannot build the PDF yet.";
    default:
      return said === ""
        ? `The server answered ${String(status)} without saying why.`
        : `The server answered ${String(status)}: ${said}`;
  }
}

/**
 * The filename the server chose, from Content-Disposition.
 *
 * A blob: URL carries no headers, so `a.download` has to be set by hand or the
 * browser saves the object-URL's UUID. filename* is preferred over filename
 * because the material is Turkish and the bare parameter is the ASCII
 * fallback — reading it first would save "A-l-Seti" over "Açılış Seti".
 */
export function filenameFrom(
  header: string | null,
  setlistId: string,
  mode: ExportMode,
): string {
  const fallback = `setlist-${setlistId}-${mode}.pdf`;
  if (header === null) {
    return fallback;
  }

  const encoded = /filename\*=UTF-8''([^;]+)/i.exec(header);
  if (encoded?.[1] !== undefined) {
    try {
      return decodeURIComponent(encoded[1].trim());
    } catch {
      // A malformed percent-escape must not cost the download.
    }
  }

  const plain = /filename="([^"]*)"/i.exec(header);
  if (plain?.[1] !== undefined && plain[1] !== "") {
    return plain[1];
  }
  return fallback;
}

// Hands the blob to the browser as a download.
//
// The object URL is revoked on the next frame rather than immediately: Safari
// has to have started the navigation before the URL stops resolving, and a
// synchronous revoke produces a silent no-op download there.
export function saveBlob(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = filename;
  anchor.rel = "noopener";
  document.body.append(anchor);
  anchor.click();
  anchor.remove();
  setTimeout(() => {
    URL.revokeObjectURL(url);
  }, 0);
}
