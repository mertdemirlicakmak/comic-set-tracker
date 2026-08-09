import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { useQuery } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { BitService } from "../gen/setlist/v1/bit_pb";
import type { ListBitsResponse } from "../gen/setlist/v1/bit_pb";
import { transport } from "../lib/transport";

const bitClient = createClient(BitService, transport);

type LampTone = "waiting" | "good" | "wired" | "bad";

const lampClass: Record<LampTone, string> = {
  waiting: "bg-fog-400 animate-pulse motion-reduce:animate-none",
  good: "bg-ok-400",
  wired: "bg-tungsten-400",
  bad: "bg-alarm-400",
};

interface ReadyzResult {
  ok: boolean;
  status: number;
  body: string;
}

// Pre-show line check: one channel per probe. (a) /readyz over plain HTTP,
// (b) BitService.ListBits through the generated Connect client — at
// milestone 0 the expected answer is `unimplemented`, which proves the
// route, auth, and codec end-to-end. Wired, not built.
export function StatusPanel() {
  const readyz = useQuery({
    queryKey: ["readyz"],
    queryFn: async (): Promise<ReadyzResult> => {
      const res = await fetch("/readyz");
      const body = (await res.text()).trim();
      return { ok: res.ok, status: res.status, body };
    },
  });

  const listBits = useQuery({
    queryKey: ["probe", "listBits"],
    queryFn: () => bitClient.listBits({}),
  });

  return (
    <section className="rounded-md border border-ink-700 bg-ink-900">
      <header className="flex items-center justify-between border-b border-ink-700 px-4 py-2.5">
        <h2 className="font-mono text-[11px] uppercase tracking-[0.22em] text-fog-400">
          Line check
        </h2>
        <button
          data-testid="status-refresh-button"
          type="button"
          onClick={() => {
            void readyz.refetch();
            void listBits.refetch();
          }}
          className="rounded border border-ink-700 px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider text-fog-400 transition-colors hover:border-tungsten-500 hover:text-tungsten-300"
        >
          Run again
        </button>
      </header>

      <Channel label="Readiness" wire="GET /readyz">
        <ReadyzReadout query={readyz} />
      </Channel>

      <Channel label="RPC" wire="setlist.v1.BitService/ListBits" last>
        <RpcReadout query={listBits} />
      </Channel>
    </section>
  );
}

function Channel({
  label,
  wire,
  last = false,
  children,
}: {
  label: string;
  wire: string;
  last?: boolean;
  children: ReactNode;
}) {
  return (
    <div
      className={`grid grid-cols-1 gap-x-6 gap-y-2 px-4 py-3.5 sm:grid-cols-[9.5rem_1fr] ${
        last ? "" : "border-b border-ink-800"
      }`}
    >
      <div>
        <p className="text-[13px] font-medium text-fog-200">{label}</p>
        <p className="mt-0.5 font-mono text-[11px] break-all text-fog-400">
          {wire}
        </p>
      </div>
      <div className="min-w-0">{children}</div>
    </div>
  );
}

function Lamp({ tone }: { tone: LampTone }) {
  return (
    <span
      aria-hidden
      className={`mt-1 inline-block size-2 shrink-0 rounded-full ${lampClass[tone]}`}
    />
  );
}

function ReadyzReadout({ query }: { query: UseQueryResult<ReadyzResult> }) {
  if (query.isPending) {
    return (
      <p
        data-testid="status-readyz-result"
        className="flex items-start gap-2 font-mono text-xs text-fog-400"
      >
        <Lamp tone="waiting" />
        <span>checking&hellip;</span>
      </p>
    );
  }

  if (query.isError) {
    return (
      <p
        data-testid="status-readyz-result"
        className="flex items-start gap-2 font-mono text-xs text-alarm-400"
      >
        <Lamp tone="bad" />
        <span>unreachable &mdash; {query.error.message}</span>
      </p>
    );
  }

  const { ok, status, body } = query.data;
  return (
    <p
      data-testid="status-readyz-result"
      className={`flex items-start gap-2 font-mono text-xs ${
        ok ? "text-ok-400" : "text-alarm-400"
      }`}
    >
      <Lamp tone={ok ? "good" : "bad"} />
      <span>
        {ok ? "ready" : "not ready"} &mdash; HTTP {status}
        {body === "" ? "" : ` · ${body}`}
      </span>
    </p>
  );
}

function RpcReadout({ query }: { query: UseQueryResult<ListBitsResponse> }) {
  if (query.isPending) {
    return (
      <p
        data-testid="status-rpc-result"
        className="flex items-start gap-2 font-mono text-xs text-fog-400"
      >
        <Lamp tone="waiting" />
        <span>calling&hellip;</span>
      </p>
    );
  }

  if (query.isSuccess) {
    return (
      <p
        data-testid="status-rpc-result"
        className="flex items-start gap-2 font-mono text-xs text-ok-400"
      >
        <Lamp tone="good" />
        <span>ok &mdash; {query.data.bits.length} bits returned</span>
      </p>
    );
  }

  const err = ConnectError.from(query.error);
  const codeName = Code[err.code];

  // The milestone-0 answer: the call left the browser, carried the token,
  // hit the stub handler, and came back as a typed Connect error. That is
  // the whole path working — frame it as wiring proved, not failure.
  if (err.code === Code.Unimplemented) {
    return (
      <div
        data-testid="status-rpc-result"
        className="rounded-md border border-tungsten-500/40 bg-tungsten-500/[0.06] px-3 py-2.5"
      >
        <p className="flex items-start gap-2 font-mono text-[11px] font-semibold uppercase tracking-[0.18em] text-tungsten-300">
          <Lamp tone="wired" />
          <span>{codeName}</span>
        </p>
        <p className="mt-1.5 font-mono text-xs break-words text-fog-200">
          {err.rawMessage}
        </p>
        <p className="mt-2 text-xs leading-relaxed text-fog-400">
          Wired, not built &mdash; the request crossed the proxy, passed
          auth, and reached the stub. This is the expected answer until
          milestone 1.
        </p>
      </div>
    );
  }

  return (
    <div
      data-testid="status-rpc-result"
      className="rounded-md border border-alarm-400/40 bg-alarm-400/[0.07] px-3 py-2.5"
    >
      <p className="flex items-start gap-2 font-mono text-[11px] font-semibold uppercase tracking-[0.18em] text-alarm-400">
        <Lamp tone="bad" />
        <span>{codeName}</span>
      </p>
      <p className="mt-1.5 font-mono text-xs break-words text-fog-200">
        {err.rawMessage}
      </p>
      {err.code === Code.Unauthenticated && (
        <p className="mt-2 text-xs leading-relaxed text-fog-400">
          The server rejected the token. Sign out and enter the one the
          server was started with.
        </p>
      )}
    </div>
  );
}
