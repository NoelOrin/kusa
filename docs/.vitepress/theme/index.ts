import DefaultTheme from 'vitepress/theme'
import './custom.css'
import Downloads from './components/Downloads.vue'

export default {
  extends: DefaultTheme,
  enhanceApp({ app }) {
    app.component('Downloads', Downloads)
  },
}
