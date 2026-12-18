# packages

Generated client libraries of the HTTP API. Nothing here is written by hand.

## e_drive_api (Dart)

The Dart client (dio and its models, built_value) of the Flutter app (`apps/mobile`, which depends on it by path),
generated from `api/openapi.yaml`:

```sh
bash scripts/gen-api-dart.sh     # writes packages/e_drive_api (Docker only; the generator image is pinned)
```

Only the operations the app calls are generated (the list is in the script): the whole spec makes about 700 files. The
committed files are the generator output; the built_value part (`*.g.dart`) is not versioned and is built with
`dart run build_runner build` (see `apps/mobile/README.md`). The `openapi` job of `.github/workflows/ci.yml`
regenerates the package and fails if the committed files differ, like the TypeScript types of the web UI.

The TypeScript types of the web UI are generated separately (`bun run gen:api` in `apps/web`).
