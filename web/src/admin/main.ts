import { createApp } from 'vue'

import App from './AdminApp.vue'
import vuetify from './vuetify'
import './theme.css'
import { applyInitialLocale, t } from './i18n'
import { applyInitialTheme } from './theme'

applyInitialTheme()
applyInitialLocale()

const bootText = document.querySelector<HTMLElement>('.admin-boot-text')
if (bootText) bootText.textContent = t('shell.boot.loading')

const app = createApp(App)
app.use(vuetify)
app.mount('#app')
