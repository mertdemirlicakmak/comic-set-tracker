// One field's problem, under the field it belongs to. Renders nothing when
// there is nothing wrong, so a form can hand it a Map lookup unguarded.
export function FieldError({
  testId,
  message,
}: {
  testId: string;
  message: string | undefined;
}) {
  if (message === undefined || message === "") {
    return null;
  }
  return (
    <p data-testid={testId} className="mt-1.5 text-xs text-alarm-400">
      {message}
    </p>
  );
}
