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
      ],
    },
  },
);
