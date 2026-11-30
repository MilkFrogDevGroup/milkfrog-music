// Rewrites src/release.json from the release of the tag being deployed, so
// the Pages build links the version it was cut for instead of whichever one
// was checked in. A tag whose release does not exist yet (or a manual run
// from a branch) changes nothing: the file is checked in, and the site then
// links what it says.

import { writeFile } from 'node:fs/promises'

const tag = process.env.TAG ?? ''
const repo = process.env.GITHUB_REPOSITORY ?? 'MilkFrogDevGroup/milkfrog-music'
const token = process.env.GH_TOKEN ?? process.env.GITHUB_TOKEN ?? ''

if (!/^v\d/.test(tag)) {
  console.log(`not a version tag (${tag || 'none'}), keeping src/release.json as it is`)
  process.exit(0)
}

const response = await fetch(`https://api.github.com/repos/${repo}/releases/tags/${tag}`, {
  headers: {
    accept: 'application/vnd.github+json',
    'x-github-api-version': '2022-11-28',
    ...(token ? { authorization: `Bearer ${token}` } : {}),
  },
})

if (response.status === 404) {
  console.log(`${tag} has no release yet, keeping src/release.json as it is`)
  process.exit(0)
}
if (!response.ok) {
  console.error(`the API answered ${response.status} for ${tag}`)
  process.exit(1)
}

const release = await response.json()
// The update manifests drive the app's updater; they are not downloads.
const assets = release.assets
  .filter((asset) => !asset.name.startsWith('update-'))
  .map((asset) => ({ name: asset.name, size: asset.size }))
  .sort((a, b) => a.name.localeCompare(b.name))

if (assets.length === 0) {
  console.log(`${tag} has no assets yet, keeping src/release.json as it is`)
  process.exit(0)
}

const file = new URL('../src/release.json', import.meta.url)
await writeFile(
  file,
  `${JSON.stringify({ tag_name: release.tag_name, published_at: release.published_at, assets }, null, 2)}\n`,
)
console.log(`${tag}: ${assets.length} assets written to src/release.json`)
