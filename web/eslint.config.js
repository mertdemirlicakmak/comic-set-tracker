// ESLint exists here for one job: enforcing the data-testid convention on
// interactive elements (spec §9 — "{screen}-{element}-{identifier}", enforced
// by lint rule). General style linting is deliberately left to the compiler
// and code review; do not grow this into a style gate.
import tseslint from "typescript-eslint";

// A data-testid is required on anything a test would click, type into, or
// drag: intrinsic interactive elements, and any intrinsic element wired to an
// interaction handler. Only lowercase (DOM) elements are checked — a React
// component receiving an onSubmit prop renders its own DOM, and the testid
// belongs on that DOM, inside the component.
const interactiveElements =
  'JSXOpeningElement[name.name=/^(a|button|input|select|textarea)$/]';
const interactionHandlers =
  "JSXOpeningElement[name.name=/^[a-z]/]:has(JSXAttribute[name.name=/^on(Click|DoubleClick|Change|Submit|Input|KeyDown|KeyUp|KeyPress|PointerDown|PointerUp|MouseDown|MouseUp|TouchStart|TouchEnd|DragStart|DragEnd|DragOver|Drop)$/])";
const missingTestId = ':not(:has(JSXAttribute[name.name="data-testid"]))';

// react-router's <Link>/<NavLink> render an anchor, but they are capitalised
// and so invisible to interactiveElements above, which is lowercase-DOM-only
// on purpose. Named explicitly rather than by widening that selector: every
// other capitalised element renders its own DOM and owns its own testid.
const routerLinks = "JSXOpeningElement[name.name=/^(Link|NavLink)$/]";

// Having a testid is half the convention; the other half is its SHAPE,
// {screen}-{element}-{identifier} — at least three lowercase segments. The
// selectors below describe the ways an attribute can get that wrong, because
// no-restricted-syntax reports when a selector MATCHES.
//
// Both spellings are checked. `data-testid` is what reaches the DOM;
// `testId` (and `retryTestId`, `searchTestId`, …) is how a shared component
// takes one, and the string is written at the CALL SITE, which is the only
// place its shape can be read.
const attribute = 'JSXAttribute[name.name="data-testid"]';
const forwarded = "JSXAttribute[name.name=/^(testId|[a-z][A-Za-z0-9]*TestId)$/]";
const testId = `:matches(${attribute}, ${forwarded})`;

// A static value that does not conform. data-testid="x" is the case this
// closes: it satisfied the "has a testid" rules above and told a test nothing.
const badLiteral =
  '[value.type="Literal"][value.value!=/^[a-z][a-z0-9]*(-[a-z0-9]+){2,}$/]';

// Template literals are how the convention's dynamic identifiers are written
// (`setlist-item-drag-handle-${i}`), so they are checked on their static text
// only. A value.value check does NOT work here: for a JSXExpressionContainer
// value.value is undefined, regex.test(undefined) tests the string
// "undefined", and the rule would fail open.
//
// Two shapes are legal. The identifier is dynamic — `library-bit-row-${id}`,
// whose leading quasi is a well-formed stem ending in a hyphen. Or the SCREEN
// is dynamic — `${screen}-tag-option-${id}` — which is what a component
// shared by several screens (TagPicker) has to write; there the leading quasi
// is empty and the shape lives in the second one.
const dynamicIdentifier =
  '[value.expression.quasis.0.value.raw=/^[a-z][a-z0-9]*(-[a-z0-9]+){2,}-$/]';
const dynamicScreen =
  '[value.expression.quasis.0.value.raw=""]' +
  '[value.expression.quasis.1.value.raw=/^-[a-z0-9]+(-[a-z0-9]+)+/]';

// The one non-literal escape: a shared component forwarding the testid prop
// it was handed. Restricted to identifiers NAMED like the convention, so a
// conditional, a call, or a member expression still fails — those hide the
// string from this file entirely.
const forwardedValue =
  '[value.expression.type="Identifier"][value.expression.name=/^(testId|[a-z][A-Za-z0-9]*TestId)$/]';

export default tseslint.config(
  {
    ignores: ["dist/**", "src/gen/**"],
  },
  {
    files: ["src/**/*.{ts,tsx}"],
    languageOptions: {
      parser: tseslint.parser,
      parserOptions: {
        ecmaFeatures: { jsx: true },
      },
    },
    rules: {
      "no-restricted-syntax": [
        "error",
        {
          selector: `${interactiveElements}${missingTestId}`,
          message:
            'Interactive elements need data-testid="{screen}-{element}-{identifier}" (spec §9).',
        },
        {
          selector: `${interactionHandlers}${missingTestId}`,
          message:
            'Elements with interaction handlers need data-testid="{screen}-{element}-{identifier}" (spec §9).',
        },
        {
          selector: `${routerLinks}${missingTestId}`,
          message:
            '<Link>/<NavLink> render an anchor: they need data-testid="{screen}-{element}-{identifier}" (spec §9).',
        },
        {
          selector: `${testId}${badLiteral}`,
          message:
            "A testid must be {screen}-{element}-{identifier} — at least three lowercase-and-digit segments joined by hyphens (spec §9).",
        },
        {
          selector: `${testId}[value.expression.type="TemplateLiteral"]:not(${dynamicIdentifier}):not(${dynamicScreen})`,
          message:
            "An interpolated testid must read {screen}-{element}-{identifier} with only the identifier — or only the screen — interpolated (spec §9).",
        },
        {
          selector: `${testId}:not([value.type="Literal"]):not([value.expression.type="TemplateLiteral"]):not(${forwardedValue})`,
          message:
            "A testid must be a literal, a template literal, or a forwarded testId prop, so its shape is readable at lint time (spec §9).",
        },
      ],
    },
  },
);
