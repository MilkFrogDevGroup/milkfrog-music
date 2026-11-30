import { HeadContent, Scripts, createRootRoute } from '@tanstack/solid-router'
import { HydrationScript } from 'solid-js/web'
import { Suspense, type JSX } from 'solid-js'
import { NotFound } from '../components/NotFound'
import { asset, origin, site } from '../site'
import { themeScript } from '../theme'
import css from '../styles.css?url'

export const Route = createRootRoute({
  head: () => ({
    meta: [
      { charSet: 'utf-8' },
      { name: 'viewport', content: 'width=device-width, initial-scale=1, viewport-fit=cover' },
      { title: site.title },
      { name: 'description', content: site.description },
      { name: 'theme-color', content: '#faf6e9', media: '(prefers-color-scheme: light)' },
      { name: 'theme-color', content: '#1f1c13', media: '(prefers-color-scheme: dark)' },
      { name: 'color-scheme', content: 'light dark' },
      { property: 'og:type', content: 'website' },
      { property: 'og:site_name', content: site.name },
      { property: 'og:title', content: site.title },
      { property: 'og:description', content: site.description },
      { property: 'og:image', content: origin + asset('og.png') },
      { property: 'og:image:width', content: '1200' },
      { property: 'og:image:height', content: '630' },
      { name: 'twitter:card', content: 'summary_large_image' },
      { name: 'twitter:image', content: origin + asset('og.png') },
    ],
    links: [
      { rel: 'icon', href: asset('favicon.svg'), type: 'image/svg+xml' },
      { rel: 'apple-touch-icon', href: asset('apple-touch-icon.png') },
      { rel: 'stylesheet', href: css },
    ],
  }),
  shellComponent: RootDocument,
  notFoundComponent: NotFound,
})

function RootDocument(props: { children: JSX.Element }) {
  return (
    <html lang="zh-CN">
      <head>
        <script innerHTML={themeScript} />
        <HydrationScript />
      </head>
      <body>
        <HeadContent />
        <Suspense>{props.children}</Suspense>
        <Scripts />
      </body>
    </html>
  )
}
