import { createApp } from 'vue'
import './styles/tokens.css'
import './styles/base.css'
import App from './App.vue'
import { installFormValidation } from './lib/validate'

installFormValidation()

createApp(App).mount('#app')
