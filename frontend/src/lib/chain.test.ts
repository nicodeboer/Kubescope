import { describe, expect, it } from 'vitest'
import { chainOf } from './chain'

// Two apps in one namespace that share a ServiceAccount and a Secret:
//
//   ing -> svc-web -> pod-web-1, pod-web-2 <- rs-web <- dep-web
//          svc-api -> pod-api              <- rs-api <- dep-api
//   pod-web-* -> cm-web, secret-shared, sa-default
//   pod-api   -> cm-api, secret-shared, sa-default
const edges = [
  ['ing', 'svc-web'],
  ['svc-web', 'pod-web-1'],
  ['svc-web', 'pod-web-2'],
  ['svc-api', 'pod-api'],
  ['dep-web', 'rs-web'],
  ['rs-web', 'pod-web-1'],
  ['rs-web', 'pod-web-2'],
  ['dep-api', 'rs-api'],
  ['rs-api', 'pod-api'],
  ['pod-web-1', 'cm-web'],
  ['pod-web-2', 'cm-web'],
  ['pod-api', 'cm-api'],
  ['pod-web-1', 'secret-shared'],
  ['pod-api', 'secret-shared'],
  ['pod-web-1', 'sa-default'],
  ['pod-web-2', 'sa-default'],
  ['pod-api', 'sa-default'],
].map(([source, target]) => ({ source, target }))

const isPod = (id: string) => id.startsWith('pod-')
const chain = (id: string) => [...chainOf(id, edges, isPod)].sort()

const web = ['cm-web', 'dep-web', 'ing', 'pod-web-1', 'pod-web-2', 'rs-web', 'sa-default', 'secret-shared', 'svc-web']

describe('chainOf', () => {
  it('Deployment: down to config, and up through its pods to Service and Ingress', () => {
    expect(chain('dep-web')).toEqual(web)
  })

  it('Ingress: down to the pods, then up to the Deployment behind them', () => {
    expect(chain('ing')).toEqual(web)
  })

  it('Pod: only its own controllers, Services and config, not its sibling pod', () => {
    expect(chain('pod-web-1')).toEqual(['cm-web', 'dep-web', 'ing', 'pod-web-1', 'rs-web', 'sa-default', 'secret-shared', 'svc-web'])
  })

  it('ConfigMap: everything that depends on it, but not the other app', () => {
    expect(chain('cm-web')).toEqual(['cm-web', 'dep-web', 'ing', 'pod-web-1', 'pod-web-2', 'rs-web', 'svc-web'])
  })

  it('shared Secret: all users of it, but not their other config', () => {
    const c = chain('secret-shared')
    expect(c).toContain('dep-web')
    expect(c).toContain('dep-api')
    expect(c).not.toContain('cm-web')
    expect(c).not.toContain('sa-default')
  })

  it('a shared ServiceAccount does not drag the other app into a Deployment chain', () => {
    expect(chain('dep-web')).not.toContain('pod-api')
    expect(chain('dep-web')).not.toContain('dep-api')
  })

  it('an isolated object is its own chain', () => {
    expect(chain('lonely')).toEqual(['lonely'])
  })
})
