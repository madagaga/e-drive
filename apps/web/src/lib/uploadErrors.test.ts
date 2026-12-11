import { afterEach, describe, expect, it } from 'vitest'
import { TusError, type TusErrorCode } from '../api/tus'
import { setLocalePref } from '../i18n'
import { toUploadFailure, uploadErrorText } from './uploadErrors'

afterEach(() => setLocalePref('en'))

const cases: [TusErrorCode, string, string][] = [
  ['sessionExpired', 'Your session has expired', 'Votre session a expiré'],
  ['tooLarge', 'The file is larger than the server allows', 'Le fichier dépasse la taille autorisée par le serveur'],
  ['caseCollision', 'A file whose name differs only by case already exists here', 'Un fichier dont le nom ne diffère que par la casse existe déjà ici'],
  ['folderExists', 'A folder with this name already exists here', 'Un dossier portant ce nom existe déjà ici'],
  ['spaceUnavailable', 'The space is read-only, offline or suspended', 'L’espace est en lecture seule, hors ligne ou suspendu'],
  ['spaceBusy', 'The space is busy (a scan is running): try the upload again in a moment', 'L’espace est occupé (une analyse est en cours) : réessayez l’envoi dans un instant'],
  ['noLocation', 'The server did not return an upload location', 'Le serveur n’a pas indiqué où envoyer le fichier'],
  ['badOffset', 'The server sent an invalid upload position', 'Le serveur a renvoyé une position d’envoi invalide'],
  ['network', 'Network error during upload', 'Erreur réseau pendant l’envoi'],
  ['retriesExhausted', 'Upload failed after several retries', 'L’envoi a échoué après plusieurs tentatives'],
]

describe('upload failures', () => {
  it.each(cases)('%s is translated', (code, en, fr) => {
    const f = toUploadFailure(new TusError(code, undefined, true))
    expect(uploadErrorText(f)).toBe(en)
    setLocalePref('fr')
    expect(uploadErrorText(f)).toBe(fr)
  })

  it('names the step and the status of a generic failure', () => {
    const e = new TusError('stepFailed', 503, false, { params: { step: 'send', status: 503 } })
    expect(e.message).toBe('Upload send failed (HTTP 503)')
    const f = toUploadFailure(e)
    expect(uploadErrorText(f)).toBe('Sending the file failed (HTTP 503)')
    setLocalePref('fr')
    expect(uploadErrorText(f)).toBe('L’envoi du fichier a échoué (HTTP 503)')
    expect(uploadErrorText(toUploadFailure(new TusError('stepFailed', 500, false, { params: { step: 'create', status: 500 } })))).toMatch(/démarrer/)
    expect(uploadErrorText(toUploadFailure(new TusError('stepFailed', 500, false, { params: { step: 'resume', status: 500 } })))).toMatch(/reprise/)
  })

  it('falls back to a generic label for an unknown error, in both languages', () => {
    const f = toUploadFailure(new Error('boom'))
    expect(uploadErrorText(f)).toBe('Upload failed')
    setLocalePref('fr')
    expect(uploadErrorText(f)).toBe('Échec de l’envoi')
  })
})
