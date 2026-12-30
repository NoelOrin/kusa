import { defineConfig } from 'vitepress'

export default defineConfig({
  title: 'kusa',
  description: '和风点阵风格的 Minecraft 启动器',
  lang: 'zh-CN',
  base: process.env.DOCS_BASE || '/',
  cleanUrls: true,
  lastUpdated: true,
  head: [
    ['link', { rel: 'icon', type: 'image/png', href: '/brand/icon.png' }],
  ],
  themeConfig: {
    logo: '/brand/icon.png',
    siteTitle: 'kusa',
    nav: [
      { text: '首页', link: '/' },
      { text: '指南', link: '/guide/' },
      { text: '更新', link: '/guide/updates' },
      { text: '开发', link: '/development' },
      { text: '下载', link: 'https://github.com/NoelOrin/kusa/releases' },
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
    socialLinks: [{ icon: 'github', link: 'https://github.com/NoelOrin/kusa' }],
    search: { provider: 'local' },
    outline: { level: [2, 3], label: '本页目录' },
    editLink: {
      pattern: 'https://github.com/NoelOrin/kusa/edit/develop/docs/:path',
      text: '在 GitHub 编辑此页',
    },
    lastUpdated: { formatOptions: { dateStyle: 'medium', timeStyle: 'short' } },
    footer: {
      message: 'Apache License 2.0',
      copyright: 'Copyright © 2026 NoelOrin',
    },
    docFooter: { prev: '上一页', next: '下一页' },
    darkModeSwitchLabel: '外观',
    sidebarMenuLabel: '菜单',
    returnToTopLabel: '回到顶部',
  },
})
