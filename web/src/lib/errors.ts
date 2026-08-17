import { ConnectError } from "@connectrpc/connect";
import type { Code } from "@connectrpc/connect";
import { ViolationsSchema } from "../gen/buf/validate/validate_pb";
import type { FieldPath } from "../gen/buf/validate/validate_pb";
import { ErrorDetailSchema } from "../gen/setlist/v1/common_pb";

export function hasCode(err: unknown, code: Code): boolean {
  return err instanceof ConnectError && err.code === code;
}

// The sentence to show a human when nothing more specific fits. Connect
// prefixes err.message with the code; rawMessage is the server's own text,
// which is what the handlers write for people.
export function errorMessage(err: unknown): string {
  if (err instanceof ConnectError) {
    return err.rawMessage;
  }
  if (err instanceof Error) {
    return err.message;
  }
  return String(err);
}

/**
 * proto field path ("title", "tag_ids[2]") -> description.
 *
 * setlist.v1.ErrorDetail is the contract (spec §6.1). But the protovalidate
 * interceptor short-circuits BEFORE any handler and attaches
 * buf.validate.Violations instead — which is what an empty title, an
 * over-long body, and a non-UUID tag id all produce. Read ErrorDetail first;
 * fall back to Violations so inline field errors are not silently dead.
 * First-wins on duplicate paths: the first violation is the one the user hit.
 */
export function fieldErrors(err: unknown): Map<string, string> {
  const errors = new Map<string, string>();
  if (!(err instanceof ConnectError)) {
    return errors;
  }

  for (const detail of err.findDetails(ErrorDetailSchema)) {
    if (detail.field !== "" && !errors.has(detail.field)) {
      errors.set(detail.field, detail.description);
    }
  }
  if (errors.size > 0) {
    return errors;
  }

  for (const violations of err.findDetails(ViolationsSchema)) {
    for (const violation of violations.violations) {
      const path = pathString(violation.field);
      if (path !== "" && !errors.has(path)) {
        errors.set(path, violation.message);
      }
    }
  }
  return errors;
}

// One control, one message — even when the server addresses an element of
// the list behind it. An unknown tag comes back as "tag_ids[2]" (spec §6.2)
// and there is no third chip to hang it on, so the picker as a whole says so.
// Exact match first, so a plain "tag_ids" is never shadowed by an indexed one.
// Drops one field's local complaint, for the case where the thing complained
// about is fixed before the next submit. Local errors otherwise live until
// then, which is right for a field whose value is the problem (a too-long
// title still is one) and wrong for a control whose complaint is about a
// half-finished action: "you left a word in the tag box", still on screen
// under a box the user has just emptied, reads as a fault that will not clear.
export function withoutField(
  errors: Map<string, string>,
  field: string,
): Map<string, string> {
  if (!errors.has(field)) {
    return errors;
  }
  const next = new Map(errors);
  next.delete(field);
  return next;
}

export function fieldErrorFor(
  errors: Map<string, string>,
  field: string,
): string | undefined {
  const exact = errors.get(field);
  if (exact !== undefined) {
    return exact;
  }
  for (const [path, message] of errors) {
    if (path.startsWith(`${field}[`)) {
      return message;
    }
  }
  return undefined;
}

// A FieldPath is a list of elements, each optionally subscripted, and it has
// to flatten to the same spelling ErrorDetail uses ("tag_ids[2]") or the two
// sources cannot share one map.
function pathString(path: FieldPath | undefined): string {
  if (path === undefined) {
    return "";
  }

  return path.elements
    .map((element) => {
      const subscript = element.subscript;
      switch (subscript.case) {
        case "index":
        case "intKey":
        case "uintKey":
          return `${element.fieldName}[${subscript.value.toString()}]`;
        case "boolKey":
          return `${element.fieldName}[${String(subscript.value)}]`;
        case "stringKey":
          return `${element.fieldName}[${JSON.stringify(subscript.value)}]`;
        default:
          return element.fieldName;
      }
    })
    .join(".");
}
