import fs from 'node:fs'
import path from 'node:path'
import { defineConfig, type DefaultTheme } from 'vitepress'
import { GITHUB, repoContentPlugin, repoRoot, slugify } from './repo-content.mts'
import { codeDark, codeLight } from './code-theme.mts'

const HOST = 'https://zerodesk.dev'

function sidebarEn(): DefaultTheme.SidebarItem[] {
  return [
    {
      text: 'Get started',
      items: [
        { text: 'Overview', link: '/' },
        { text: 'Install', link: '/install' },
        { text: 'Sign in', link: '/sign-in' },
        { text: 'Connect devices', link: '/connect' },
      ],
    },
    {
      text: 'Use',
      items: [
        { text: 'Connectors', link: '/connectors' },
        { text: 'CardputerZero', link: '/cardputerzero' },
        { text: 'Keyboard shortcuts', link: '/shortcuts' },
      ],
    },
    {
      text: 'Maintain',
      items: [
        { text: 'Update', link: '/update' },
        { text: 'Uninstall', link: '/uninstall' },
        { text: 'Troubleshooting', link: '/troubleshooting' },
      ],
    },
    {
      text: 'Security and privacy',
      items: [
        { text: 'Overview', link: '/security' },
        { text: 'Privacy', link: '/privacy' },
        { text: 'Sign-in changes in 0.5', link: '/notes/security-0.5' },
      ],
    },
    {
      text: 'More',
      items: [
        { text: 'For AI agents', link: '/agents' },
        { text: 'For developers', link: '/developers' },
        { text: 'Development notes', link: '/development' },
      ],
    },
  ]
}

function sidebarZh(): DefaultTheme.SidebarItem[] {
  return [
    {
      text: '开始使用',
      items: [
        { text: '概览', link: '/zh/' },
        { text: '安装', link: '/zh/install' },
        { text: '登录', link: '/zh/sign-in' },
        { text: '连接设备', link: '/zh/connect' },
      ],
    },
    {
      text: '使用',
      items: [
        { text: '连接器', link: '/zh/connectors' },
        { text: 'CardputerZero', link: '/zh/cardputerzero' },
        { text: '键盘快捷键', link: '/zh/shortcuts' },
      ],
    },
    {
      text: '维护',
      items: [
        { text: '更新', link: '/zh/update' },
        { text: '卸载', link: '/zh/uninstall' },
        { text: '常见问题', link: '/zh/troubleshooting' },
      ],
    },
    {
      text: '安全与隐私',
      items: [
        { text: '概览', link: '/zh/security' },
        { text: '隐私', link: '/zh/privacy' },
        { text: '0.5 的登录变更', link: '/zh/notes/security-0.5' },
      ],
    },
    {
      text: '更多',
      items: [
        { text: '给 AI 助手', link: '/zh/agents' },
        { text: '开发者', link: '/zh/developers' },
        { text: '开发说明', link: '/zh/development' },
      ],
    },
  ]
}

export default defineConfig({
  title: 'ZeroDesk',
  srcExclude: ['README.md'],
  cleanUrls: true,
  lastUpdated: false,
  sitemap: { hostname: HOST },
  head: [
    ['link', { rel: 'icon', type: 'image/png', href: '/favicon.png' }],
    ['link', { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' }],
    ['meta', { name: 'theme-color', content: '#ffffff', media: '(prefers-color-scheme: light)' }],
    ['meta', { name: 'theme-color', content: '#1c1b19', media: '(prefers-color-scheme: dark)' }],
  ],

  locales: {
    root: {
      label: 'English',
      lang: 'en',
      description: 'A desktop for any Linux computer or server, in the browser of any computer or phone.',
      themeConfig: {
        nav: [
          { text: 'Install', link: '/install' },
          { text: 'CardputerZero', link: '/cardputerzero' },
          { text: 'zerodesk.cc', link: 'https://zerodesk.cc' },
        ],
        sidebar: sidebarEn(),
        outline: { level: [2, 3], label: 'On this page' },
      },
    },
    zh: {
      label: '简体中文',
      lang: 'zh-Hans',
      link: '/zh/',
      description: '在任何电脑或手机的浏览器里，给任何一台 Linux 电脑或服务器用上桌面。',
      themeConfig: {
        nav: [
          { text: '安装', link: '/zh/install' },
          { text: 'CardputerZero', link: '/zh/cardputerzero' },
          { text: 'zerodesk.cc', link: 'https://zerodesk.cc' },
        ],
        sidebar: sidebarZh(),
        outline: { level: [2, 3], label: '本页内容' },
        docFooter: { prev: '上一页', next: '下一页' },
        langMenuLabel: '语言',
        returnToTopLabel: '回到顶部',
        sidebarMenuLabel: '目录',
        darkModeSwitchLabel: '外观',
        lightModeSwitchTitle: '切换到浅色',
        darkModeSwitchTitle: '切换到深色',
        notFound: {
          title: '找不到这一页',
          quote: '地址可能有误，或这一页已经移走。',
          linkLabel: '回到首页',
          linkText: '回到首页',
        },
      },
    },
  },

  themeConfig: {
    siteTitle: 'ZeroDesk',
    socialLinks: [{ icon: 'github', link: GITHUB }],
    outline: { level: [2, 3] },
    search: {
      provider: 'local',
      options: {
        locales: {
          zh: {
            translations: {
              button: { buttonText: '搜索', buttonAriaLabel: '搜索' },
              modal: {
                displayDetails: '显示详细列表',
                resetButtonTitle: '清除',
                backButtonTitle: '关闭搜索',
                noResultsText: '没有找到结果',
                footer: { selectText: '选择', navigateText: '切换', closeText: '关闭' },
              },
            },
          },
        },
      },
    },
  },

  markdown: {
    theme: { light: codeLight, dark: codeDark },
    anchor: { slugify },
    image: { lazyLoading: true },
    config: (md) => md.use(repoContentPlugin),
  },

  vite: {
    server: { fs: { allow: [repoRoot] } },
  },

  // The icons are the ones zerodesk.cc uses; copied at build time, not kept twice in git.
  buildEnd(site) {
    for (const name of ['favicon.png', 'apple-touch-icon.png']) {
      fs.copyFileSync(path.join(repoRoot, 'services/cert/web/assets', name), path.join(site.outDir, name))
    }
  },
})
