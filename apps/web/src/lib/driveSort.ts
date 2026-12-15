import { t } from '../i18n/drive'
import type { SortKey } from './sorting'

/** Label of a sort key in the Drive toolbar and sort menu. */
export function sortLabel(k: SortKey): string {
  return k === 'name' ? t('drive.sortName') : k === 'size' ? t('drive.sortSize') : t('drive.sortModified')
}
