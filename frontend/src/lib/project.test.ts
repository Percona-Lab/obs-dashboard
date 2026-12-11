import { describe, it, expect } from 'vitest'
import { projectInProduct, prProjectProduct } from './project'

const ids = ['ppg', 'tool', 'tools']

describe('projectInProduct', () => {
  it('keeps the PR projects of the product and its subtree', () => {
    expect(projectInProduct('PR:pr-5:tools', 'tools', ids)).toBe(true)
    expect(projectInProduct('PR:pr-5:tools:staging:percona-release', 'tools', ids)).toBe(true)
  })
  it('keeps the shared PR projects under every product', () => {
    for (const id of ids) {
      expect(projectInProduct('PR:pr-5:common', id, ids)).toBe(true)
      expect(projectInProduct('PR:pr-5:common:deps', id, ids)).toBe(true)
    }
  })
  it('drops the PR projects of another product', () => {
    expect(projectInProduct('PR:pr-5:ppg:staging:17', 'tools', ids)).toBe(false)
    expect(projectInProduct('PR:pr-5:tools:staging:x', 'ppg', ids)).toBe(false)
  })
  it('does not let tool and tools see each other', () => {
    expect(projectInProduct('PR:pr-5:tools:staging:x', 'tool', ids)).toBe(false)
    expect(projectInProduct('PR:pr-5:tool:staging:x', 'tools', ids)).toBe(false)
    expect(prProjectProduct('PR:pr-5:tools:staging:x', ids)).toBe('tools')
  })
  it('leaves non-PR projects alone', () => {
    expect(projectInProduct('ppg:staging:17', 'tools', ids)).toBe(true)
    expect(prProjectProduct('common:deps', ids)).toBeUndefined()
  })
})
