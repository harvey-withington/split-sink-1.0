import type { Folder, Problem, Project, Status } from '../../app/frontend/src/lib/bridge'
import { t, tn } from '../../app/frontend/src/lib/i18n'
import type { ClientState } from './session'

// How things are said, in the app's own words.

export const statusOf = (status: Status): string => t(`status.${status}`)

export const problemOf = (problem: Problem): string => t(`problem.${problem.code}`, { detail: problem.detail })

export function placeOf(state: ClientState | undefined, account: string): string {
  const known = state?.accounts.find(({ name }) => name === account)
  return known ? t('to.cloud', { service: known.service, account }) : t('syncTo.notConnected', { account })
}

export const destinationOf = (state: ClientState | undefined, folder: Folder): string =>
  folder.to === 'cloud' ? placeOf(state, folder.account) : t(folder.to === 'nowhere' ? 'to.nowhere' : 'to.default')

/** What the user has to know or decide about a folder. */
export function noticesOf(state: ClientState | undefined, folder: Folder): string[] {
  const place = placeOf(state, folder.account)
  return [
    folder.problem && problemOf(folder.problem),
    folder.emptied && t(folder.emptied === 'here' ? 'folder.emptiedHere' : 'folder.emptiedThere', { place }),
    folder.conflicts.length > 0 && tn('conflict.title', folder.conflicts.length, { place }),
    folder.inUse.length > 0 && tn('folder.inUse', folder.inUse.length),
  ].filter((text) => typeof text === 'string' && text !== '') as string[]
}

/** The same for what belongs to no one folder. */
export function projectNotices(project: Project): string[] {
  return [
    ...project.problems.map(problemOf),
    ...(project.conflicts.length > 0 ? [tn('conflict.title', project.conflicts.length, { place: t('place.git') })] : []),
    ...(project.tooLarge.length > 0 ? [tn('git.tooLarge', project.tooLarge.length)] : []),
  ]
}
