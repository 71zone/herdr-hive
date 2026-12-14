import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitepress'
import { mermaidSvg } from './mermaid'

const docsDir = dirname(fileURLToPath(import.meta.url)) + '/..'
const guideOrder = [
  'what-is-hive',
  'get-started',
  'day-to-day',
  'messages',
  'queen-watch',
  'when-things-go-wrong',
  'cost-and-quota',
  'glossary',
]

function titleFor(file: string): string {
  const markdown = readFileSync(file, 'utf8')
  const frontmatterTitle = markdown.match(/^title:\s*["']?(.+?)["']?\s*$/m)?.[1]
  const heading = markdown.match(/^#\s+(.+?)\s*#*$/m)?.[1]
  return (frontmatterTitle ?? heading ?? relative(docsDir, file).replace(/\.md$/, ''))
    .replace(/[`*_]/g, '')
}

function sectionItems(directory: string) {
  const indexFile = join(directory, 'index.md')
  const markdown = readFileSync(indexFile, 'utf8')
  const links = [...markdown.matchAll(/\[[^\]]+\]\(([^)#]+\.md)(?:#[^)]*)?\)/g)]
  return links.flatMap(([, link]) => {
    const target = resolve(directory, link)
    if (!target.startsWith(resolve(docsDir, 'tech') + '/') || !target.endsWith('.md')) return []
    const path = relative(docsDir, target).replace(/\.md$/, '')
    if (target === indexFile) return []
    const isDirectoryIndex = target.endsWith('/index.md')
    if (isDirectoryIndex) {
      const subdirectory = dirname(target)
      const nestedIndex = join(subdirectory, 'index.md')
      if (!readdirSync(subdirectory).some((entry) => entry === 'index.md')) return []
      return [{ text: titleFor(nestedIndex), link: `/${relative(docsDir, subdirectory)}/`, items: sectionItems(subdirectory) }]
    }
    if (dirname(target) !== resolve(directory)) return []
    return [{ text: titleFor(target), link: `/${path}` }]
  })
}

const technicalSidebar = sectionItems(join(docsDir, 'tech'))

export default defineConfig({
  title: 'hive',
  description: 'Guides and technical reference for hive, a small Go orchestrator for coding agents in Herdr tabs.',
  base: '/herdr-hive/',
  cleanUrls: true,
  lastUpdated: true,
  ignoreDeadLinks: false,
  markdown: { config: mermaidSvg },
  // English is the root locale; a translation adds an entry here and a
  // folder of pages (docs/vi/ for `vi`), keeping the same file names.
  locales: { root: { label: 'English', lang: 'en' } },
  themeConfig: {
    nav: [
      { text: 'Guide', link: '/' },
      { text: 'Technical', link: '/tech/' },
    ],
    socialLinks: [{ icon: 'github', link: 'https://github.com/71zone/herdr-hive' }],
    editLink: {
      pattern: 'https://github.com/71zone/herdr-hive/edit/main/docs/:path',
      text: 'Edit this page on GitHub',
    },
    search: { provider: 'local' },
    sidebar: {
      '/': guideOrder.map((slug) => {
        const file = join(docsDir, `${slug}.md`)
        return { text: titleFor(file), link: `/${slug}` }
      }),
      '/tech/': technicalSidebar,
    },
  },
})
