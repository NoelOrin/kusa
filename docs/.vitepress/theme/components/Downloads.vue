<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useData } from 'vitepress'

const { lang, localeIndex } = useData()

const texts = {
  root: {
    loading: '正在读取最新版本…',
    failedBefore: '无法读取最新版本列表，请直接前往',
    failedAfter: '下载。',
    stable: '稳定版',
    stableDesc: 'rc / 正式版',
    dev: '开发版',
    devDesc: 'alpha 预发布',
    download: '下载',
    missing: '暂无',
    releaseNotes: '查看 Release 说明',
    channelMissingBefore: '暂无该渠道版本，',
    channelMissingAfter: '。',
    footerBefore: '旧版本与更新日志见 ',
    footerAfter: '。',
  },
  en: {
    loading: 'Loading the latest releases…',
    failedBefore: 'Unable to load the latest releases. Please download from',
    failedAfter: '.',
    stable: 'Stable',
    stableDesc: 'rc / release',
    dev: 'Development',
    devDesc: 'alpha prerelease',
    download: 'Download',
    missing: 'Unavailable',
    releaseNotes: 'View release notes',
    channelMissingBefore: 'No releases in this channel yet. ',
    channelMissingAfter: '.',
    footerBefore: 'Older versions and changelogs are on ',
    footerAfter: '.',
  },
}
const t = computed(() => texts[localeIndex.value] ?? texts.root)

type Asset = { name: string; browser_download_url: string }
type Release = {
  tag_name: string
  html_url: string
  prerelease: boolean
  draft: boolean
  published_at: string
  assets: Asset[]
}

const releases = ref<Release[]>([])
const loading = ref(true)
const failed = ref(false)

const platforms = [
  { key: 'windows-amd64', label: 'Windows · x64' },
  { key: 'darwin-arm64', label: 'macOS · Apple Silicon' },
]

const byDate = (items: Release[]) =>
  [...items]
    .filter((r) => !r.draft)
    .sort((a, b) => Date.parse(b.published_at) - Date.parse(a.published_at))

const stable = () => byDate(releases.value).find((r) => !r.prerelease)
const dev = () => byDate(releases.value).find((r) => r.prerelease)

const binary = (r: Release, key: string) => {
  const ext = key.startsWith('darwin') ? '.dmg' : '.exe'
  return r.assets.find((a) => a.name.endsWith('-' + key + ext))
}
const checksum = (r: Release) => r.assets.find((a) => a.name === 'SHA256SUMS.txt')
const date = (r: Release) => new Date(r.published_at).toLocaleDateString(lang.value)

onMounted(async () => {
  try {
    const res = await fetch('https://api.github.com/repos/NoelOrin/kusa/releases?per_page=30')
    if (!res.ok) throw new Error('GitHub API ' + res.status)
    releases.value = await res.json()
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="kusa-downloads">
    <p v-if="loading" class="kusa-dl-hint">{{ t.loading }}</p>
    <p v-else-if="failed" class="kusa-dl-hint">
      {{ t.failedBefore }}
      <a href="https://github.com/NoelOrin/kusa/releases">GitHub Releases</a>{{ t.failedAfter }}
    </p>
    <div v-else class="kusa-dl-grid">
      <section
        v-for="item in [
          { key: 'stable', title: t.stable, desc: t.stableDesc, release: stable() },
          { key: 'dev', title: t.dev, desc: t.devDesc, release: dev() },
        ]"
        :key="item.key"
        class="kusa-dl-card"
      >
        <h3>{{ item.title }} <span class="kusa-dl-tag">{{ item.desc }}</span></h3>
        <template v-if="item.release">
          <p class="kusa-dl-meta">
            <a :href="item.release.html_url"><code>{{ item.release.tag_name }}</code></a>
            · {{ date(item.release) }}
          </p>
          <ul class="kusa-dl-list">
            <li v-for="p in platforms" :key="p.key">
              <span>{{ p.label }}</span>
              <a v-if="binary(item.release, p.key)" :href="binary(item.release, p.key)!.browser_download_url">{{ t.download }}</a>
              <span v-else class="kusa-dl-missing">{{ t.missing }}</span>
            </li>
          </ul>
          <p class="kusa-dl-links">
            <a v-if="checksum(item.release)" :href="checksum(item.release)!.browser_download_url">SHA256SUMS.txt</a>
            <a :href="item.release.html_url">{{ t.releaseNotes }}</a>
          </p>
        </template>
        <p v-else class="kusa-dl-hint">
          {{ t.channelMissingBefore }}<a href="https://github.com/NoelOrin/kusa/releases">GitHub Releases</a>{{ t.channelMissingAfter }}
        </p>
      </section>
    </div>
    <p class="kusa-dl-hint">
      {{ t.footerBefore }}<a href="https://github.com/NoelOrin/kusa/releases">GitHub Releases</a>{{ t.footerAfter }}
    </p>
  </div>
</template>
