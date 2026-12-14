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
const rootThemeConfig = {
  nav: [
    { text: 'Guide', link: '/' },
    { text: 'Technical', link: '/tech/' },
  ],
  socialLinks: [{ icon: 'github' as const, link: 'https://github.com/71zone/herdr-hive' }],
  editLink: {
    pattern: 'https://github.com/71zone/herdr-hive/edit/main/docs/:path',
    text: 'Edit this page on GitHub',
  },
  search: { provider: 'local' as const },
  sidebar: {
    '/': guideOrder.map((slug) => {
      const file = join(docsDir, `${slug}.md`)
      return { text: titleFor(file), link: `/${slug}` }
    }),
    '/tech/': technicalSidebar,
  },
}

type LocaleCopy = {
  label: string
  lang: string
  title: string
  description: string
  guide: string
  technical: string
  technicalNote: string
  editPage: string
  search: {
    buttonText: string
    displayDetails: string
    reset: string
    close: string
    noResults: string
    select: string
    enter: string
    navigate: string
    up: string
    down: string
    closeText: string
    escape: string
  }
  ui: {
    outline: string
    prev: string
    next: string
    darkMode: string
    darkModeTitle: string
    lightModeTitle: string
    sidebar: string
    top: string
    language: string
    lastUpdated: string
  }
  pageTitles: Record<string, string>
}

function localeConfig(code: string, copy: LocaleCopy) {
  const sidebar = [
    ...guideOrder.map((slug) => ({
      text: copy.pageTitles[slug],
      link: `/${code}/${slug}`,
    })),
    { text: copy.technical, link: '/tech/' },
  ]

  return {
    label: copy.label,
    lang: copy.lang,
    link: `/${code}/`,
    title: copy.title,
    description: copy.description,
    themeConfig: {
      ...rootThemeConfig,
      nav: [
        { text: copy.guide, link: `/${code}/` },
        { text: `${copy.technical} · ${copy.technicalNote}`, link: '/tech/' },
      ],
      editLink: { ...rootThemeConfig.editLink, text: copy.editPage },
      outline: { label: copy.ui.outline },
      docFooter: { prev: copy.ui.prev, next: copy.ui.next },
      lastUpdated: { text: copy.ui.lastUpdated },
      darkModeSwitchLabel: copy.ui.darkMode,
      darkModeSwitchTitle: copy.ui.darkModeTitle,
      lightModeSwitchTitle: copy.ui.lightModeTitle,
      sidebarMenuLabel: copy.ui.sidebar,
      returnToTopLabel: copy.ui.top,
      langMenuLabel: copy.ui.language,
      search: {
        provider: 'local' as const,
        options: {
          locales: {
            [code]: {
              translations: {
                button: {
                  buttonText: copy.search.buttonText,
                  buttonAriaLabel: copy.search.buttonText,
                },
                modal: {
                  displayDetails: copy.search.displayDetails,
                  resetButtonTitle: copy.search.reset,
                  backButtonTitle: copy.search.close,
                  noResultsText: copy.search.noResults,
                  footer: {
                    selectText: copy.search.select,
                    selectKeyAriaLabel: copy.search.enter,
                    navigateText: copy.search.navigate,
                    navigateUpKeyAriaLabel: copy.search.up,
                    navigateDownKeyAriaLabel: copy.search.down,
                    closeText: copy.search.closeText,
                    closeKeyAriaLabel: copy.search.escape,
                  },
                },
              },
            },
          },
        },
      },
      sidebar: {
        [`/${code}/`]: sidebar,
        '/tech/': technicalSidebar,
      },
    },
  }
}

