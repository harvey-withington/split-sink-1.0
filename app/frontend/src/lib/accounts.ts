import type { Account } from './bridge'
import { t } from './i18n'

export const find = (accounts: Account[], name: string): Account | undefined =>
  accounts.find((account) => account.name === name)

/** An account in words: "S3 (work)". */
export const labelOf = (account: Account): string => t('to.cloud', { service: account.service, account: account.name })

/** The same for a nickname from a project, which this PC may not know. */
export function placeOf(accounts: Account[], name: string): string {
  const account = find(accounts, name)
  return account ? labelOf(account) : t('place.account', { name })
}
