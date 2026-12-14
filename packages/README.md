# packages

Generated client libraries of the HTTP API. Nothing here is written by hand.

## e_drive_api (Dart)

The Dart client (dio and its models) for the Flutter app, generated from `api/openapi.yaml`:

```sh
bash scripts/gen-api-dart.sh     # writes packages/e_drive_api (Docker only; the generator image is pinned)
```

The Flutter app (`apps/mobile`) does not exist yet, so the generated package is not committed: the script is ready for
when it does. Once `packages/e_drive_api` is committed, add the same check as for the web types to the `openapi` job of
`.github/workflows/ci.yml` (regenerate, then `git diff --exit-code`). Until then CI only generates the client into a
throwaway folder to prove that the spec is consumable.

The TypeScript types of the web UI are generated separately (`bun run gen:api` in `apps/web`).