const locales = {
  root: { label: 'English', lang: 'en' },
  vi: localeConfig('vi', {
    label: 'Tiếng Việt',
    lang: 'vi',
    title: 'hive',
    description: 'Hướng dẫn sử dụng hive và tài liệu kỹ thuật.',
    guide: 'Hướng dẫn',
    technical: 'Tài liệu kỹ thuật',
    technicalNote: 'tiếng Anh',
    editPage: 'Sửa trang này trên GitHub',
    search: {
      buttonText: 'Tìm kiếm',
      displayDetails: 'Hiện danh sách chi tiết',
      reset: 'Xóa tìm kiếm',
      close: 'Đóng tìm kiếm',
      noResults: 'Không có kết quả cho',
      select: 'để chọn',
      enter: 'enter',
      navigate: 'để di chuyển',
      up: 'mũi tên lên',
      down: 'mũi tên xuống',
      closeText: 'để đóng',
      escape: 'escape',
    },
    ui: {
      outline: 'Trên trang này',
      prev: 'Trang trước',
      next: 'Trang tiếp theo',
      darkMode: 'Giao diện tối',
      darkModeTitle: 'Chuyển sang giao diện tối',
      lightModeTitle: 'Chuyển sang giao diện sáng',
      sidebar: 'Mục lục',
      top: 'Về đầu trang',
      language: 'Ngôn ngữ',
      lastUpdated: 'Cập nhật lần cuối',
    },
    pageTitles: {
      'what-is-hive': 'Hive là gì',
      'get-started': 'Bắt đầu',
      'day-to-day': 'Công việc hằng ngày',
      messages: 'Thông báo',
      'queen-watch': 'Theo dõi queen',
      'when-things-go-wrong': 'Khi có sự cố',
      'cost-and-quota': 'Chi phí và hạn mức',
      glossary: 'Thuật ngữ',
    },
  }),
  es: localeConfig('es', {
    label: 'Español',
    lang: 'es',
    title: 'hive',
    description: 'Guías de uso y referencia técnica de hive.',
    guide: 'Guía',
    technical: 'Referencia técnica',
    technicalNote: 'en inglés',
    editPage: 'Editar esta página en GitHub',
    search: {
      buttonText: 'Buscar',
      displayDetails: 'Mostrar lista detallada',
      reset: 'Borrar búsqueda',
      close: 'Cerrar búsqueda',
      noResults: 'No hay resultados para',
      select: 'para seleccionar',
      enter: 'intro',
      navigate: 'para navegar',
      up: 'flecha arriba',
      down: 'flecha abajo',
      closeText: 'para cerrar',
      escape: 'escape',
    },
    ui: {
      outline: 'En esta página',
      prev: 'Anterior',
      next: 'Siguiente',
      darkMode: 'Modo oscuro',
      darkModeTitle: 'Cambiar al modo oscuro',
      lightModeTitle: 'Cambiar al modo claro',
      sidebar: 'Menú de la barra lateral',
      top: 'Volver arriba',
      language: 'Idiomas',
      lastUpdated: 'Última actualización',
    },
    pageTitles: {
      'what-is-hive': 'Qué es hive',
      'get-started': 'Primeros pasos',
      'day-to-day': 'El día a día',
      messages: 'Mensajes',
      'queen-watch': 'Vigilancia de la queen',
      'when-things-go-wrong': 'Cuando algo falla',
      'cost-and-quota': 'Coste y cuota',
      glossary: 'Glosario',
    },
  }),
  fr: localeConfig('fr', {
    label: 'Français',
    lang: 'fr',
    title: 'hive',
    description: 'Guides d’utilisation et référence technique de hive.',
    guide: 'Guide',
    technical: 'Référence technique',
    technicalNote: 'en anglais',
    editPage: 'Modifier cette page sur GitHub',
    search: {
      buttonText: 'Rechercher',
      displayDetails: 'Afficher la liste détaillée',
      reset: 'Effacer la recherche',
      close: 'Fermer la recherche',
      noResults: 'Aucun résultat pour',
      select: 'pour sélectionner',
      enter: 'entrée',
      navigate: 'pour parcourir',
      up: 'flèche haut',
      down: 'flèche bas',
      closeText: 'pour fermer',
      escape: 'échap',
    },
    ui: {
      outline: 'Sur cette page',
      prev: 'Précédent',
      next: 'Suivant',
      darkMode: 'Mode sombre',
      darkModeTitle: 'Passer au thème sombre',
      lightModeTitle: 'Passer au thème clair',
      sidebar: 'Menu latéral',
      top: 'Retour en haut',
      language: 'Langues',
      lastUpdated: 'Dernière mise à jour',
    },
    pageTitles: {
      'what-is-hive': 'Qu’est-ce que hive',
      'get-started': 'Bien démarrer',
      'day-to-day': 'Au quotidien',
      messages: 'Messages',
      'queen-watch': 'Surveillance de la queen',
      'when-things-go-wrong': 'En cas de problème',
      'cost-and-quota': 'Coût et quota',
      glossary: 'Glossaire',
    },
  }),
}

export default defineConfig({
  title: 'hive',
  description: 'Guides and technical reference for hive, a small Go orchestrator for coding agents in Herdr tabs.',
  base: '/herdr-hive/',
  cleanUrls: true,
  lastUpdated: true,
  ignoreDeadLinks: false,
  markdown: { config: mermaidSvg },
  locales,
  themeConfig: rootThemeConfig,
})
