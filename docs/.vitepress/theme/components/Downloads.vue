<script setup lang="ts">
import { onMounted, ref } from 'vue'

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
const date = (r: Release) => new Date(r.published_at).toLocaleDateString('zh-CN')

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
    <p v-if="loading" class="kusa-dl-hint">正在读取最新版本…</p>
    <p v-else-if="failed" class="kusa-dl-hint">
      无法读取最新版本列表，请直接前往
      <a href="https://github.com/NoelOrin/kusa/releases">GitHub Releases</a> 下载。
    </p>
    <div v-else class="kusa-dl-grid">
      <section v-for="item in [{ key: 'stable', title: '稳定版', desc: 'rc / 正式版', release: stable() }, { key: 'dev', title: '开发版', desc: 'alpha 预发布', release: dev() }]" :key="item.key" class="kusa-dl-card">
        <h3>{{ item.title }} <span class="kusa-dl-tag">{{ item.desc }}</span></h3>
        <template v-if="item.release">
          <p class="kusa-dl-meta">
            <a :href="item.release.html_url"><code>{{ item.release.tag_name }}</code></a>
            · {{ date(item.release) }}
          </p>
          <ul class="kusa-dl-list">
            <li v-for="p in platforms" :key="p.key">
              <span>{{ p.label }}</span>
              <a v-if="binary(item.release, p.key)" :href="binary(item.release, p.key)!.browser_download_url">下载</a>
              <span v-else class="kusa-dl-missing">暂无</span>
            </li>
          </ul>
          <p class="kusa-dl-links">
            <a v-if="checksum(item.release)" :href="checksum(item.release)!.browser_download_url">SHA256SUMS.txt</a>
            <a :href="item.release.html_url">查看 Release 说明</a>
          </p>
        </template>
        <p v-else class="kusa-dl-hint">暂无该渠道版本，<a href="https://github.com/NoelOrin/kusa/releases">前往 Releases</a>。</p>
      </section>
    </div>
    <p class="kusa-dl-hint">
      旧版本与更新日志见 <a href="https://github.com/NoelOrin/kusa/releases">GitHub Releases</a>。
    </p>
  </div>
</template>
