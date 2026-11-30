import { defineConfig } from 'vite'
import { tanstackStart } from '@tanstack/solid-start/plugin/vite'
import solid from 'vite-plugin-solid'

// The site is served from the root everywhere it is deployed; SITE_BASE is
// for hosting it under a subpath, such as a project page without a custom
// domain.
export default defineConfig({
  base: process.env.SITE_BASE || '/',
  plugins: [
    // Every page is rendered at build time, so the site is plain files that
    // a static host serves as assets. The release the download page links to
    // is written down in src/site.ts, so the build needs no network.
    tanstackStart({
      prerender: {
        enabled: true,
        crawlLinks: true,
        failOnError: true,
        // Links to a section of a page are that page.
        filter: ({ path }) => !path.includes('#'),
      },
      // Cloudflare serves 404.html for paths that have no file.
      pages: [{ path: '/404', prerender: { autoSubfolderIndex: false } }],
    }),
    solid({ ssr: true }),
  ],
})
