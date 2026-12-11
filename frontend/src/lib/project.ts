// Logical project names are root-free: "ppg:staging:17", "ppg:common",
// "common", "PR:pr-92:ppg:staging:17", "ppg:releases:17".

export function isPRProject(project: string): boolean {
  return project.split(':')[0] === 'PR'
}

function inTree(project: string, base: string): boolean {
  return project === base || project.startsWith(base + ':')
}

// Does project belong to the context with this prefix? A context covers its
// own subtree plus shared common trees: PR contexts add PR:<pr>:common;
// product (devel/staging) contexts add <product>:common and the global
// common tree. Release contexts are exact subtrees.
export function projectInContext(project: string, prefix: string): boolean {
  if (!prefix || inTree(project, prefix)) return true
  const parts = prefix.split(':')
  if (parts[0] === 'PR') return inTree(project, `${parts.slice(0, 2).join(':')}:common`)
  if (parts[1] === 'releases') return false
  return inTree(project, `${parts[0]}:common`) || inTree(project, 'common')
}

// Product a PR project belongs to: the segment after PR:<pr>, when it is a
// product id. PR:<pr>:common and other shared trees belong to no product.
export function prProjectProduct(project: string, productIds: string[]): string | undefined {
  const parts = project.split(':')
  const prIdx = parts.findIndex(p => p.toLowerCase() === 'pr')
  if (prIdx < 0) return undefined
  const owner = parts[prIdx + 2]
  return owner !== undefined && productIds.includes(owner) ? owner : undefined
}

// Is the project shown under this product? A PR project shows only when the
// segment after PR:<pr> is this product or the shared "common" (PR:<pr>:common
// subtree); a project of another or unlisted product is hidden everywhere.
// Non-PR projects and the bare PR root are never filtered here.
export function projectInProduct(project: string, productId: string): boolean {
  const parts = project.split(':')
  const prIdx = parts.findIndex(p => p.toLowerCase() === 'pr')
  if (prIdx < 0) return true
  const owner = parts[prIdx + 2]
  return owner === undefined || owner === productId || owner === 'common'
}
