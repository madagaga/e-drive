import { createApp } from 'vue'
import App from './App.vue'
import { initTheme } from './composables/useTheme'
import { initLocale } from './i18n'
import './styles/tokens.css'

initTheme()
initLocale()
createApp(App).mount('#app')
