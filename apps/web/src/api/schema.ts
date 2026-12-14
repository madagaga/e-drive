// Types of the API generated from api/openapi.yaml (`bun run gen:api` writes schema.gen.ts). The hand-written types of
// this folder are aliases of these schemas: when the spec and the client drift apart, the type check fails.

import type { components } from './schema.gen'

export type { components, operations, paths } from './schema.gen'

/** The schemas of the spec by name. */
export type Schemas = components['schemas']