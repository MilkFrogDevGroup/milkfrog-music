// Rewrites src/release.json from the release of the tag being deployed, so
// the Pages build links the version it was cut for instead of whichever one
// was checked in.
//
// A tag pushed a moment ago has no release yet: release.yml builds for a
// while before `gh release edit --draft=false` publishes it, so the deploy
// that tag push starts keeps the checked-in file and the published release's
// own deploy rewrites it. That fallback is only for a tag push (and a manual
// run from a branch); on the `release` event the release is right there, and
// coming back empty-handed means the site would keep advertising the previous
// version, as it did for 0.3.4 while the checked-in file still said 0.3.0.
// That case is a failure, not a fallback.

import { writeFile } from 'node:fs/promises'

const tag = process.env.TAG ?? ''
const repo = process.env.GITHUB_REPOSITORY ?? 'MilkFrogDevGroup/milkfrog-music'
const token = process.env.GH_TOKEN ?? process.env.GITHUB_TOKEN ?? ''
const published = process.env.GITHUB_EVENT_NAME === 'release'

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
  if (published) {
    console.error(`${tag} was just published, and the API does not answer for it`)
    process.exit(1)
  }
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
  if (published) {
    console.error(`${tag} is published without a single installer to link`)
    process.exit(1)
  }
  console.log(`${tag} has no assets yet, keeping src/release.json as it is`)
  process.exit(0)
}

const file = new URL('../src/release.json', import.meta.url)
await writeFile(
  file,
  `${JSON.stringify({ tag_name: release.tag_name, published_at: release.published_at, assets }, null, 2)}\n`,
)
console.log(`${tag}: ${assets.length} assets written to src/release.json`)
