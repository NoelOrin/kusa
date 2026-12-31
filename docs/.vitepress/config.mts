import { defineConfig } from 'vitepress'

const repo = 'https://github.com/NoelOrin/kusa'
const editPattern = repo + '/edit/develop/docs/:path'
const base = (process.env.DOCS_BASE || '/').replace(/([^/])$/, '$1/')

const autoLangScript = String.raw`(() => {
  try {
    const KEY = 'kusa-docs-auto-lang'
    const base = ${JSON.stringify(base)}
    if (sessionStorage.getItem(KEY)) return
    const path = location.pathname.startsWith(base)
      ? location.pathname.slice(base.length)
      : location.pathname.replace(/^\//, '')
    if (path === 'en' || path.startsWith('en/')) {
      sessionStorage.setItem(KEY, '1')
      return
    }
    const langs = navigator.languages?.length ? navigator.languages : [navigator.language]
    const preferred = langs.find((l) => /^en/i.test(l) || /^zh/i.test(l))
    if (!preferred || !/^en/i.test(preferred)) return
    sessionStorage.setItem(KEY, '1')
    location.replace(base + 'en/' + path.replace(/^\//, '') + location.search + location.hash)
  } catch {}
})()`

export default defineConfig({
  title: 'kusa',
  base,
  cleanUrls: true,
  lastUpdated: true,
  head: [
    ['link', { rel: 'icon', type: 'image/png', href: '/brand/icon.png' }],
    ['script', { id: 'kusa-auto-lang' }, autoLangScript],
  ],
  lang: 'zh-CN',
  description: '和风点阵风格的 Minecraft 启动器',
  themeConfig: {
    logo: '/brand/icon.png',
    siteTitle: 'kusa',
    socialLinks: [{ icon: 'github', link: repo }],
    search: { provider: 'local' },
    lastUpdated: { formatOptions: { dateStyle: 'medium', timeStyle: 'short' } },
    footer: {
      message: 'Apache License 2.0',
      copyright: 'Copyright © 2026 NoelOrin',
    },
  },
  locales: {
    root: {
      label: '简体中文',
      lang: 'zh-CN',
      description: '和风点阵风格的 Minecraft 启动器',
      themeConfig: {
        nav: [
          { text: '首页', link: '/' },
          { text: '指南', link: '/guide/' },
          { text: '更新', link: '/guide/updates' },
          { text: '开发', link: '/development' },
          { text: '下载', link: '/guide/install' },
        ],
        sidebar: {
          '/guide/': [
            {
              text: '入门',
              items: [
                { text: '快速开始', link: '/guide/' },
                { text: '下载与安装', link: '/guide/install' },
                { text: '功能介绍', link: '/guide/features' },
              ],
            },
            {
              text: '使用',
              items: [
                { text: '更新与渠道', link: '/guide/updates' },
                { text: '主题与外观', link: '/guide/themes' },
                { text: '设置说明', link: '/guide/configuration' },
                { text: '常见问题', link: '/guide/faq' },
              ],
            },
          ],
          '/development': [
            {
              text: '开发',
              items: [
                { text: '项目结构', link: '/development#结构' },
                { text: '内存分配', link: '/development#内存分配' },
                { text: '主题', link: '/development#主题' },
                { text: '品牌', link: '/development#品牌' },
                { text: '运行与检查', link: '/development#运行' },
                { text: '分支管理', link: '/development#分支管理' },
                { text: '发布', link: '/development#发布' },
              ],
            },
          ],
        },
         outline: { level: [2, 3], label: '本页目录' },
         editLink: { pattern: editPattern, text: '在 GitHub 编辑此页' },
         docFooter: { prev: '上一页', next: '下一页' },
        darkModeSwitchLabel: '外观',
        sidebarMenuLabel: '菜单',
        returnToTopLabel: '回到顶部',
        langMenuLabel: '切换语言',
      },
    },
    en: {
      label: 'English',
      link: '/en/',
      lang: 'en-US',
      description: 'A Japanese dot-matrix style Minecraft launcher',
      themeConfig: {
        nav: [
          { text: 'Home', link: '/en/' },
          { text: 'Guide', link: '/en/guide/' },
          { text: 'Updates', link: '/en/guide/updates' },
          { text: 'Development', link: '/en/development' },
          { text: 'Download', link: '/en/guide/install' },
        ],
        sidebar: {
          '/en/guide/': [
            {
              text: 'Getting Started',
              items: [
                { text: 'Quick Start', link: '/en/guide/' },
                { text: 'Download & Install', link: '/en/guide/install' },
                { text: 'Features', link: '/en/guide/features' },
              ],
            },
            {
              text: 'Usage',
              items: [
                { text: 'Updates & Channels', link: '/en/guide/updates' },
                { text: 'Themes & Appearance', link: '/en/guide/themes' },
                { text: 'Configuration', link: '/en/guide/configuration' },
                { text: 'FAQ', link: '/en/guide/faq' },
              ],
            },
          ],
          '/en/development': [
            {
              text: 'Development',
              items: [
                { text: 'Project Structure', link: '/en/development#structure' },
                { text: 'Memory Allocation', link: '/en/development#memory-allocation' },
                { text: 'Themes', link: '/en/development#themes' },
                { text: 'Brand', link: '/en/development#brand' },
                { text: 'Build & Checks', link: '/en/development#build' },
                { text: 'Branching', link: '/en/development#branching' },
                { text: 'Releasing', link: '/en/development#releasing' },
              ],
            },
          ],
        },
         outline: { level: [2, 3], label: 'On this page' },
         editLink: { pattern: editPattern, text: 'Edit this page on GitHub' },
         docFooter: { prev: 'Previous page', next: 'Next page' },
        darkModeSwitchLabel: 'Appearance',
        sidebarMenuLabel: 'Menu',
        returnToTopLabel: 'Return to top',
        langMenuLabel: 'Change language',
      },
    },
  },
})
