import { Link } from "react-router";
import { EmptyState } from "../components/EmptyState";

// Every deep link in this app is a bit id, so a miss is almost always a bit
// that was typed wrong or an old link — say that, and put the library one tap
// away rather than offering a back button the browser already has.
export function NotFoundScreen() {
  return (
    <EmptyState
      headline="No such page."
      direction="The address does not match anything here. The library is where everything starts."
      action={
        <Link
          data-testid="notfound-library-link"
          to="/bits"
          className="rounded-md bg-tungsten-400 px-3 py-2 text-sm font-semibold text-ink-950 transition-colors hover:bg-tungsten-300"
        >
          Open the library
        </Link>
      }
    />
  );
}
