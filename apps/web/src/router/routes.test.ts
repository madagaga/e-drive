import { describe, expect, it } from 'vitest'
import { activityUrl, allSpacesUrl, archiveUrl, driveUrl, hiddenUrl, importUrl, parseRoute, remoteUrl, settingsUrl, trashUrl } from './routes'

describe('parseRoute', () => {
  it('knows the top-level routes', () => {
    expect(parseRoute('/')).toEqual({ name: 'home' })
    expect(parseRoute('/drive')).toEqual({ name: 'allspaces' })
    expect(parseRoute('/drive/x')).toEqual({ name: 'notfound' })
    expect(allSpacesUrl()).toBe('/drive')
    expect(parseRoute('/setup')).toEqual({ name: 'setup' })
    expect(parseRoute('/login')).toEqual({ name: 'login' })
    expect(parseRoute('/photos')).toEqual({ name: 'photos' })
    expect(parseRoute('/settings')).toEqual({ name: 'settings', tab: 'account' })
    expect(parseRoute('/duplicates')).toEqual({ name: 'duplicates' })
    expect(parseRoute('/import')).toEqual({ name: 'import' })
    expect(parseRoute('/import/x')).toEqual({ name: 'notfound' })
    expect(parseRoute('/settings/import')).toEqual({ name: 'notfound' })
    expect(parseRoute('/archive')).toEqual({ name: 'archive' })
    expect(parseRoute('/hidden')).toEqual({ name: 'hidden' })
    expect(parseRoute('/links')).toEqual({ name: 'links' })
    expect(parseRoute('/activity')).toEqual({ name: 'activity' })
    expect(parseRoute('/nope')).toEqual({ name: 'notfound' })
  })

  it('addresses every settings tab', () => {
    for (const tab of ['account', 'security', 'sessions', 'appearance', 'archive', 'spaces', 'storage', 'backup', 'system', 'parameters', 'activity']) {
      expect(parseRoute(`/settings/${tab}`)).toEqual({ name: 'settings', tab })
      expect(parseRoute(settingsUrl(tab as never))).toEqual({ name: 'settings', tab })
    }
    expect(parseRoute('/settings/security/')).toEqual({ name: 'settings', tab: 'security' })
    expect(parseRoute('/settings/nope')).toEqual({ name: 'notfound' })
    expect(parseRoute('/settings/security/extra')).toEqual({ name: 'notfound' })
    expect(settingsUrl()).toBe('/settings')
    expect(activityUrl()).toBe('/settings/activity')
    expect(importUrl()).toBe('/import')
    expect(archiveUrl()).toBe('/settings/archive')
    expect(hiddenUrl()).toBe('/settings/archive')
  })

  it('parses space folders', () => {
    expect(parseRoute('/s/abc')).toEqual({ name: 'drive', spaceId: 'abc', path: '/' })
    expect(parseRoute('/s/abc/Documents/My%20Files')).toEqual({
      name: 'drive',
      spaceId: 'abc',
      path: '/Documents/My Files',
    })
  })

  it('parses the trash and tells it from a folder named trash', () => {
    expect(parseRoute('/trash')).toEqual({ name: 'trash' })
    expect(parseRoute('/s/abc/trash')).toEqual({ name: 'spacetrash', spaceId: 'abc' })
    expect(parseRoute('/s/abc/%74rash')).toEqual({ name: 'drive', spaceId: 'abc', path: '/trash' })
    expect(parseRoute('/s/abc/docs/trash')).toEqual({ name: 'drive', spaceId: 'abc', path: '/docs/trash' })
  })

  it('rejects malformed escapes', () => {
    expect(parseRoute('/s/abc/%E0%A4%A')).toEqual({ name: 'notfound' })
  })
})

describe('remote disks', () => {
  it('parses the folders of a remote disk', () => {
    expect(parseRoute('/r/d1')).toEqual({ name: 'remote', diskId: 'd1', path: '' })
    expect(parseRoute('/r/d1/a/My%20Files')).toEqual({ name: 'remote', diskId: 'd1', path: 'a/My Files' })
    expect(parseRoute('/r')).toEqual({ name: 'notfound' })
    expect(parseRoute('/r/d1/%E0%A4%A')).toEqual({ name: 'notfound' })
  })
  it('round-trips awkward names', () => {
    for (const p of ['', 'a', 'a b/c#d', 'é/ü?x=1', '100%/a']) {
      expect(parseRoute(remoteUrl('d1', p))).toEqual({ name: 'remote', diskId: 'd1', path: p })
    }
  })
})

describe('driveUrl / trashUrl', () => {
  it('round-trips awkward names', () => {
    for (const p of ['/', '/a', '/a b/c#d', '/é/ü?x=1', '/trash', '/100%/a']) {
      const url = driveUrl('sp1', p)
      expect(parseRoute(url)).toEqual({ name: 'drive', spaceId: 'sp1', path: p })
    }
  })

  it('does not collide with the trash route', () => {
    expect(driveUrl('sp1', '/trash')).toBe('/s/sp1/%74rash')
    expect(trashUrl('sp1')).toBe('/trash?space=sp1')
    expect(trashUrl()).toBe('/trash')
  })
})
