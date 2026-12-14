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
  ja: localeConfig('ja', {
    label: '日本語',
    lang: 'ja',
    title: 'hive',
    description: 'hive のユーザーガイドと技術資料。',
    guide: 'ガイド',
    technical: '技術資料',
    technicalNote: '英語',
    editPage: 'GitHub でこのページを編集',
    search: {
      buttonText: '検索',
      displayDetails: '詳細な一覧を表示',
      reset: '検索をクリア',
      close: '検索を閉じる',
      noResults: '次の検索結果はありません:',
      select: '選択',
      enter: 'Enter',
      navigate: '移動',
      up: '上矢印',
      down: '下矢印',
      closeText: '閉じる',
      escape: 'Escape',
    },
    ui: {
      outline: 'このページの内容',
      prev: '前のページ',
      next: '次のページ',
      darkMode: 'ダークモード',
      darkModeTitle: 'ダークモードに切り替え',
      lightModeTitle: 'ライトモードに切り替え',
      sidebar: 'サイドバー',
      top: 'トップへ戻る',
      language: '言語',
      lastUpdated: '最終更新',
    },
    pageTitles: {
      'what-is-hive': 'hive とは',
      'get-started': '始める',
      'day-to-day': '日々の使い方',
      messages: 'メッセージ',
      'queen-watch': 'queen の監視',
      'when-things-go-wrong': '問題が起きたとき',
      'cost-and-quota': '費用とクォータ',
      glossary: '用語集',
    },
  }),
  de: localeConfig('de', {
    label: 'Deutsch',
    lang: 'de',
    title: 'hive',
    description: 'Anleitungen und technische Dokumentation zu hive.',
    guide: 'Anleitung',
    technical: 'Technische Dokumentation',
    technicalNote: 'auf Englisch',
    editPage: 'Diese Seite auf GitHub bearbeiten',
    search: {
      buttonText: 'Suchen',
      displayDetails: 'Detaillierte Liste anzeigen',
      reset: 'Suche zurücksetzen',
      close: 'Suche schließen',
      noResults: 'Keine Ergebnisse für',
      select: 'zum Auswählen',
      enter: 'Eingabe',
      navigate: 'zum Navigieren',
      up: 'Pfeil nach oben',
      down: 'Pfeil nach unten',
      closeText: 'zum Schließen',
      escape: 'Escape',
    },
    ui: {
      outline: 'Auf dieser Seite',
      prev: 'Vorherige Seite',
      next: 'Nächste Seite',
      darkMode: 'Dunkles Design',
      darkModeTitle: 'Zum dunklen Design wechseln',
      lightModeTitle: 'Zum hellen Design wechseln',
      sidebar: 'Seitenleiste',
      top: 'Nach oben',
      language: 'Sprache',
      lastUpdated: 'Zuletzt aktualisiert',
    },
    pageTitles: {
      'what-is-hive': 'Was ist hive?',
      'get-started': 'Einstieg',
      'day-to-day': 'Der Alltag',
      messages: 'Nachrichten',
      'queen-watch': 'Queen-Wache',
      'when-things-go-wrong': 'Probleme lösen',
      'cost-and-quota': 'Kosten und Kontingent',
      glossary: 'Glossar',
    },
  }),
  ko: localeConfig('ko', {
    label: '한국어',
    lang: 'ko',
    title: 'hive',
    description: 'hive 사용자 안내와 기술 문서입니다.',
    guide: '안내',
    technical: '기술 문서',
    technicalNote: '영어',
    editPage: 'GitHub에서 이 페이지 편집',
    search: {
      buttonText: '검색',
      displayDetails: '상세 목록 표시',
      reset: '검색 지우기',
      close: '검색 닫기',
      noResults: '검색 결과가 없습니다:',
      select: '선택',
      enter: '엔터',
      navigate: '이동',
      up: '위쪽 화살표',
      down: '아래쪽 화살표',
      closeText: '닫기',
      escape: 'Escape',
    },
    ui: {
      outline: '이 페이지의 내용',
      prev: '이전 페이지',
      next: '다음 페이지',
      darkMode: '어두운 테마',
      darkModeTitle: '어두운 테마로 전환',
      lightModeTitle: '밝은 테마로 전환',
      sidebar: '사이드바 메뉴',
      top: '맨 위로',
      language: '언어',
      lastUpdated: '최근 업데이트',
    },
    pageTitles: {
      'what-is-hive': 'hive란?',
      'get-started': '시작하기',
      'day-to-day': '일상 작업',
      messages: '메시지',
      'queen-watch': 'Queen 감시',
      'when-things-go-wrong': '문제 해결',
      'cost-and-quota': '비용과 할당량',
      glossary: '용어집',
    },
  }),
  zh: localeConfig('zh', {
    label: '简体中文',
    lang: 'zh-Hans',
    title: 'hive',
    description: 'hive 使用指南与技术文档。',
    guide: '使用指南',
    technical: '技术文档',
    technicalNote: '英文',
    editPage: '在 GitHub 上编辑此页',
    search: {
      buttonText: '搜索',
      displayDetails: '显示详细列表',
      reset: '清除搜索',
      close: '关闭搜索',
      noResults: '没有找到以下内容：',
      select: '选择',
      enter: '回车',
      navigate: '导航',
      up: '向上箭头',
      down: '向下箭头',
      closeText: '关闭',
      escape: 'Escape',
    },
    ui: {
      outline: '本页内容',
      prev: '上一页',
      next: '下一页',
      darkMode: '深色模式',
      darkModeTitle: '切换到深色模式',
      lightModeTitle: '切换到浅色模式',
      sidebar: '侧边栏',
      top: '返回顶部',
      language: '语言',
      lastUpdated: '最后更新',
    },
    pageTitles: {
      'what-is-hive': '认识 hive',
      'get-started': '开始使用',
      'day-to-day': '日常工作',
      messages: '消息说明',
      'queen-watch': 'Queen 监控',
      'when-things-go-wrong': '故障处理',
      'cost-and-quota': '费用与配额',
      glossary: '术语表',
    },
  }),
  'pt-br': localeConfig('pt-br', {
    label: 'Português (Brasil)',
    lang: 'pt-BR',
    title: 'hive',
    description: 'Guias de uso e documentação técnica do hive.',
    guide: 'Guia',
    technical: 'Referência técnica',
    technicalNote: 'em inglês',
    editPage: 'Editar esta página no GitHub',
    search: {
      buttonText: 'Pesquisar',
      displayDetails: 'Mostrar lista detalhada',
      reset: 'Limpar pesquisa',
      close: 'Fechar pesquisa',
      noResults: 'Nenhum resultado para',
      select: 'para selecionar',
      enter: 'enter',
      navigate: 'para navegar',
      up: 'seta para cima',
      down: 'seta para baixo',
      closeText: 'para fechar',
      escape: 'escape',
    },
    ui: {
      outline: 'Nesta página',
      prev: 'Página anterior',
      next: 'Próxima página',
      darkMode: 'Tema escuro',
      darkModeTitle: 'Mudar para o tema escuro',
      lightModeTitle: 'Mudar para o tema claro',
      sidebar: 'Menu lateral',
      top: 'Voltar ao topo',
      language: 'Idioma',
      lastUpdated: 'Última atualização',
    },
    pageTitles: {
      'what-is-hive': 'O que é hive',
      'get-started': 'Começar',
      'day-to-day': 'Dia a dia',
      messages: 'Mensagens',
      'queen-watch': 'Monitoramento da queen',
      'when-things-go-wrong': 'Quando algo dá errado',
      'cost-and-quota': 'Custo e cota',
      glossary: 'Glossário',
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
