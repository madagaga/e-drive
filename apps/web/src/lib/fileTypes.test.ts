import { describe, expect, it } from 'vitest'
import { fileKind, openMode, opensInline } from './fileTypes'

describe('fileKind', () => {
  it('gives each document type its own badge and colour', () => {
    const cases: Array<[string, string, string]> = [
      ['report.pdf', 'PDF', '#b91c1c'],
      ['letter.docx', 'DOCX', '#1d4ed8'],
      ['old.doc', 'DOC', '#1d4ed8'],
      ['sheet.xlsx', 'XLSX', '#15803d'],
      ['deck.pptx', 'PPTX', '#c2410c'],
      ['notes.txt', 'TXT', '#4b5563'],
      ['README.md', 'MD', '#4338ca'],
      ['data.csv', 'CSV', '#0f766e'],
      ['logo.svg', 'SVG', '#a21caf'],
    ]
    for (const [name, label, color] of cases) {
      expect(fileKind(name), name).toMatchObject({ label, color })
    }
  })

  it('does not show markdown as text (the .md bug)', () => {
    expect(fileKind('a.md').label).toBe('MD')
    expect(fileKind('a.markdown').label).toBe('MD')
    expect(fileKind('a.md').color).not.toBe(fileKind('a.txt').color)
    expect(fileKind('a.md').category).toBe('markdown')
    expect(fileKind('a.txt').category).toBe('text')
  })

  it('distinguishes the OpenDocument variants from the Microsoft ones', () => {
    expect(fileKind('a.odt')).toMatchObject({ label: 'ODT', category: 'word' })
    expect(fileKind('a.ods')).toMatchObject({ label: 'ODS', category: 'sheet' })
    expect(fileKind('a.odp')).toMatchObject({ label: 'ODP', category: 'slides' })
    expect(fileKind('a.odt').color).not.toBe(fileKind('a.docx').color)
    expect(fileKind('a.ods').color).not.toBe(fileKind('a.xlsx').color)
    expect(fileKind('a.odp').color).not.toBe(fileKind('a.pptx').color)
  })

  it('knows archives, audio and pictures', () => {
    expect(fileKind('a.zip')).toMatchObject({ label: 'ZIP', category: 'archive' })
    expect(fileKind('a.7z')).toMatchObject({ label: '7Z', category: 'archive' })
    expect(fileKind('a.mp3')).toMatchObject({ label: 'MP3', category: 'audio' })
    expect(fileKind('a.flac')).toMatchObject({ label: 'FLAC', category: 'audio' })
    expect(fileKind('a.jpg')).toMatchObject({ label: 'IMG', category: 'image' })
    expect(fileKind('a.mp4')).toMatchObject({ label: 'MP4', category: 'video' })
  })

  it('is case-insensitive and looks at the last extension only', () => {
    expect(fileKind('REPORT.PDF').label).toBe('PDF')
    expect(fileKind('archive.tar.gz').label).toBe('GZ')
    expect(fileKind('my.notes.v2.md').label).toBe('MD')
  })

  it('shows the extension of an unknown type, and a question mark when there is none', () => {
    expect(fileKind('a.xyz')).toMatchObject({ label: 'XYZ', category: 'unknown' })
    expect(fileKind('a.verylong').label).toBe('VERY')
    expect(fileKind('Makefile')).toMatchObject({ label: '?', category: 'unknown' })
    expect(fileKind('.hidden').label).toBe('?')
  })
})

describe('openMode', () => {
  it('shows PDF, text, pictures and audio in the browser', () => {
    for (const n of ['a.pdf', 'a.txt', 'a.md', 'a.csv', 'a.json', 'a.html', 'a.png', 'a.jpg', 'a.mp3', 'a.flac', 'A.PDF']) {
      expect(openMode(n), n).toBe('inline')
      expect(opensInline(n), n).toBe(true)
    }
  })

  it('never shows SVG, Office files, archives or unknown files inline', () => {
    for (const n of ['a.svg', 'a.SVG', 'a.docx', 'a.xlsx', 'a.pptx', 'a.odt', 'a.zip', 'a.exe', 'a.js', 'noext']) {
      expect(openMode(n), n).toBe('download')
      expect(opensInline(n), n).toBe(false)
    }
  })
})
