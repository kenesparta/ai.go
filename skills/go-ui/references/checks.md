# Frontend checks and CI

Which `go-ui` rules automated tooling enforces on every build, and the exact ESLint, stylelint, TypeScript, axe, bundle-size and binding-drift setup to wire in from day one. Every lint rule message names the rule ID and the fix so agents and contributors correct violations without guessing.

Contents:

1. [What checks what](#what-checks-what)
2. [ESLint](#eslint)
3. [stylelint](#stylelint)
4. [CI](#ci)
5. [Pitfalls](#pitfalls)

## What checks what

| Rule | Automated check |
|---|---|
| UI-01 generated wire types | regenerate `tygo` / Wails bindings into an isolated temp dir and compare every filename and byte against `cmd/desktop/ui/src/bindings` and `web/src/bindings` before and after frontend scripts; CI also fails on any uncommitted/untracked diff |
| UI-02 one client module | ESLint `no-restricted-globals` (`fetch`) and `no-restricted-imports` (`**/wailsjs/go/**`), disabled only inside `src/api/**` |
| UI-12 cleanup and bundle budget | `@typescript-eslint/no-floating-promises`, `tsc --noEmit`, and `size-limit` in CI |
| UI-15 text, never HTML | ESLint `no-restricted-properties` (`innerHTML`, `outerHTML`, `insertAdjacentHTML`) plus framework rules (`react/no-danger`, `vue/no-v-html`, `svelte/no-at-html-tags`) |
| UI-08 tokens, not raw values | stylelint `color-no-hex`, `color-named` and `function-disallowed-list` (`rgb`, `rgba`, `hsl`, `hsla`), disabled only in `src/styles/tokens.css` |
| UI-09 WCAG 2.2 AA (automated subset) | `eslint-plugin-jsx-a11y` / `eslint-plugin-vuejs-accessibility` / `svelte-check`, plus `axe-core` in UI tests (keyboard navigation and screen-reader testing stay manual) |

Rules needing product or UX judgment (UI-03 through UI-07, UI-10, UI-11, UI-13, UI-14) remain review checks. Whenever review catches the same frontend mistake twice, promote it to a lint rule here.

## ESLint

```js
// eslint.config.js
import tseslint from "typescript-eslint";

const html = "Set textContent or build DOM elements: server and user text is never HTML (UI-15).";

export default tseslint.config(
  ...tseslint.configs.recommendedTypeChecked,
  {
    rules: {
      "no-restricted-globals": ["error", {
        name: "fetch",
        message: "Call the Go API through src/api/client.ts so timeouts, abort signals and AppError apply (UI-02).",
      }],
      "no-restricted-imports": ["error", {
        patterns: [{
          group: ["**/wailsjs/go/**"],
          message: "Call Wails bindings through src/api/client.ts so timeouts and CommandError normalization apply (UI-02).",
        }],
      }],
      "no-restricted-properties": ["error",
        { property: "innerHTML", message: html },
        { property: "outerHTML", message: html },
        { property: "insertAdjacentHTML", message: html },
      ],
      "@typescript-eslint/no-floating-promises": "error",
    },
  },
  {
    // The one module allowed to invoke fetch or generated Wails Go bindings directly.
    files: ["src/api/**"],
    rules: { "no-restricted-globals": "off", "no-restricted-imports": "off" },
  },
);
```

Enable your framework's raw-HTML rule (`react/no-danger`, `vue/no-v-html`, `svelte/no-at-html-tags`) with the same `html` message. Any legitimate exception (for example, pre-sanitized Markdown) uses a single-line disable comment stating why, never a file-wide disable.

## stylelint

```json
{
  "rules": {
    "color-no-hex": [true, { "message": "Use a color token from src/styles/tokens.css (UI-08)." }],
    "color-named": ["never", { "message": "Use a color token from src/styles/tokens.css (UI-08)." }],
    "function-disallowed-list": [["rgb", "rgba", "hsl", "hsla"], { "message": "Use a color token from src/styles/tokens.css (UI-08)." }]
  },
  "overrides": [
    {
      "files": ["src/styles/tokens.css"],
      "rules": { "color-no-hex": null, "color-named": null, "function-disallowed-list": null }
    }
  ]
}
```

Once the spacing and radius token scale stabilizes, add `stylelint-declaration-strict-value` so `padding`, `margin`, `gap` and `border-radius` require `var(--...)` tokens too.

## CI

```yaml
- name: Install frontend dependencies
  run: |
    for ui in cmd/desktop/ui web; do
      if [ -f "$ui/package.json" ]; then npm ci --prefix "$ui"; fi
    done
- name: Verify generated bindings against clean tygo/Wails output
  run: go run ./tools/checkrules --check-bindings
- name: Lint, typecheck, test and enforce bundle budget
  run: |
    for ui in cmd/desktop/ui web; do
      if [ -f "$ui/package.json" ]; then
        npm run --prefix "$ui" lint
        npm run --prefix "$ui" typecheck   # tsc --noEmit
        npm run --prefix "$ui" test        # unit + axe-core checks
        npm run --prefix "$ui" size        # size-limit budget (UI-12)
      fi
    done
- name: Re-verify bindings and require clean checkout after frontend scripts
  run: |
    go run ./tools/checkrules --check-bindings
    changes="$(git status --porcelain --untracked-files=all -- cmd/desktop/ui/src/bindings web/src/bindings)"
    test -z "$changes" || { printf '%s\n' "$changes"; exit 1; }
```

Generating bindings into a fresh temporary directory and comparing every relative path and byte count catches three drift modes without mutating the git index locally: a modified DTO whose `.ts` file was not regenerated, an uncommitted valid addition (passes locally once generated, rejected in CI if untracked), and a deleted Go DTO whose obsolete `.ts` file was left behind. Re-checking after `npm run test` ensures no frontend script silently mutated or created binding files.

## Pitfalls

- Configuring ESLint or stylelint rules as `"warn"` without `--max-warnings 0`: warnings scroll past in CI and regressions slip in (UI-02, UI-15).
- Checking `git diff --exit-code` instead of `git status --porcelain --untracked-files=all`: misses untracked binding files written during tests (UI-01).
- Checking binding drift only before frontend scripts run: misses scripts that overwrite bindings afterward (UI-01).
- Omitting the `src/api/**` override on `no-restricted-globals` / `no-restricted-imports`: forces contributors to disable the rule globally (UI-02).
- Enforcing strict spacing tokens before the visual scale is settled: creates noisy PRs that tempt teams to disable stylelint altogether; enforce colors first (UI-08).
