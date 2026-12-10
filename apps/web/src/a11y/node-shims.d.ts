// Minimal typings for the two Node APIs the token test uses (the project does not depend on @types/node).
declare module 'node:fs' {
  export function readFileSync(path: string, encoding: 'utf8'): string
}
declare module 'node:path' {
  export function resolve(...parts: string[]): string
}
declare const process: { cwd(): string }
