# apps/web — e-drive front end

Vue 3 + TypeScript strict + Vite, runtime dependencies: Vue and `qrcode-generator` (MIT, used only by the first-run setup screen, loaded on demand). Package manager: **bun**.

```
bun install
bun run dev        # http://localhost:5173, proxies /api and /healthz to http://localhost:8080
bun run typecheck
bun run test
bun run build
```

`bun run build` empties then fills `apps/server/internal/web/dist` (embedded in the Go binary via `go:embed`) and recreates `dist/.gitkeep`.

API types: to be generated from `api/openapi.yaml`.

## Duplicates, archive and hidden items

- `/duplicates` (`views/DuplicatesView.vue`): exact copies and similar pictures, group by group, with the side-by-side comparison, the suggested original pre-selected (`lib/duplicates.ts` holds the selection rules: at least one file is always kept) and an Undo toast after trashing. The sidebar badge and the toast announcing new groups come from `composables/useDuplicates.ts` (the summary is polled every minute).
- `/archive` lists the pictures taken out of the timeline, `/hidden` the files hidden from the e-drive views; both only offer to bring them back.
