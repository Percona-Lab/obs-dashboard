import { createApp } from 'vue'
import App from './App.vue'
import './assets/theme.css'
import { useProducts } from './composables/useProducts'

// The selected product decides what the URL means (contexts, tabs), so the
// product list is loaded before the app reads it. load() never throws.
void useProducts().load().then(() => createApp(App).mount('#app'))
