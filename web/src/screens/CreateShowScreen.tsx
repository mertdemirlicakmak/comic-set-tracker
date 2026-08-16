import { AudienceSizeBucket } from "../gen/setlist/v1/show_pb";
import { useNavigate } from "react-router";
import { useCreateShow } from "../lib/queries";
import { ShowForm } from "./ShowForm";

// Putting a show on the books, ahead of time on purpose: everything here is
// an afternoon decision, so the night's log is nothing but taps (spec §4.1).
export function CreateShowScreen() {
  const navigate = useNavigate();
  const createShow = useCreateShow();

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-lg font-semibold text-fog-100">New show</h1>
        <p className="mt-1 font-mono text-[11px] text-fog-400">
          On the books now, logged from the parking lot later.
        </p>
      </div>

      <ShowForm
        screen="show-new"
        pending={createShow.isPending}
        error={createShow.error}
        submitLabel="Create show"
        onSubmit={(values) => {
          createShow.mutate(
            {
              venueId: values.venueId,
              date: values.date,
              showType: values.showType,
              slotDurationSec: values.slotDurationSec,
              setlistId: values.setlistId === "" ? undefined : values.setlistId,
              // Optional on the wire and not_in 0 when present: absent is
              // how "not recorded" is said on create (show.proto).
              audienceSizeBucket:
                values.audienceSizeBucket ===
                AudienceSizeBucket.AUDIENCE_SIZE_BUCKET_UNSPECIFIED
                  ? undefined
                  : values.audienceSizeBucket,
              notes: values.notes === "" ? undefined : values.notes,
            },
            {
              onSuccess: () => {
                // replace: the empty form is not a place back should return.
                navigate("/shows", { replace: true });
              },
            },
          );
        }}
      />
    </div>
  );
}
